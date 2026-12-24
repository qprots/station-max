#!/system/bin/sh
# Starts standalone Zigbee (station-zigbeed :8767) and Matter (station-matterd :8768)
# smart home daemons after boot and grants BLE scan location permission to Charlotte.

BASE="/data/adb/smarthome"
ZB_BIN="/data/adb/bin/station-zigbeed"
ZB_PID="$BASE/zigbeed.pid"
MT_RUN="$BASE/runtime/run-node.sh"
MT_APP="$BASE/matterd/server.mjs"
MT_PID="$BASE/matterd.pid"

mkdir -p "$BASE" "$BASE/matter_storage"

is_running() {
    local pf="$1" pat="$2"
    if [ -f "$pf" ]; then
        local p="$(cat "$pf" 2>/dev/null)"
        if [ -n "$p" ] && kill -0 "$p" 2>/dev/null \
                && grep -q "$pat" "/proc/$p/cmdline" 2>/dev/null; then
            return 0
        fi
    fi
    return 1
}

if [ -x "$ZB_BIN" ] && ! is_running "$ZB_PID" "station-zigbeed"; then
    (
        trap '' HUP
        exec "$ZB_BIN" </dev/null >>"$BASE/zigbeed.log" 2>&1
    ) &
    echo "$!" > "$ZB_PID"
fi

if [ -x "$MT_RUN" ] && [ -f "$MT_APP" ] && ! is_running "$MT_PID" "matterd/server.mjs"; then
    (
        trap '' HUP
        exec "$MT_RUN" "$MT_APP" </dev/null >>"$BASE/matterd.log" 2>&1
    ) &
    echo "$!" > "$MT_PID"
fi

# Ensure Android 9 BLE scanning works for Matter commissioning once system_server is ready
(
    trap '' HUP
    i=0
    while [ "$i" -lt 24 ]; do
        if [ -n "$(pidof system_server 2>/dev/null)" ]; then
            LOC="$(settings get secure location_mode 2>/dev/null)"
            if [ "$LOC" = "0" ] || [ "$LOC" = "null" ] || [ -z "$LOC" ]; then
                settings put secure location_mode 3 >/dev/null 2>&1
            fi
            pm grant com.station.gemini android.permission.ACCESS_FINE_LOCATION >/dev/null 2>&1
            pm grant com.station.gemini android.permission.ACCESS_COARSE_LOCATION >/dev/null 2>&1
            break
        fi
        sleep 5
        i=$((i + 1))
    done
) </dev/null >/dev/null 2>&1 &
