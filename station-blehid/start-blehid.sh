#!/system/bin/sh
# Quasar BLE-HID bridge for Xiaomi RC remote (GATT, no bonding required)
PID=/data/adb/blehid.pid
LOG=/data/adb/blehid.log
DEX=/data/adb/bin/blehid.dex

if [ -f "$PID" ]; then
    OLD="$(cat "$PID" 2>/dev/null)"
    if [ -n "$OLD" ] && kill -0 "$OLD" 2>/dev/null && grep -q "BleHidDaemon" "/proc/$OLD/cmdline" 2>/dev/null; then
        exit 0
    fi
fi

if [ -f "$DEX" ]; then
    # Xiaomi RC sends an SMP pairing request on GATT connect; stock Bluetooth
    # cannot complete it and shows com.android.tv.settings pairing dialog.
    # The custom GATT bridge works without bonding, so suppress that dialog.
    pm disable --user 0 com.android.tv.settings/.accessories.BluetoothPairingRequest >/dev/null 2>&1 || true
    pm disable --user 0 com.android.tv.settings/.accessories.BluetoothPairingDialog >/dev/null 2>&1 || true
    (
        trap '' HUP
        exec env CLASSPATH="$DEX" /system/bin/app_process /system/bin BleHidDaemon
    ) >> "$LOG" 2>&1 &
    echo "$!" > "$PID"
fi
