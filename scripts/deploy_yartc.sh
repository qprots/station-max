#!/usr/bin/env bash
# deploy_yartc.sh - Build, configure, and deploy YaRTC VPN exit node onto Yandex Station Max
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

if [ -f "${ROOT_DIR}/.station_env" ]; then
    # shellcheck disable=SC1091
    source "${ROOT_DIR}/.station_env"
fi

STATION_IP=""
RECONFIGURE=false
SKIP_PAIR=false
CLOUD_FILE=""
LABEL="Станция Макс"

while [[ $# -gt 0 ]]; do
    case "$1" in
        --reconfigure)
            RECONFIGURE=true
            shift
            ;;
        --skip-pair)
            SKIP_PAIR=true
            shift
            ;;
        --cloud)
            CLOUD_FILE="${2:-}"
            shift 2
            ;;
        --label)
            LABEL="${2:-Станция Макс}"
            shift 2
            ;;
        -h|--help)
            echo "Usage: $0 [STATION_IP] [--reconfigure] [--skip-pair] [--cloud path/to/cloud.json] [--label \"Name\"]"
            exit 0
            ;;
        *)
            if [ -z "${STATION_IP}" ]; then
                STATION_IP="$1"
            fi
            shift
            ;;
    esac
done

if [ -z "${STATION_IP}" ]; then
    read -rp "Enter Station Max IP address (e.g. 192.168.1.50): " STATION_IP
    while [ -z "${STATION_IP}" ]; do
        read -rp "Station IP is required. Please enter Station Max IP: " STATION_IP
    done
fi

SSH_PORT="${SSH_PORT:-2222}"
SSH_CMD=(ssh -o StrictHostKeyChecking=no -p "${SSH_PORT}" "root@${STATION_IP}")

echo "=========================================================="
echo ">>> Deploying YaRTC VPN Exit onto Station Max"
echo ">>> Target Station IP: ${STATION_IP}:${SSH_PORT}"
echo "=========================================================="

# 1. Verify SSH connectivity & SELinux
echo "[1/6] Verifying SSH root connectivity..."
if ! "${SSH_CMD[@]}" "id" >/dev/null 2>&1; then
    echo "[-] Error: Unable to connect via SSH to root@${STATION_IP}:${SSH_PORT}"
    exit 1
fi
ENFORCE="$("${SSH_CMD[@]}" "cat /sys/fs/selinux/enforce 2>/dev/null || echo 1" | tr -d '\r\n')"
if [ "${ENFORCE}" != "0" ]; then
    echo "[!] SELinux enforce is ${ENFORCE}. Triggering fix-enforce..."
    "${SSH_CMD[@]}" "/odm/bin/fix-enforce.sh &" || true
    sleep 3
fi
echo "[+] Root SSH connection OK."

# 2. Build arm64 binary if Go is available
echo "[2/6] Building yartc-station-arm64..."
BIN_OUT="${ROOT_DIR}/binaries/yartc-station-arm64"
if command -v go >/dev/null 2>&1; then
    mkdir -p "${ROOT_DIR}/binaries"
    GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go -C "${ROOT_DIR}/yartc" build \
        -tags station_only -trimpath -ldflags="-s -w" \
        -o "${BIN_OUT}.tmp" ./station/cmd/yartc-station
    mv -f "${BIN_OUT}.tmp" "${BIN_OUT}"
    chmod 755 "${BIN_OUT}"
    echo "[+] Built ${BIN_OUT} ($(ls -lh "${BIN_OUT}" | awk '{print $5}'))"
elif [ ! -f "${BIN_OUT}" ]; then
    echo "[-] Error: Go compiler not found and ${BIN_OUT} is missing!"
    exit 1
fi

