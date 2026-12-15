#!/system/bin/sh
# Persistent YaRTC VPN exit supervisor & CLI for Yandex Station Max (Android 9 / arm64)
set -eu

DATA="${YARTC_DATA:-/data/yartc}"
BIN="/odm/bin/yartc-station"
SELF="/odm/bin/start-yartc.sh"
MANAGER="$DATA/manager.pid"
CHILD="$DATA/child.pid"
DROP_UID="${YARTC_UID:-20070}"

export PATH=/sbin:/system/sbin:/system/bin:/system/xbin:/vendor/bin:/vendor/xbin:/odm/bin:/data/local/tmp:$PATH
export GOMEMLIMIT="${GOMEMLIMIT:-32MiB}"
export GOGC="${GOGC:-70}"
export SSL_CERT_FILE="/system/etc/ssl/certs/ca-certificates.crt"
export SSL_CERT_DIR="/system/etc/security/cacerts"

wait_boot_ready() {
    i=0
    while [ "$i" -lt 60 ]; do
        if [ "$(cat /sys/fs/selinux/enforce 2>/dev/null || echo 1)" = "0" ]; then
            break
        fi
        sleep 1
        i=$((i + 1))
    done

    i=0
    while [ "$i" -lt 30 ]; do
        if [ "$(getprop sys.boot_completed 2>/dev/null || echo 0)" = "1" ]; then
            break
        fi
        sleep 1
        i=$((i + 1))
    done
}

ensure_etc_certs_dns() {
    mkdir -p /data/dropbear/etc/ssl/certs 2>/dev/null || true
    if [ ! -s /data/dropbear/etc/resolv.conf ]; then
        printf 'nameserver 77.88.8.8\nnameserver 1.1.1.1\n' > /data/dropbear/etc/resolv.conf
    fi
    if [ ! -s /data/dropbear/etc/ssl/certs/ca-certificates.crt ]; then
        if ls /data/dropbear/etc/security/cacerts/*.0 >/dev/null 2>&1; then
            cat /data/dropbear/etc/security/cacerts/*.0 > /data/dropbear/etc/ssl/certs/ca-certificates.crt
        elif ls /system/etc/security/cacerts/*.0 >/dev/null 2>&1; then
            cat /system/etc/security/cacerts/*.0 > /data/dropbear/etc/ssl/certs/ca-certificates.crt
        fi
    fi
    if [ -d /data/dropbear/etc ]; then
        find /data/dropbear/etc -type d -exec chmod 755 {} + 2>/dev/null || true
        find /data/dropbear/etc -type f -exec chmod 644 {} + 2>/dev/null || true
        chcon -R u:object_r:system_file:s0 /data/dropbear/etc 2>/dev/null || true
    fi
}

resolve_yandex_sdk_uid() {
    u="$(cmd package list packages -U com.yandex.io.sdk 2>/dev/null | sed -n 's/^package:com\.yandex\.io\.sdk uid:\([0-9][0-9]*\).*$/\1/p' | head -n 1)"
    if [ -z "$u" ] && [ -d /data/data/com.yandex.io.sdk ]; then
        u="$(stat -c %u /data/data/com.yandex.io.sdk 2>/dev/null || true)"
    fi
    case "$u" in
        ''|*[!0-9]*) return 1 ;;
    esac
    echo "$u"
}

is_manager_pid() {
    [ -n "${1:-}" ] || return 1
    case "$(readlink "/proc/$1/exe" 2>/dev/null || true)" in
        */sh|*/mksh|*/toybox) ;;
        *) return 1 ;;
    esac
    case "$(ps -p "$1" -o args= 2>/dev/null || true)" in
        *"$SELF run"*) return 0 ;;
    esac
    return 1
}

owned_manager() {
    [ -r "$MANAGER" ] || return 1
    p="$(cat "$MANAGER" 2>/dev/null || true)"
    is_manager_pid "$p"
}

