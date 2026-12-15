#!/bin/sh
set -eu
ROOT=${YAM_ROOT:-/data/yam}
DATA=${ALICE_STATION_DATA:-$ROOT/var/local.yartc-station}
BIN=$ROOT/bin/yartc-station-core
SELF=$ROOT/share/local.yartc-station/service.sh
MANAGER=$DATA/manager.pid
CHILD=$DATA/child.pid
export GOMEMLIMIT=32MiB GOGC=70
owned_manager(){ [ -r "$MANAGER" ] || return 1; p=$(cat "$MANAGER"); [ -r "/proc/$p/cmdline" ] && tr '\000' ' ' <"/proc/$p/cmdline" | grep -Fq "$SELF run"; }
owned_child(){ [ -r "$CHILD" ] || return 1; c=$(cat "$CHILD"); case "$(readlink "/proc/$c/exe" 2>/dev/null)" in */yartc-station/*/bin/yartc-station-core*) return 0;; esac;return 1; }
# A killed manager leaves its child and firewall rules behind.
drop_orphans(){
 if owned_child;then kill -TERM "$c" 2>/dev/null||true;n=0;while owned_child && [ "$n" -lt 10 ];do sleep 1;n=$((n+1));done;if owned_child;then kill -KILL "$c" 2>/dev/null||true;fi;fi
 iptables -w -S OUTPUT 2>/dev/null | grep -e "--comment yartc-station-" | sed "s/^-A/-D/" | while read -r r;do iptables -w $r||true;done
 rm -f "$CHILD"
}
fix_owner(){ [ "$(id -u)" != 0 ] || chown -R 20070:20070 "$DATA" 2>/dev/null || true; }
case "${1:-status}" in
setup)
 [ "$(id -u)" = 0 ] || { echo 'Root required'; exit 1; }
 [ "$#" = 3 ] || { echo 'setup <private-dashboard.json> <private-exit.json>'; exit 2; }
 mkdir -p "$DATA";chmod 700 "$DATA"
 "$BIN" --data "$DATA" --setup "$2"
 cp "$3" "$DATA/exit.json";chmod 600 "$DATA/exit.json"
 fix_owner
 echo 'Setup complete. Initial API password is in admin-password.txt.'
 ;;
enable)
 [ -s "$DATA/dashboard.json" ] || { echo 'Run setup first'; exit 1; }
 touch "$DATA/autostart"
 target=/etc/init.d/S99yartc
 if [ -e "$target" ] && ! grep -q yartc-owned-init "$target"; then echo 'Unrelated init file exists'; exit 1; fi
 original_ro=0
 if awk '$2=="/" && $4 ~ /(^|,)ro(,|$)/ {f=1} END {exit !f}' /proc/mounts; then original_ro=1;mount -o remount,rw /;trap 'mount -o remount,ro /' EXIT INT TERM;fi
 printf '#!/bin/sh\n# yartc-owned-init\nYAM_ROOT="%s"\nexport YAM_ROOT\ncase "$1" in start) [ ! -e "%s/autostart" ] || "%s/bin/yartc-station" start;; stop) "%s/bin/yartc-station" stop;; esac\n' "$ROOT" "$DATA" "$ROOT" "$ROOT" > "$target"
 chmod 755 "$target"
 if [ "$original_ro" = 1 ];then mount -o remount,ro /;trap - EXIT INT TERM;fi
 "$ROOT/bin/yartc-station" start
 ;;
disable) rm -f "$DATA/autostart";"$ROOT/bin/yartc-station" stop;;
start)
 if owned_manager;then echo 'Station service already running';exit 0;fi
 # adbd kills everything in the session of a closed shell, so nohup alone is
 # not enough: give the manager its own session and wait until it is there.
 detach=;if command -v setsid >/dev/null;then detach=setsid;fi
 $detach nohup /bin/sh "$SELF" run >"$DATA/manager.log" 2>&1 </dev/null &
 n=0;until owned_manager;do
  [ "$n" -lt 10 ] || { echo 'Station service did not start';cat "$DATA/manager.log";exit 1; }
  sleep 1;n=$((n+1))
 done
 echo 'Station service starting; HTTPS API port 8789'
 ;;
stop)
 if owned_manager;then kill -TERM "$p";n=0;while owned_manager && [ "$n" -lt 15 ];do sleep 1;n=$((n+1));done;fi
 if owned_manager;then echo 'Station service did not stop';exit 1;fi
 drop_orphans
 echo 'Station service stopped'
 ;;
restart)
 "$ROOT/bin/yartc-station" stop
 "$ROOT/bin/yartc-station" start
 ;;
status)
 if [ -s "$DATA/dashboard.json" ];then
  "$BIN" --data "$DATA" ctl status
 elif owned_manager;then
  echo 'service: running'
 else
  echo 'service: stopped'
 fi
 ;;
vpn|outbound|label|pair|cloud|password)
 "$BIN" --data "$DATA" ctl "$@"
 fix_owner
 ;;
renew-cert)
 if owned_manager;then echo 'Stop service before renewing certificate'; exit 1; fi
 "$BIN" --data "$DATA" --renew-cert
 fix_owner
 echo 'Certificate renewed'
 ;;
logs)
 [ -r "$DATA/service.log" ] || { echo 'No logs yet'; exit 0; }
 tail -n "${2:-50}" "$DATA/service.log"
 ;;
info)
 echo 'HTTPS API: https://<station-address>:8789/api/*'
 echo "Initial password: $DATA/admin-password.txt"
 ;;
run)
 [ "$(id -u)" = 0 ] || { echo 'Root manager required';exit 1; }
 if owned_manager;then echo 'Manager exists';exit 1;fi
 drop_orphans
 umask 077;echo $$ >"$MANAGER";COMMENT=yartc-station-$$
 rule(){ iptables -w "$@" OUTPUT -p tcp --dport 5081 -m owner --uid-owner 0 -m comment --comment "$COMMENT" -j REJECT; }
 cleanup(){ trap - EXIT INT TERM;if owned_child;then kill -TERM "$c" 2>/dev/null||true;n=0;while owned_child && [ "$n" -lt 10 ];do sleep 1;n=$((n+1));done;if owned_child;then kill -KILL "$c" 2>/dev/null||true;fi;fi;rule -D 2>/dev/null||true;rm -f "$MANAGER" "$CHILD"; }
 trap cleanup EXIT;trap 'cleanup;exit 0' INT TERM
 (parent=$$;while [ -r "/proc/$parent/cmdline" ] && tr '\000' ' ' <"/proc/$parent/cmdline" | grep -Fq "$SELF run";do sleep 5;done;rule -D 2>/dev/null||true) >/dev/null 2>&1 </dev/null &
 while :;do
  if [ -f "$DATA/receiver.enabled" ];then rule -C 2>/dev/null||rule -I;fi
  nohup "$BIN" --data "$DATA" --drop-uid 20070 >"$DATA/service.log" 2>&1 </dev/null &
  echo $! >"$CHILD";sleep 1
  while owned_child;do
   if [ -f "$DATA/receiver.enabled" ];then rule -C 2>/dev/null||rule -I;else rule -D 2>/dev/null||true;fi
   sleep 2
  done
  rule -D 2>/dev/null||true;sleep 3
 done
 ;;
*) echo 'Usage: yartc-station setup|enable|disable|start|stop|restart|status|vpn|outbound|label|pair|cloud|password|renew-cert|logs|info';exit 2;;
esac
