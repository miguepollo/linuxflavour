#!/bin/sh
# Idle RAM of LXDE, LXQt and Xfce on the dummy X session.
set -u
export DEBIAN_FRONTEND=noninteractive
rm -f /etc/resolv.conf
printf 'nameserver 1.1.1.1\nnameserver 8.8.8.8\n' > /etc/resolv.conf
OUT=/mnt/host/desktop-runs.txt
: > "$OUT"

mem_used() {
    awk '/^MemTotal:/ { t = $2 } /^MemAvailable:/ { a = $2 } END { print t - a }' /proc/meminfo
}

log() { printf '%s\n' "$*"; }

i=0
while [ "$i" -lt 30 ]; do
    getent hosts deb.debian.org >/dev/null 2>&1 && break
    i=$((i + 1))
    sleep 1
done
apt-get update

apt-get install -y -o APT::Install-Recommends=false \
    xserver-xorg-core xserver-xorg-video-dummy x11-xserver-utils dbus-x11
id flavour >/dev/null 2>&1 || useradd -m -s /bin/sh flavour

cat > /tmp/xorg-dummy.conf << 'EOF'
Section "Device"
    Identifier "dummy"
    Driver "dummy"
EndSection
Section "Monitor"
    Identifier "monitor"
    HorizSync 28.0-80.0
    VertRefresh 48.0-75.0
EndSection
Section "Screen"
    Identifier "screen"
    Device "dummy"
    Monitor "monitor"
    DefaultDepth 24
    SubSection "Display"
        Depth 24
        Modes "1280x720"
    EndSubSection
EndSection
EOF
Xorg :99 -config /tmp/xorg-dummy.conf -noreset -nolisten tcp >/tmp/xorg.log 2>&1 &
n=0
while [ "$n" -lt 20 ]; do
    DISPLAY=:99 xdpyinfo >/dev/null 2>&1 && break
    n=$((n + 1))
    sleep 1
done
DISPLAY=:99 xhost +local: >/dev/null 2>&1 || true

# logind is masked in the base. A desktop session needs it and D-Bus.
for unit in dbus.service dbus.socket systemd-logind.service; do
    if [ -L "/etc/systemd/system/$unit" ]; then
        rm -f "/etc/systemd/system/$unit"
    fi
done
systemctl daemon-reload || true
systemctl start dbus.socket || true

measure_de() {
    name=$1
    packages=$2
    command=$3
    log "install $name"
    if ! apt-get install -y -o APT::Install-Recommends=false $packages; then
        echo "$name install-failed" >> "$OUT"
        return
    fi
    su -s /bin/sh flavour -c "DISPLAY=:99 $command" >/tmp/de.log 2>&1 &
    pid=$!
    sleep 30
    used=$(mem_used)
    alive=no
    if kill -0 "$pid" 2>/dev/null; then
        alive=yes
    fi
    echo "$name $used alive=$alive" >> "$OUT"
    log "$name used_kib=$used alive=$alive"
    kill "$pid" 2>/dev/null || true
    pkill -u flavour 2>/dev/null || true
    sleep 2
    # shellcheck disable=SC2086
    apt-get purge -y $packages || true
    apt-get autoremove --purge -y || true
}

measure_de lxde "lxde-core" "startlxde"
measure_de lxqt "lxqt-core" "startlxqt"
measure_de xfce "xfce4" "startxfce4"
log "desktop measurement finished"
sync