owned_child() {
    [ -r "$CHILD" ] || return 1
    c="$(cat "$CHILD" 2>/dev/null || true)"
    [ -n "$c" ] || return 1
    case "$(readlink "/proc/$c/exe" 2>/dev/null || true)" in
        "$BIN"*) return 0 ;;
    esac
    return 1
}

clear_sip_rules() {
    iptables -w -S OUTPUT 2>/dev/null | grep -F "yartc-station-" | sed 's/^-A/-D/' | while read -r r; do
        [ -n "$r" ] && iptables -w $r 2>/dev/null || true
    done
}

drop_orphans() {
    if owned_child; then
        kill -TERM "$c" 2>/dev/null || true
        n=0
        while owned_child && [ "$n" -lt 10 ]; do
            sleep 1
            n=$((n + 1))
        done
        if owned_child; then
            kill -KILL "$c" 2>/dev/null || true
        fi
    fi
    clear_sip_rules
    rm -f "$CHILD"
}

fix_owner() {
    if [ "$(id -u)" = "0" ] && [ -d "$DATA" ]; then
        chown -R "${DROP_UID}:${DROP_UID}" "$DATA" 2>/dev/null || true
    fi
}

rotate_log() {
    if [ -f "$DATA/service.log" ]; then
        sz="$(wc -c < "$DATA/service.log" 2>/dev/null || echo 0)"
        if [ "${sz:-0}" -gt 2097152 ]; then
            mv -f "$DATA/service.log" "$DATA/service.log.1" 2>/dev/null || true
        fi
    fi
}

