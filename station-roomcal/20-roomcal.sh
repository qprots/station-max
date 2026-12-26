#!/system/bin/sh
if [ -x /data/adb/bin/station-roomcal ]; then
    /data/adb/bin/station-roomcal --apply-saved >/dev/null 2>&1 || true
fi
