#!/bin/sh
# Measure small apps by the sum of their PSS. The system-wide delta is
# dominated by other memory moving around, so it reads as zero or negative.
set -u

export DEBIAN_FRONTEND=noninteractive
rm -f /etc/resolv.conf
printf 'nameserver 1.1.1.1\nnameserver 8.8.8.8\n' > /etc/resolv.conf
OUT=/mnt/host/catalog-pss.tsv
: > "$OUT"

log() { printf '%s\n' "$*"; }

sum_pss() {
    name=$1
    total=0
    for comm in /proc/[0-9]*/comm; do
        if [ "$(cat "$comm" 2>/dev/null || true)" = "$name" ]; then
            pid=${comm%/comm}
            pid=${pid#/proc/}
            pss=$(awk '/^Pss:/ { print $2; exit }' "/proc/$pid/smaps_rollup" 2>/dev/null || echo 0)
            total=$((total + pss))
        fi
    done
    echo "$total"
}

launch_text() {
    expect -c "set timeout -1; spawn $1; expect eof" >/tmp/app.log 2>&1 &
    echo $!
}

i=0
while [ "$i" -lt 30 ]; do
    getent hosts deb.debian.org >/dev/null 2>&1 && break
    i=$((i + 1))
    sleep 1
done
apt-get update
apt-get install -y -o APT::Install-Recommends=false expect links w3m neomutt mc vim mpv \
    xserver-xorg-core xserver-xorg-video-dummy x11-xserver-utils twm fonts-dejavu-core || {
    log "install failed"
    exit 1
}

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
DISPLAY=:99 twm >/tmp/twm.log 2>&1 &
sleep 1

measure_text() {
    pkg=$1
    bin=$2
    command=$3
    version=$(dpkg-query -W -f '${Version}' "$pkg")
    run=1
    while [ "$run" -le 2 ]; do
        pid=$(launch_text "$command")
        sleep 8
        pss=$(sum_pss "$bin")
        kill "$pid" 2>/dev/null || true
        pkill -x "$bin" 2>/dev/null || true
        pkill -x expect 2>/dev/null || true
        sleep 1
        printf '%s|%s|%s|%s|%s|no|pss\n' "$pkg" "$version" "$run" "$pss" "$command" >> "$OUT"
        log "pss $pkg run $run $pss"
        run=$((run + 1))
    done
}

measure_text links links "links"
measure_text w3m w3m "w3m https://example.com"
measure_text neomutt neomutt "neomutt"
measure_text mc mc "mc"
measure_text vim vim "vim"

version=$(dpkg-query -W -f '${Version}' mpv)
run=1
while [ "$run" -le 2 ]; do
    su -s /bin/sh flavour -c "DISPLAY=:99 mpv --force-window=yes --idle=yes --no-terminal" >/tmp/app.log 2>&1 &
    pid=$!
    sleep 12
    pss=$(sum_pss mpv)
    kill "$pid" 2>/dev/null || true
    pkill -u flavour 2>/dev/null || true
    pkill -x mpv 2>/dev/null || true
    sleep 1
    printf '%s|%s|%s|%s|%s|yes|pss\n' mpv "$version" "$run" "$pss" "DISPLAY=:99 mpv --force-window=yes --idle=yes --no-terminal" >> "$OUT"
    log "pss mpv run $run $pss"
    run=$((run + 1))
done

log "pss measurement finished"
sync
