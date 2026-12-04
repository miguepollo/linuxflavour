#!/bin/sh
# Remeasure apps whose first catalogue pass was unstable or exited early.
set -u

export DEBIAN_FRONTEND=noninteractive
rm -f /etc/resolv.conf
printf 'nameserver 1.1.1.1\nnameserver 8.8.8.8\n' > /etc/resolv.conf
OUT=/mnt/host/catalog-reruns.tsv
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

setup_display() {
    log "installing minimal display"
    apt_install xserver-xorg-core xserver-xorg-video-dummy x11-xserver-utils twm fonts-dejavu-core expect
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

id flavour >/dev/null 2>&1 || useradd -m -s /bin/sh flavour

stable_baseline() {
    sync
    echo 3 > /proc/sys/vm/drop_caches 2>/dev/null || true
    sleep 5
    mem_used
}

launch_app() {
    command=$1
    graphical=$2
    if [ "$graphical" = "yes" ]; then
        su -s /bin/sh flavour -c "DISPLAY=:99 $command" >/tmp/app.log 2>&1 &
    else
        expect -c "set timeout -1; spawn $command; expect eof" >/tmp/app.log 2>&1 &
    fi
    echo $!
}

stop_app() {
    pid=$1
    kill "$pid" 2>/dev/null || true
    pkill -u flavour 2>/dev/null || true
    for name in chromium chrome falkon mpv links w3m neomutt mc vim expect; do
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
    wait_s=$5
    log "rerun $run install $pkg"
    if ! apt_install "$pkg"; then
        printf '%s|%s|%s|%s|%s|%s|install-failed\n' "$pkg" "-" "$run" "0" "$command" "$graphical" >> "$OUT"
        return 1
    fi
    version=$(dpkg-query -W -f '${Version}' "$pkg" 2>/dev/null || echo unknown)
    before=$(stable_baseline)
    pid=$(launch_app "$command" "$graphical")
    sleep "$wait_s"
    after=$(mem_used)
    delta=$((after - before))
    alive=no
    if kill -0 "$pid" 2>/dev/null; then
        alive=yes
    fi
    stop_app "$pid"
    printf '%s|%s|%s|%s|%s|%s|%s\n' "$pkg" "$version" "$run" "$delta" "$command" "$graphical" "$alive" >> "$OUT"
    log "rerun $run $pkg delta_kib=$delta alive=$alive"
    apt_purge "$pkg"
    sleep 2
}

i=0
while [ "$i" -lt 30 ]; do
    if getent hosts deb.debian.org >/dev/null 2>&1; then
        break
    fi
    i=$((i + 1))
    sleep 1
done
apt-get update
setup_display

one_run links "links" no 1 15 || true
one_run links "links" no 2 15 || true
one_run w3m "w3m https://example.com" no 1 15 || true
one_run w3m "w3m https://example.com" no 2 15 || true
one_run neomutt "neomutt" no 1 15 || true
one_run neomutt "neomutt" no 2 15 || true
one_run mc "mc" no 1 15 || true
one_run mc "mc" no 2 15 || true
one_run vim "vim" no 1 15 || true
one_run vim "vim" no 2 15 || true
one_run mpv "mpv --force-window=yes --idle=yes --no-terminal" yes 1 20 || true
one_run mpv "mpv --force-window=yes --idle=yes --no-terminal" yes 2 20 || true
one_run falkon "falkon about:blank" yes 1 20 || true
one_run falkon "falkon about:blank" yes 2 20 || true

apt_purge xserver-xorg-core xserver-xorg-video-dummy twm || true
log "remeasure finished"
sync
