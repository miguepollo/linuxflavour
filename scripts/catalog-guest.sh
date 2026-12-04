#!/bin/sh
# Measure catalogue apps inside the reference VM.
# RAM is the rise in MemTotal - MemAvailable from just before launch
# to the initial open state. Each package is installed, measured twice,
# then purged.
set -u

export DEBIAN_FRONTEND=noninteractive
export APT_LISTCHANGES_FRONTEND=none
OUT=/mnt/host/catalog-runs.tsv
: > "$OUT"

mem_used() {
    awk '/^MemTotal:/ { t = $2 } /^MemAvailable:/ { a = $2 } END { print t - a }' /proc/meminfo
}

log() {
    printf '%s\n' "$*"
}

apt_install() {
    n=0
    while [ "$n" -lt 4 ]; do
        if apt-get install -y -o APT::Install-Recommends=false "$@"; then
            return 0
        fi
        n=$((n + 1))
        sleep 5
        apt-get update || true
    done
    return 1
}

apt_purge() {
    apt-get purge -y "$@" || true
    apt-get autoremove --purge -y || true
}

setup_user() {
    if ! id flavour >/dev/null 2>&1; then
        useradd -m -s /bin/sh flavour
    fi
}

setup_display() {
    log "installing minimal display (Xorg dummy + twm)"
    apt_install xserver-xorg-core xserver-xorg-video-dummy x11-xserver-utils twm fonts-dejavu-core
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
    i=0
    while [ "$i" -lt 20 ]; do
        if DISPLAY=:99 xdpyinfo >/dev/null 2>&1; then
            break
        fi
        i=$((i + 1))
        sleep 1
    done
    DISPLAY=:99 xhost +SI:localuser:flavour >/dev/null 2>&1 || DISPLAY=:99 xhost +local: >/dev/null 2>&1 || true
    DISPLAY=:99 twm >/tmp/twm.log 2>&1 &
    sleep 2
}

launch_app() {
    command=$1
    graphical=$2
    if [ "$graphical" = "yes" ]; then
        su -s /bin/sh flavour -c "DISPLAY=:99 $command" >/tmp/app.log 2>&1 &
    else
        script -q -c "$command" /tmp/app-typescript >/tmp/app.log 2>&1 &
    fi
    echo $!
}

stop_app() {
    pid=$1
    kill "$pid" 2>/dev/null || true
    pkill -u flavour 2>/dev/null || true
    for name in chromium chrome falkon mpv links w3m neomutt mc vim; do
        pkill -x "$name" 2>/dev/null || true
    done
    sleep 1
    pkill -9 -u flavour 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
}

one_run() {
    pkg=$1
    command=$2
    graphical=$3
    run=$4
    log "run $run install $pkg"
    if ! apt_install "$pkg"; then
        printf '%s|%s|%s|%s|%s|%s|install-failed\n' "$pkg" "-" "$run" "0" "$command" "$graphical" >> "$OUT"
        return 1
    fi
    version=$(dpkg-query -W -f '${Version}' "$pkg" 2>/dev/null || echo unknown)
    sync
    echo 3 > /proc/sys/vm/drop_caches 2>/dev/null || true
    sleep 2
    before=$(mem_used)
    pid=$(launch_app "$command" "$graphical")
    sleep 12
    after=$(mem_used)
    delta=$((after - before))
    alive=yes
    if ! kill -0 "$pid" 2>/dev/null; then
        alive=no
    fi
    stop_app "$pid"
    printf '%s|%s|%s|%s|%s|%s|%s\n' "$pkg" "$version" "$run" "$delta" "$command" "$graphical" "$alive" >> "$OUT"
    log "run $run $pkg delta_kib=$delta alive=$alive"
    apt_purge "$pkg"
    sleep 2
}

measure_pkg() {
    pkg=$1
    command=$2
    graphical=$3
    one_run "$pkg" "$command" "$graphical" 1 || true
    one_run "$pkg" "$command" "$graphical" 2 || true
}

rm -f /etc/resolv.conf
printf 'nameserver 1.1.1.1\nnameserver 8.8.8.8\n' > /etc/resolv.conf
date -u +%Y-%m-%d > /mnt/host/catalog-date.txt
cat /etc/debian_version > /mnt/host/catalog-debian.txt
log "removing leftover catalogue packages"
apt_purge links w3m falkon chromium chromium-common neomutt mpv mc vim \
    xserver-xorg-core xserver-xorg-video-dummy twm || true

i=0
while [ "$i" -lt 30 ]; do
    if getent hosts deb.debian.org >/dev/null 2>&1; then
        break
    fi
    i=$((i + 1))
    sleep 1
done
apt-get update

setup_user
setup_display

# Browsers first, then the other v1 categories.
measure_pkg links "links" no
measure_pkg w3m "w3m" no
measure_pkg falkon "falkon about:blank" yes
measure_pkg chromium "chromium --no-first-run --disable-gpu --ozone-platform=x11 about:blank" yes
measure_pkg neomutt "neomutt" no
measure_pkg mpv "mpv --force-window=yes --idle=yes --no-terminal" yes
measure_pkg mc "mc" no
measure_pkg vim "vim" no

log "removing measurement display"
apt_purge xserver-xorg-core xserver-xorg-video-dummy twm || true
log "catalogue measurement finished"
sync