cmd="${1:-boot}"
case "$cmd" in
    boot)
        wait_boot_ready
        [ -f "$DATA/enabled" ] && [ -s "$DATA/dashboard.json" ] && [ -x "$BIN" ] || exit 0
        exec "$SELF" start
        ;;

    setup)
        [ "$(id -u)" = "0" ] || { echo "Root required"; exit 1; }
        [ "$#" = 3 ] || { echo "Usage: yartcctl setup <dashboard-setup.json> <exit.json>"; exit 2; }
        mkdir -p "$DATA"
        chmod 700 "$DATA"
        "$BIN" --data "$DATA" --setup "$2"
        cp "$3" "$DATA/exit.json"
        chmod 600 "$DATA/exit.json"
        fix_owner
        echo "Setup complete. Initial API password is in $DATA/admin-password.txt"
        ;;

    enable)
        [ -s "$DATA/dashboard.json" ] || { echo "Run setup first"; exit 1; }
        touch "$DATA/enabled"
        chmod 600 "$DATA/enabled"
        fix_owner
        exec "$SELF" start
        ;;

    disable)
        rm -f "$DATA/enabled"
        exec "$SELF" stop
        ;;

    start)
        [ "$(id -u)" = "0" ] || { echo "Root required"; exit 1; }
        [ -x "$BIN" ] || { echo "Missing $BIN"; exit 1; }
        [ -s "$DATA/dashboard.json" ] || { echo "Missing $DATA/dashboard.json; run setup first"; exit 1; }
        ensure_etc_certs_dns
        if owned_manager; then
            echo "YaRTC station service already running"
            exit 0
        fi
        mkdir -p "$DATA"
        chmod 700 "$DATA"
        fix_owner
        detach=""
        if command -v setsid >/dev/null 2>&1; then
            detach="setsid"
        fi
        $detach nohup /system/bin/sh "$SELF" run > "$DATA/manager.log" 2>&1 </dev/null &
        n=0
        until owned_manager; do
            if [ "$n" -ge 15 ]; then
                echo "YaRTC station service did not start"
                cat "$DATA/manager.log" 2>/dev/null || true
                exit 1
            fi
            sleep 1
            n=$((n + 1))
        done
        echo "YaRTC station service started; HTTPS API port 8789"
        ;;

    stop)
        if owned_manager; then
            kill -TERM "$p" 2>/dev/null || true
            n=0
            while owned_manager && [ "$n" -lt 15 ]; do
                sleep 1
                n=$((n + 1))
            done
        fi
        if owned_manager; then
            kill -KILL "$p" 2>/dev/null || true
            sleep 1
        fi
        drop_orphans
        rm -f "$MANAGER"
        echo "YaRTC station service stopped"
        ;;

    restart)
        "$SELF" stop
        exec "$SELF" start
        ;;

    status)
        if [ -s "$DATA/dashboard.json" ]; then
            "$BIN" --data "$DATA" ctl status
        elif owned_manager; then
            echo "service: running"
        else
            echo "service: stopped"
        fi
        ;;

    vpn|outbound|label|pair|cloud|password)
        "$BIN" --data "$DATA" ctl "$@"
        fix_owner
        ;;

    renew-cert)
        if owned_manager; then
            echo "Stop service before renewing certificate"
            exit 1
        fi
        "$BIN" --data "$DATA" --renew-cert
        fix_owner
        echo "Certificate renewed"
        ;;

    logs)
        [ -r "$DATA/service.log" ] || { echo "No logs yet"; exit 0; }
        tail -n "${2:-50}" "$DATA/service.log"
        ;;

    info)
        echo "HTTPS API: https://<station-ip>:8789/api/*"
        echo "Data dir: $DATA"
        echo "Initial password: $DATA/admin-password.txt"
        ;;

    run)
        [ "$(id -u)" = "0" ] || { echo "Root manager required"; exit 1; }
        if owned_manager; then
            echo "Manager already running"
            exit 1
        fi
        drop_orphans
        umask 077
        echo $$ > "$MANAGER"
        COMMENT="yartc-station-$$"
        SDK_UID="$(resolve_yandex_sdk_uid || true)"

        rule() {
            [ -n "$SDK_UID" ] || return 0
            iptables -w "$@" OUTPUT -p tcp --dport 5081 -m owner --uid-owner "$SDK_UID" -m comment --comment "$COMMENT" -j REJECT
        }

        cleanup() {
            trap - EXIT INT TERM
            if owned_child; then
                kill -TERM "$c" 2>/dev/null || true
                n=0
                while owned_child && [ "$n" -lt 10 ]; do
                    sleep 1
                    n=$((n + 1))
                done
                if owned_child; then
                    kill -KILL "$c" 2>/dev/null || true
                fi
            fi
            rule -D 2>/dev/null || true
            rm -f "$MANAGER" "$CHILD"
        }

        trap cleanup EXIT
        trap 'cleanup; exit 0' INT TERM

        (
            parent=$$
            while is_manager_pid "$parent"; do
                sleep 5
            done
            rule -D 2>/dev/null || true
        ) >/dev/null 2>&1 </dev/null &

        while :; do
            ensure_etc_certs_dns
            fix_owner
            rotate_log
            if [ -f "$DATA/runtime.env" ]; then
                set -a
                . "$DATA/runtime.env"
                set +a
            fi
            SDK_UID="$(resolve_yandex_sdk_uid || true)"
            if [ -f "$DATA/receiver.enabled" ]; then
                rule -C 2>/dev/null || rule -I || true
            fi
            nohup "$BIN" --data "$DATA" --drop-uid "$DROP_UID" >> "$DATA/service.log" 2>&1 </dev/null &
            echo $! > "$CHILD"
            sleep 1
            while owned_child; do
                if [ -f "$DATA/receiver.enabled" ]; then
                    rule -C 2>/dev/null || rule -I || true
                else
                    rule -D 2>/dev/null || true
                fi
                sleep 2
            done
            rule -D 2>/dev/null || true
            sleep 3
        done
        ;;

    *)
        echo "Usage: yartcctl setup|enable|disable|start|stop|restart|status|vpn|outbound|label|pair|cloud|password|renew-cert|logs|info"
        exit 2
        ;;
esac