# 3. Install binary and ODM scripts onto Station Max
echo "[3/6] Installing /odm/bin/yartc-station, yartcctl, and start-yartc.sh..."
"${SSH_CMD[@]}" "cat > /data/local/tmp/yartc-station.new" < "${BIN_OUT}"
"${SSH_CMD[@]}" "cat > /data/local/tmp/start-yartc.sh.new" < "${ROOT_DIR}/configs/odm/start-yartc.sh"
"${SSH_CMD[@]}" "cat > /data/local/tmp/yartcctl.new" < "${ROOT_DIR}/configs/odm/yartcctl"
"${SSH_CMD[@]}" "cat > /data/local/tmp/start-dropbear.sh.new" < "${ROOT_DIR}/configs/odm/start-dropbear.sh"

"${SSH_CMD[@]}" '
    set -eu
    /odm/bin/start-yartc.sh stop >/dev/null 2>&1 || true
    mount -o remount,rw /odm
    mv -f /data/local/tmp/yartc-station.new /odm/bin/yartc-station
    mv -f /data/local/tmp/start-yartc.sh.new /odm/bin/start-yartc.sh
    mv -f /data/local/tmp/yartcctl.new /odm/bin/yartcctl
    mv -f /data/local/tmp/start-dropbear.sh.new /odm/bin/start-dropbear.sh
    chmod 755 /odm/bin/yartc-station /odm/bin/start-yartc.sh /odm/bin/yartcctl /odm/bin/start-dropbear.sh
    chcon u:object_r:adbd_exec:s0 /odm/bin/yartc-station /odm/bin/start-yartc.sh /odm/bin/yartcctl /odm/bin/start-dropbear.sh 2>/dev/null || true
    sync
    mount -o remount,ro /odm
    if [ -f /data/local/tmp/cmdin ] && ! grep -q "start-yartc.sh" /data/local/tmp/cmdin; then
        echo "/odm/bin/start-yartc.sh &" >> /data/local/tmp/cmdin
    fi
'
echo "[+] ODM binaries and autostart hooks installed."

# 4. Provision /data/yartc if needed
echo "[4/6] Checking YaRTC station configuration..."
HAS_CFG="$("${SSH_CMD[@]}" "[ -s /data/yartc/dashboard.json ] && [ -s /data/yartc/exit.json ] && echo YES || echo NO" | tr -d '\r\n')"

if [ "${HAS_CFG}" = "NO" ] || [ "${RECONFIGURE}" = true ]; then
    if ! command -v go >/dev/null 2>&1; then
        echo "[-] Error: Go is required on the host to run yartc-prepare for initial Yandex sign-in."
        exit 1
    fi
    TMP_STAGE="$(mktemp -d)"
    chmod 700 "${TMP_STAGE}"
    cleanup_stage() {
        rm -rf "${TMP_STAGE}"
        "${SSH_CMD[@]}" "rm -rf /data/yartc/.staging" >/dev/null 2>&1 || true
    }
    trap cleanup_stage EXIT

    echo "[*] Extracting station OAuth client from /data/data/com.yandex.io.sdk/files/system/quasar.cfg..."
    "${SSH_CMD[@]}" "cat /data/data/com.yandex.io.sdk/files/system/quasar.cfg 2>/dev/null" > "${TMP_STAGE}/quasar.cfg" || true

    PREPARE_ARGS=(-out "${TMP_STAGE}" -require-sip -label "${LABEL}")
    SERIAL="$("${SSH_CMD[@]}" "getprop ro.serialno 2>/dev/null | tr -cd 'A-Za-z0-9_.+-'" || true)"
    if [ -n "${SERIAL}" ]; then
        PREPARE_ARGS+=(-terminal-id "${SERIAL}")
        echo "[*] Using Station Max hardware terminal_id: ${SERIAL}"
    fi
    if grep -q '"authTokenClientId"' "${TMP_STAGE}/quasar.cfg" 2>/dev/null; then
        PREPARE_ARGS+=(-oauth-client "${TMP_STAGE}/quasar.cfg")
    else
        echo "[!] Warning: authTokenClientId not found in quasar.cfg; yartc-prepare will use fallback."
    fi
    if [ -n "${CLOUD_FILE}" ]; then
        PREPARE_ARGS+=(-cloud "${CLOUD_FILE}")
    fi
    if [ "${RECONFIGURE}" = true ]; then
        PREPARE_ARGS+=(-force)
    fi

    echo "[*] Starting Yandex account authorization (scan QR or open link in terminal)..."
    go -C "${ROOT_DIR}/yartc" run ./station/cmd/yartc-prepare "${PREPARE_ARGS[@]}"

    echo "[*] Uploading generated config to /data/yartc..."
    "${SSH_CMD[@]}" "
        set -eu
        mkdir -p /data/yartc/.staging
        chmod 700 /data/yartc /data/yartc/.staging
    "
    "${SSH_CMD[@]}" "cat > /data/yartc/.staging/dashboard-setup.json && chmod 600 /data/yartc/.staging/dashboard-setup.json" < "${TMP_STAGE}/dashboard-setup.json"
    "${SSH_CMD[@]}" "cat > /data/yartc/.staging/exit.json && chmod 600 /data/yartc/.staging/exit.json" < "${TMP_STAGE}/exit.json"

    "${SSH_CMD[@]}" "
        set -eu
        if [ '${RECONFIGURE}' = 'true' ]; then
            rm -f /data/yartc/dashboard.json /data/yartc/exit.json /data/yartc/active-exit.json /data/yartc/accepted-calls.private.json
        fi
        /odm/bin/yartcctl setup /data/yartc/.staging/dashboard-setup.json /data/yartc/.staging/exit.json
        rm -rf /data/yartc/.staging
    "
    rm -rf "${TMP_STAGE}"
    trap - EXIT
