#!/system/bin/sh
# Prepare ServicesIosdk for the selected LED display mode.
#
# In Charlotte mode stock Alice must initialize its yandexstation_2 plugin
# (VolumeCapability, LED capability, volume reporting) without writing to the
# real LED framebuffers owned by station-ledd. /data/adb/ServicesIosdk.patched.apk
# differs from stock only by mapping the LED framebuffers with
# MAP_PRIVATE|MAP_ANONYMOUS instead of MAP_SHARED, so writes stay in private RAM.
# The patched APK is bind-mounted over the stock APK after PackageManager has
# already scanned the original at boot; the stock file itself is never changed.
# Backlight sysfs is made root-only (0644) in Charlotte mode so stock Alice's
# brightness controller cannot overwrite station-ledd's ALS/manual brightness;
# station-ledd runs as root and still writes it.
MODE="$(cat /data/adb/ledd/display_mode 2>/dev/null)"
[ "$MODE" = "alice" ] || MODE="charlotte"

LOG=/data/adb/ledd/mode-boot.log
APK=/system/priv-app/ServicesIosdk/ServicesIosdk.apk
PATCH=/data/adb/ServicesIosdk.patched.apk

log() {
    echo "$(date '+%Y-%m-%d %H:%M:%S') $*" >> "$LOG" 2>/dev/null
}

if [ "$MODE" = "alice" ]; then
    umount "$APK" 2>/dev/null || true
    chmod 660 /dev/graphics/fb4 /dev/graphics/fb5 2>/dev/null
    chmod 666 /sys/class/backlight/fb4/brightness /sys/class/backlight/fb5/brightness 2>/dev/null
    log "mode=alice original_apk fb=0660 backlight=0666"
    exit 0
fi

chmod 660 /dev/graphics/fb4 /dev/graphics/fb5 2>/dev/null
chmod 644 /sys/class/backlight/fb4/brightness /sys/class/backlight/fb5/brightness 2>/dev/null

if [ ! -f "$PATCH" ]; then
    log "mode=charlotte ERROR patched APK missing: $PATCH"
    exit 0
fi

if ! grep -q " $APK " /proc/mounts 2>/dev/null; then
    mount --bind "$PATCH" "$APK" >> "$LOG" 2>&1
fi
if ! grep -q " $APK " /proc/mounts 2>/dev/null; then
    log "mode=charlotte ERROR failed to mount patched APK"
    exit 0
fi

# Restart already-running stock Alice so it loads the patched native library.
PIDS="$(pidof com.yandex.io.sdk 2>/dev/null)"
if [ -n "$PIDS" ]; then
    for p in $PIDS; do
        kill -9 "$p" 2>/dev/null
    done
    sleep 1
fi

am start-service -n com.yandex.io.sdk/com.yandex.devices.io.service.common.YandexIoBindableService -a ru.yandex.quasar.io.sdk.START_QUASAR_DAEMONS >/dev/null 2>&1
am start-service -n com.yandex.io.sdk/.YandexIoAliceService -a ru.yandex.quasar.io.sdk.START_ALICE_SERVICE >/dev/null 2>&1
am start-service -n com.yandex.io.sdk/.YandexIoConfigService -a com.yandex.tv.action.BIND_YANDEX_IO_CONFIG_SERVICE >/dev/null 2>&1
am start-service -n com.yandex.io.sdk/.iocom.IoSdkIoComHostService -a ru.yandex.quasar.services.iocom.SERVICE >/dev/null 2>&1

i=0
while [ "$i" -lt 60 ]; do
    [ -n "$(pidof com.yandex.io.sdk 2>/dev/null)" ] && break
    sleep 0.2
    i=$((i + 1))
done
log "mode=charlotte patched_apk=mounted fb=0660 backlight=0644 sdk_pid=$(pidof com.yandex.io.sdk 2>/dev/null)"
