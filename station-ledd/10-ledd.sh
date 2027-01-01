#!/system/bin/sh
# LED display owner selection: "charlotte" (station-ledd) or "alice" (stock Alice).
# Persisted in /data/adb/ledd/display_mode; default is charlotte.
MODE="$(cat /data/adb/ledd/display_mode 2>/dev/null)"
[ "$MODE" = "alice" ] || MODE="charlotte"

if [ "$MODE" = "alice" ]; then
    rm -f /data/adb/ledd/ledd.pid
    chmod 660 /dev/graphics/fb4 /dev/graphics/fb5 2>/dev/null
    exit 0
fi

# Charlotte mode: station-ledd owns LED rendering on fb4/fb5. fb stays 0660
# so the patched ServicesIosdk APK can open it; its LED mmap is anonymous, so
# stock Alice never writes to the real LED memory.
chmod 660 /dev/graphics/fb4 /dev/graphics/fb5 2>/dev/null
chmod 644 /sys/class/backlight/fb4/brightness /sys/class/backlight/fb5/brightness 2>/dev/null

if [ -f /data/adb/ledd/ledd.pid ]; then
    OLD="$(cat /data/adb/ledd/ledd.pid 2>/dev/null)"
    if [ -n "$OLD" ] && kill -0 "$OLD" 2>/dev/null && grep -q "station-ledd" "/proc/$OLD/cmdline" 2>/dev/null; then
        exit 0
    fi
fi
rm -f /data/adb/ledd/ledd.pid
/data/adb/bin/station-ledd </dev/null >/dev/null 2>&1 &
