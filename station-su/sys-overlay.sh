#!/system/bin/sh
OV="/data/adb/overlay"
LOG="$OV/boot.log"

[ -f /dev/.overlay_applied ] && exit 0
[ -f "$OV/disabled" ] && exit 0

CNT=0
if [ -f "$OV/.bootcount" ]; then
    CNT="$(cat "$OV/.bootcount" 2>/dev/null || echo 0)"
fi
case "$CNT" in
    ''|*[!0-9]*) CNT=0 ;;
esac

if [ "$CNT" -ge 2 ]; then
    echo "$(date 2>/dev/null): Bootloop guard triggered (cnt=$CNT) - skipping overlays" >> "$LOG"
    exit 0
fi

echo "$((CNT + 1))" > "$OV/.bootcount"
sync

echo "=== boot cnt=$((CNT + 1)) ===" > "$LOG"

if [ -d /data/dropbear/etc/permissions ] && ! grep -q " /system/etc " /proc/mounts; then
    mount -o bind /data/dropbear/etc /system/etc >> "$LOG" 2>&1
fi

/odm/bin/magic-mount "/system/priv-app"  "/data/adb/stash_priv" "$OV/hide_priv_app.txt"  "$OV/priv-app"   >> "$LOG" 2>&1
/odm/bin/magic-mount "/system/app"       "/data/adb/stash_app"  "$OV/hide_app.txt"       "$OV/app"        >> "$LOG" 2>&1
/odm/bin/magic-mount "/vendor/app"       "/data/adb/stash_vend" "$OV/hide_vendor_app.txt" "$OV/vendor-app" >> "$LOG" 2>&1
/odm/bin/magic-mount "/vendor/priv-app"  "/data/adb/stash_vpriv" "$OV/hide_vendor_priv_app.txt" "$OV/vendor-priv-app" >> "$LOG" 2>&1
/odm/bin/magic-mount "/system/framework" "/data/adb/stash_fw"   "$OV/hide_framework.txt" "$OV/framework"  >> "$LOG" 2>&1

touch /dev/.overlay_applied

# Stop Boot 1 zygote/system_server cleanly before restoring account DBs
/system/bin/stop zygote 2>/dev/null
/system/bin/stop zygote_secondary 2>/dev/null
PIDS="$(pidof zygote64 zygote system_server 2>/dev/null)"
if [ -n "$PIDS" ]; then
    kill -9 $PIDS 2>/dev/null
fi
w=0
while [ "$w" -lt 15 ] && [ -n "$(pidof system_server zygote64 zygote 2>/dev/null)" ]; do
    sleep 0.2
    w=$((w + 1))
done

# Restore account DBs wiped by Boot 1 AccountManagerService (before GMS was mounted)
BAK="/data/adb/accounts_bak"
if [ -f "$BAK/.valid" ] && [ -f "$BAK/accounts_ce.db" ] && [ -f "$BAK/accounts_de.db" ]; then
    rm -f /data/system_ce/0/accounts_ce.db-wal /data/system_ce/0/accounts_ce.db-shm
    rm -f /data/system_de/0/accounts_de.db-journal /data/system_de/0/accounts_de.db-wal /data/system_de/0/accounts_de.db-shm
    cp "$BAK/accounts_ce.db" /data/system_ce/0/accounts_ce.db
    [ -s "$BAK/accounts_ce.db-wal" ] && cp "$BAK/accounts_ce.db-wal" /data/system_ce/0/accounts_ce.db-wal
    cp "$BAK/accounts_de.db" /data/system_de/0/accounts_de.db
    chown 1000:1000 /data/system_ce/0/accounts_ce.db* /data/system_de/0/accounts_de.db* 2>/dev/null
    chmod 0660 /data/system_ce/0/accounts_ce.db* /data/system_de/0/accounts_de.db* 2>/dev/null
    chcon u:object_r:system_data_file:s0 /data/system_ce/0/accounts_ce.db* /data/system_de/0/accounts_de.db* 2>/dev/null
    if [ -f "$BAK/android.accounts.AccountAuthenticator.xml" ]; then
        mkdir -p /data/system/users/0/registered_services
        cp "$BAK/android.accounts.AccountAuthenticator.xml" /data/system/users/0/registered_services/android.accounts.AccountAuthenticator.xml
        chown 1000:1000 /data/system/users/0/registered_services/android.accounts.AccountAuthenticator.xml 2>/dev/null
        chmod 0600 /data/system/users/0/registered_services/android.accounts.AccountAuthenticator.xml 2>/dev/null
        chcon u:object_r:system_data_file:s0 /data/system/users/0/registered_services/android.accounts.AccountAuthenticator.xml 2>/dev/null
    fi
    sync
    echo "restored Google account DBs from $BAK" >> "$LOG"
fi

# Start Boot 2 zygote with GMS mounted and account DBs restored
/system/bin/start zygote 2>/dev/null
/system/bin/start zygote_secondary 2>/dev/null
sleep 2

i=0
while [ "$i" -lt 60 ]; do
    if [ "$(/system/bin/getprop sys.boot_completed 2>/dev/null)" = "1" ] && [ -n "$(pidof system_server 2>/dev/null)" ]; then
        echo 0 > "$OV/.bootcount"
        sync
        echo "overlay boot verified OK (${i}s)" >> "$LOG"
        if [ -d /data/adb/post-boot.d ]; then
            for s in /data/adb/post-boot.d/*.sh; do
                [ -x "$s" ] && "$s" >> "$LOG" 2>&1
            done
        fi
        exit 0
    fi
    sleep 1
    i=$((i + 1))
done
echo "overlay wait timeout (60s)" >> "$LOG"
exit 0
