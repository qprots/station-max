#!/usr/bin/env bash
# bench_yartc.sh - Live benchmark of audio vs m=video vs av & pacing/MTU over alicesbc.tel.yandex.net
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

if [ -f "${ROOT_DIR}/.station_env" ]; then
    # shellcheck disable=SC1091
    source "${ROOT_DIR}/.station_env"
fi

STATION_IP="${1:-${STATION_IP:-}}"
SPEAKER="${2:-}"
if [ -z "${STATION_IP}" ]; then
    read -rp "Enter Station Max IP address: " STATION_IP
fi

SSH_PORT="${SSH_PORT:-2222}"
SSH_OPTS=(-o StrictHostKeyChecking=no -p "${SSH_PORT}" "root@${STATION_IP}")
SSH_CMD=(ssh -n "${SSH_OPTS[@]}")
SSH_PIPE=(ssh "${SSH_OPTS[@]}")

TMP_DIR="$(mktemp -d)"
chmod 700 "${TMP_DIR}"
CALLER_PID=""
SINK_PID=""

cleanup() {
    [ -n "${CALLER_PID}" ] && kill "${CALLER_PID}" 2>/dev/null || true
    [ -n "${SINK_PID}" ] && kill "${SINK_PID}" 2>/dev/null || true
    "${SSH_CMD[@]}" '
        if [ -r /data/local/tmp/bench-sink.pid ]; then
            kill "$(cat /data/local/tmp/bench-sink.pid)" 2>/dev/null || true
        fi
        rm -f /data/local/tmp/yartc-bench-sink /data/local/tmp/bench-sink.log /data/local/tmp/bench-sink.pid
        if [ -f /data/yartc/runtime.env.benchbak ]; then
            mv -f /data/yartc/runtime.env.benchbak /data/yartc/runtime.env
            /odm/bin/yartcctl restart >/dev/null 2>&1 || true
        elif [ -f /data/yartc/.bench_created_env ]; then
            rm -f /data/yartc/runtime.env /data/yartc/.bench_created_env
            /odm/bin/yartcctl restart >/dev/null 2>&1 || true
        fi
    ' >/dev/null 2>&1 || true
    rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

echo "=========================================================="
echo ">>> Live YaRTC SDP (audio / av / m=video) & Speed Benchmark"
echo ">>> Station: ${STATION_IP}:${SSH_PORT}"
echo "=========================================================="

# 1. Verify /data/yartc/exit.json exists on station
if ! "${SSH_CMD[@]}" "[ -s /data/yartc/exit.json ]" >/dev/null 2>&1; then
    echo "[-] /data/yartc/exit.json not found on station. Run ./scripts/deploy_yartc.sh ${STATION_IP} first."
    exit 1
fi

# 2. Build local caller/bench binary and remote bench-sink binary
echo "[1/4] Building local yartc caller and remote bench-sink..."
go -C "${ROOT_DIR}/yartc" build -trimpath -o "${TMP_DIR}/yartc-caller" ./phone/cmd/yartc
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go -C "${ROOT_DIR}/yartc" build -trimpath -ldflags="-s -w" \
    -o "${TMP_DIR}/yartc-bench-sink" ./phone/cmd/yartc

"${SSH_PIPE[@]}" "cat > /data/local/tmp/yartc-bench-sink && chmod 755 /data/local/tmp/yartc-bench-sink" < "${TMP_DIR}/yartc-bench-sink"

# 3. Prepare temporary caller config from station exit.json (fresh terminal_id)
"${SSH_CMD[@]}" "cat /data/yartc/exit.json" > "${TMP_DIR}/exit.json"
chmod 600 "${TMP_DIR}/exit.json"
python3 - "${TMP_DIR}/exit.json" "${TMP_DIR}/caller.json" "${SPEAKER}" << 'PYEOF'
import json, os, sys, uuid
with open(sys.argv[1]) as f:
    d = json.load(f)
d["sip"]["terminal_id"] = uuid.uuid4().hex
d["listen"] = "127.0.0.1:11088"
d["replay_file"] = os.path.join(os.path.dirname(sys.argv[2]), "replay.json")
if sys.argv[3]:
    d["speaker"] = sys.argv[3]
with open(sys.argv[2], "w") as f:
    json.dump(d, f)
os.chmod(sys.argv[2], 0o600)
PYEOF

# Back up station runtime.env and start bench-sink on 127.0.0.1:18080
"${SSH_CMD[@]}" '
    if [ -f /data/yartc/runtime.env ] && [ ! -f /data/yartc/runtime.env.benchbak ]; then
        cp /data/yartc/runtime.env /data/yartc/runtime.env.benchbak
    elif [ ! -f /data/yartc/runtime.env ]; then
        touch /data/yartc/.bench_created_env
    fi
    if [ -r /data/local/tmp/bench-sink.pid ]; then
        kill "$(cat /data/local/tmp/bench-sink.pid)" 2>/dev/null || true
    fi
    setsid /data/local/tmp/yartc-bench-sink bench-sink --listen 127.0.0.1:18080 >/data/local/tmp/bench-sink.log 2>&1 </dev/null &
    echo $! > /data/local/tmp/bench-sink.pid
    sleep 1
    cat /data/local/tmp/bench-sink.log
'

run_case() {
    local name="$1"
    local media="$2"
    local pacing="$3"
    local mtu="$4"
    local wnd="$5"
    local stream_kb="$6"

    echo ""
    echo "----------------------------------------------------------"
    echo ">>> TEST: ${name}"
    echo "    media=${media} pacing_ms=${pacing} mtu=${mtu} wnd=${wnd} stream_kb=${stream_kb}"
    echo "----------------------------------------------------------"

    "${SSH_CMD[@]}" "
        printf 'YARTC_PACING_MS=%s\nYARTC_MTU=%s\nYARTC_WND=%s\nYARTC_STREAM_KB=%s\nYARTC_DEBUG_SDP=1\n' \
            '${pacing}' '${mtu}' '${wnd}' '${stream_kb}' > /data/yartc/runtime.env
        chmod 600 /data/yartc/runtime.env
        /odm/bin/yartcctl restart >/dev/null
    "

    local ready=false
    for _ in $(seq 1 20); do
        if "${SSH_CMD[@]}" "/odm/bin/yartcctl status 2>/dev/null" | grep -q "(waiting)"; then
            ready=true
            break
        fi
        sleep 1
    done
    if [ "${ready}" != true ]; then
        echo "[-] Station did not reach (waiting) state"
        "${SSH_CMD[@]}" "/odm/bin/yartcctl logs 15" || true
        return 1
    fi

    local log_file=""
    local connected=false
    local attempt=0
    while [ "${attempt}" -lt 3 ]; do
        attempt=$((attempt + 1))
        log_file="${TMP_DIR}/caller_${name}_${attempt}.log"
        YARTC_MEDIA="${media}" YARTC_PACING_MS="${pacing}" YARTC_MTU="${mtu}" YARTC_WND="${wnd}" \
            YARTC_STREAM_KB="${stream_kb}" YARTC_DEBUG_SDP=1 \
            "${TMP_DIR}/yartc-caller" --role caller --config "${TMP_DIR}/caller.json" --seconds 120 > "${log_file}" 2>&1 &
        CALLER_PID=$!

        connected=false
        for _ in $(seq 1 30); do
            if ! kill -0 "${CALLER_PID}" 2>/dev/null; then
                break
            fi
            if grep -q "SOCKS_PROXY_READY" "${log_file}" 2>/dev/null; then
                connected=true
                break
            fi
            sleep 1
        done

        if [ "${connected}" = true ]; then
            break
        fi

        echo "[-] Attempt ${attempt} failed to establish:"
        grep -E "^(CALL_ERROR|CALL_MEDIA|STREAM_HANDSHAKE_FAIL|OFFER_SDP_LOCAL|ANSWER_SDP_REMOTE|m=|c=|b=|a=rtpmap)" "${log_file}" || cat "${log_file}"
        kill "${CALLER_PID}" 2>/dev/null || true
        wait "${CALLER_PID}" 2>/dev/null || true
        CALLER_PID=""
        if ! grep -q "authenticated call handshake failed" "${log_file}" 2>/dev/null; then
            break
        fi
        echo "[*] Retrying ${name} (transcoder node hit)..."
        sleep 3
    done

    if [ "${connected}" != true ]; then
        echo "--- Station logs (tail) ---"
        "${SSH_CMD[@]}" "/odm/bin/yartcctl logs 30" || true
        sleep 3
        return 0
    fi

    grep -E "^(CALL_MEDIA|OFFER_SDP_LOCAL|ANSWER_SDP_REMOTE|m=|c=|b=|a=rtpmap)" "${log_file}" || true
    echo "--- Station SDP view ---"
    "${SSH_CMD[@]}" "/odm/bin/yartcctl logs 60" | grep -E "^(OFFER_SDP_REMOTE|ANSWER_SDP_LOCAL|CALL_MEDIA|EXIT_CALL_|STREAM_|m=|c=|b=|a=rtpmap)" | tail -n 30 || true
    "${TMP_DIR}/yartc-caller" bench --socks 127.0.0.1:11088 --target 127.0.0.1:18080 --bytes 1048576 || true

    kill "${CALLER_PID}" 2>/dev/null || true
    wait "${CALLER_PID}" 2>/dev/null || true
    CALLER_PID=""
    sleep 3
}

run_case "baseline_audio" "audio" "10" "900"  "64"  "64"
run_case "paced_audio"    "audio" "1"  "1200" "256" "256"
run_case "fast_audio"     "audio" "0"  "1200" "128" "256"
run_case "dual_av"        "av"    "0"  "1200" "128" "256"
run_case "pure_video"     "video" "0"  "1200" "128" "256"

echo ""
echo "=========================================================="
echo ">>> Benchmark complete! Station config restored."
echo "=========================================================="
