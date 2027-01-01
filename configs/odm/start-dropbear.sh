#!/system/bin/sh
# Dropbear SSH startup script for Yandex Station Max
# Waits for SELinux Permissive and sets up /system/etc mount safely

# 1. Wait for SELinux Permissive (up to 60s)
for i in $(seq 1 60); do
    if [ "$(cat /sys/fs/selinux/enforce 2>/dev/null)" = "0" ]; then
        break
    fi
    sleep 1
done

# Sync userspace SELinux status page
/vendor/bin/setenforce 0 2>/dev/null
echo 0 > /sys/fs/selinux/enforce 2>/dev/null

# 2. Setup /data/dropbear directories
mkdir -p /data/dropbear/.ssh
chmod 755 /data/dropbear
chmod 700 /data/dropbear/.ssh
[ -f /data/dropbear/.ssh/authorized_keys ] && chmod 600 /data/dropbear/.ssh/authorized_keys

# 3. Bind-mount /etc/passwd and /etc/shells if not already present
if [ ! -f /etc/passwd ]; then
    mkdir -p /data/dropbear/etc
    cp -a /system/etc/* /data/dropbear/etc/ 2>/dev/null
    echo "root:x:0:0:root:/data/dropbear:/bin/sh" > /data/dropbear/etc/passwd
    echo "root:*:19000:0:99999:7:::" > /data/dropbear/etc/shadow
    cat << "SEOF" > /data/dropbear/etc/shells
/bin/sh
/system/bin/sh
/system/bin/bash
/vendor/xbin/sh
/vendor/xbin/busybox
SEOF
    mount --bind /data/dropbear/etc /system/etc
fi

# Ensure /odm/bin is in mkshrc for interactive subshells
if [ -f /data/dropbear/etc/mkshrc ] && ! grep -q "/odm/bin" /data/dropbear/etc/mkshrc; then
    echo "export PATH=/sbin:/system/sbin:/system/bin:/system/xbin:/vendor/bin:/vendor/xbin:/odm/bin:/data/local/tmp:\$PATH" >> /data/dropbear/etc/mkshrc
fi

# Ensure root .bashrc exists
if [ ! -f /data/dropbear/.bashrc ]; then
    cat << "BEOF" > /data/dropbear/.bashrc
export PATH=/sbin:/system/sbin:/system/bin:/system/xbin:/vendor/bin:/vendor/xbin:/odm/bin:/data/local/tmp:\$PATH
export HOME=/data/dropbear
export TERM=xterm-256color
alias ll="ls -la"
alias bb="/vendor/xbin/busybox"
BEOF
    chmod 644 /data/dropbear/.bashrc
fi

# CRITICAL: Preserve execute permissions on directories!
# Never do "chmod 644 /data/dropbear/etc/*" as it strips +x from permissions/cacerts/selinux!
find /data/dropbear/etc -type d -exec chmod 755 {} +
find /data/dropbear/etc -type f -exec chmod 644 {} +
chcon -R u:object_r:system_file:s0 /data/dropbear/etc

# 4. Host keys & su authentication key
HK_ED25519="/data/dropbear/dropbear_ed25519_host_key"
HK_RSA="/data/dropbear/dropbear_rsa_host_key"
SU_KEY="/data/dropbear/id_su"

[ -x /odm/bin/dropbearkey ] && DBK="/odm/bin/dropbearkey" || ([ -x /data/local/tmp/dropbearkey ] && DBK="/data/local/tmp/dropbearkey" || DBK="/data/local/tmp/dropbearmulti dropbearkey")
[ -x /odm/bin/dropbear ] && DBB="/odm/bin/dropbear" || ([ -x /data/local/tmp/dropbear ] && DBB="/data/local/tmp/dropbear" || DBB="/data/local/tmp/dropbearmulti dropbear")

if [ ! -f "$HK_ED25519" ]; then
    $DBK -t ed25519 -f "$HK_ED25519"
fi
if [ ! -f "$HK_RSA" ]; then
    $DBK -t rsa -s 2048 -f "$HK_RSA"
fi
if [ ! -f "$SU_KEY" ]; then
    $DBK -t ed25519 -f "$SU_KEY"
    $DBK -y -f "$SU_KEY" 2>/dev/null | grep "^ssh-" >> /data/dropbear/.ssh/authorized_keys || true
    chmod 600 "$SU_KEY"
fi

# Ensure id_su public key is authorized from loopback (for /odm/bin/su)
SU_PUB="$($DBK -y -f "$SU_KEY" 2>/dev/null | grep '^ssh-')"
if [ -n "$SU_PUB" ] && ! grep -q "$(echo "$SU_PUB" | awk '{print $2}')" /data/dropbear/.ssh/authorized_keys 2>/dev/null; then
    echo "from=\"127.0.0.1\" $SU_PUB" >> /data/dropbear/.ssh/authorized_keys
    chmod 600 /data/dropbear/.ssh/authorized_keys
fi

# 5. Standard Android PATH
export PATH=/sbin:/system/sbin:/system/bin:/system/xbin:/vendor/bin:/vendor/xbin:/odm/bin:/data/local/tmp:$PATH

# 5b. Apply shared microphone (PDM/TDM/loopback) for stock Alice and local capture clients
if [ -x /odm/bin/audio-share-init.sh ]; then
    /odm/bin/audio-share-init.sh
fi

# 6. Start dropbear daemon on port 2222 if not already running
if ! pgrep -f "dropbear.*2222" > /dev/null; then
    "$DBB" -e -s -g -j -k -r "$HK_ED25519" -r "$HK_RSA" -p 2222 -E 2>>/data/dropbear/dropbear.log &
fi

# 7. Launch AirPlay 2 daemon if present
if [ -x /odm/bin/start-airplay2.sh ]; then
    /odm/bin/start-airplay2.sh &
fi

# 8. Launch Standalone Quasar Bridge daemon if present
if [ -x /odm/bin/start-quasar.sh ]; then
    /odm/bin/start-quasar.sh &
fi


# 8a. Prepare ServicesIosdk volume/LED plugin for the selected LED display mode
if [ -x /data/adb/post-boot.d/05-sdk-patch.sh ]; then
    /data/adb/post-boot.d/05-sdk-patch.sh
fi

# 8b. Station LED matrix/ring daemon (station-ledd)
if [ -x /data/adb/post-boot.d/10-ledd.sh ]; then
    /data/adb/post-boot.d/10-ledd.sh
fi

# 9. Launch Station Max Web Panel if present
if [ -x /odm/bin/start-panel.sh ]; then
    /odm/bin/start-panel.sh &
fi

# 10. Apply saved Station RoomCal hardware DSP settings (SY6045S)
if [ -x /data/adb/bin/station-roomcal ]; then
    /data/adb/bin/station-roomcal --apply-saved >/dev/null 2>&1 || true
fi

# 11. Quasar BLE-HID bridge for Xiaomi RC remote
if [ -x /data/adb/bin/start-blehid.sh ]; then
    /data/adb/bin/start-blehid.sh
fi

# Audio-share shim diagnostic log
: > /data/local/tmp/pdm_shim.log 2>/dev/null; chmod 666 /data/local/tmp/pdm_shim.log 2>/dev/null

# 12. Launch YaRTC VPN exit daemon if present (optional, guarded)
if [ -x /odm/bin/start-yartc.sh ]; then
    /odm/bin/start-yartc.sh &
fi