else
    echo "[+] Existing /data/yartc configuration preserved (pass --reconfigure to re-init)."
fi

# 5. Start and wait for SIP registration
echo "[5/6] Enabling and starting YaRTC service..."
"${SSH_CMD[@]}" "/odm/bin/yartcctl enable"

READY=false
LAST_STATUS=""
for _ in $(seq 1 20); do
    LAST_STATUS="$("${SSH_CMD[@]}" "/odm/bin/yartcctl status 2>/dev/null || true")"
    if echo "${LAST_STATUS}" | grep -Eq '\(waiting\)|\(calling\)|\(connected\)'; then
        READY=true
        break
    fi
    sleep 2
done

echo "${LAST_STATUS}"
if [ "${READY}" != true ]; then
    echo "[!] Service did not reach waiting/registered state yet. Recent logs:"
    "${SSH_CMD[@]}" "/odm/bin/yartcctl logs 25" || true
else
    echo "[+] YaRTC is registered and waiting for calls on port 8789!"
fi

# 6. Show pairing URI
if [ "${SKIP_PAIR}" != true ] && [ "${READY}" = true ]; then
    echo ""
    echo "[6/6] Generating pairing URI for YaRTC Android app..."
    PAIR_OUT="$("${SSH_CMD[@]}" "/odm/bin/yartcctl pair" || true)"
    echo "${PAIR_OUT}"
    PAIR_URI="$(echo "${PAIR_OUT}" | sed -n 's/^uri: //p' | head -n 1)"
    if [ -n "${PAIR_URI}" ] && command -v python3 >/dev/null 2>&1; then
        python3 - "${PAIR_URI}" << 'PYEOF' || true
import sys
uri = sys.argv[1]
try:
    import qrcode
    qr = qrcode.QRCode(border=1)
    qr.add_data(uri)
    qr.print_ascii(invert=True)
except Exception:
    pass
PYEOF
    fi
fi

echo ""
echo "=========================================================="
echo ">>> Station management on device: /odm/bin/yartcctl"
echo ">>>   status | vpn on|off | outbound direct|socks5|http"
echo ">>>   pair | logs 50 | restart | stop"
echo "=========================================================="
