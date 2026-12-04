#!/bin/sh
# Text apps need TERM. Record two PSS samples once they stay open.
set -u
export DEBIAN_FRONTEND=noninteractive
export TERM=xterm
OUT=/mnt/host/catalog-term.tsv
: > "$OUT"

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

measure() {
    pkg=$1
    bin=$2
    command=$3
    version=$(dpkg-query -W -f '${Version}' "$pkg")
    run=1
    while [ "$run" -le 2 ]; do
        expect -c "set env(TERM) xterm; set timeout -1; spawn $command; expect eof" >/tmp/app.log 2>&1 &
        pid=$!
        sleep 6
        pss=$(sum_pss "$bin")
        echo "$pkg run $run pss=$pss alive=$(kill -0 "$pid" 2>/dev/null && echo yes || echo no)"
        if [ "$pss" -gt 0 ]; then
            printf '%s|%s|%s|%s|%s|no|pss\n' "$pkg" "$version" "$run" "$pss" "$command" >> "$OUT"
        fi
        kill "$pid" 2>/dev/null || true
        pkill -x "$bin" 2>/dev/null || true
        pkill -x expect 2>/dev/null || true
        sleep 1
        run=$((run + 1))
    done
}

measure w3m w3m "w3m https://example.com"
measure neomutt neomutt "neomutt -n"
measure mc mc "mc -a"
echo done
sync
