#!/system/bin/sh
# Start Station Max Web Panel on port 8080
BIN=/odm/bin/station-panel
LOG=/data/station-panel/panel.log
if pidof station-panel >/dev/null 2>&1; then
    exit 0
fi
mkdir -p /data/station-panel
cd /data/station-panel || exit 1
"$BIN" -listen 0.0.0.0:8080 >>"$LOG" 2>&1 &
