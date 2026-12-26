#!/system/bin/sh
# Periodically snapshots Google account DBs while GMS overlay is mounted
# so sys-overlay.sh can restore them after Boot 1 wipes them.

PIDFILE="/data/adb/accounts_bak.pid"
BAK="/data/adb/accounts_bak"
TMP="/data/adb/accounts_bak.tmp"
OLD="/data/adb/accounts_bak.old"
CE_DIR="/data/system_ce/0"
DE_DIR="/data/system_de/0"
AUTH_XML="/data/system/users/0/registered_services/android.accounts.AccountAuthenticator.xml"

if [ -f "$PIDFILE" ]; then
    OLD_PID="$(cat "$PIDFILE" 2>/dev/null)"
    if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null \
            && grep -q "30-account-sync" "/proc/$OLD_PID/cmdline" 2>/dev/null; then
        exit 0
    fi
fi

(
    trap '' HUP
    LAST_SIG=""
    sleep 25
    while true; do
        if [ -f /dev/.overlay_applied ] \
                && grep -q " /system/priv-app/PrebuiltGmsCorePano " /proc/mounts \
                && [ -n "$(pidof system_server 2>/dev/null)" ] \
                && [ -f "$CE_DIR/accounts_ce.db" ] \
                && [ -f "$DE_DIR/accounts_de.db" ]; then
            SIG="$(ls -l "$CE_DIR/accounts_ce.db" "$CE_DIR/accounts_ce.db-wal" "$DE_DIR/accounts_de.db" 2>/dev/null)"
            if [ "$SIG" != "$LAST_SIG" ] || [ ! -f "$BAK/.valid" ]; then
                rm -rf "$TMP"
                mkdir -p "$TMP"
                cp "$CE_DIR/accounts_ce.db" "$TMP/accounts_ce.db" 2>/dev/null
                [ -s "$CE_DIR/accounts_ce.db-wal" ] && cp "$CE_DIR/accounts_ce.db-wal" "$TMP/accounts_ce.db-wal" 2>/dev/null
                cp "$DE_DIR/accounts_de.db" "$TMP/accounts_de.db" 2>/dev/null
                [ -f "$AUTH_XML" ] && cp "$AUTH_XML" "$TMP/android.accounts.AccountAuthenticator.xml" 2>/dev/null
                if [ -s "$TMP/accounts_ce.db" ] && [ -s "$TMP/accounts_de.db" ]; then
                    touch "$TMP/.valid"
                    rm -rf "$OLD"
                    [ -d "$BAK" ] && mv "$BAK" "$OLD"
                    mv "$TMP" "$BAK"
                    rm -rf "$OLD"
                    sync
                    LAST_SIG="$SIG"
                else
                    rm -rf "$TMP"
                fi
            fi
        fi
        sleep 15
    done
) </dev/null >/dev/null 2>&1 &
echo "$!" > "$PIDFILE"
