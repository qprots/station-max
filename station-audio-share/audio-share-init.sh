#!/system/bin/sh
# Apply audio-sharing bind mounts and restart audioserver/HAL once per boot.
LOG=/data/local/tmp/audio-share-init.log
mkdir -p /data/local/tmp
exec >>"$LOG" 2>&1
echo "=== $(date) audio-share-init ==="
SRC_XML=/odm/etc/audio_policy_configuration.xml
SRC_WRAP=/odm/bin/audio_hal_wrap.sh
SRC_SHIM=/odm/lib/libpdm_shim.so
[ -f "$SRC_XML" ] || { echo "missing $SRC_XML"; exit 0; }
[ -f "$SRC_WRAP" ] || { echo "missing $SRC_WRAP"; exit 0; }
[ -f "$SRC_SHIM" ] || { echo "missing $SRC_SHIM"; exit 0; }
if ! grep -q "/vendor/etc/audio_policy_configuration.xml" /proc/mounts; then
    mount --bind "$SRC_XML" /vendor/etc/audio_policy_configuration.xml || { echo "xml bind failed"; exit 1; }
fi
if ! grep -q "/vendor/bin/hw/android.hardware.audio@2.0-service" /proc/mounts; then
    mount --bind "$SRC_WRAP" /vendor/bin/hw/android.hardware.audio@2.0-service || { echo "wrap bind failed"; exit 1; }
fi
if ! pidof audio_hal_real >/dev/null 2>&1; then
    p=$(pidof audioserver)
    echo "restarting audioserver pid=$p"
    [ -n "$p" ] && kill -9 "$p"
fi
exit 0
