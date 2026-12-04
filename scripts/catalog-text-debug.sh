#!/bin/sh
# See why w3m, neomutt and mc exit, then record PSS if they stay up.
set -u
export DEBIAN_FRONTEND=noninteractive
OUT=/mnt/host/catalog-text.tsv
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

try_one() {
    pkg=$1
    bin=$2
    command=$3
    echo "TRY $command"
    expect -c "set timeout -1; log_file /tmp/app.log; spawn $command; expect eof" >/tmp/expect.out 2>&1 &
    pid=$!
    sleep 6
    echo "alive=$(kill -0 "$pid" 2>/dev/null && echo yes || echo no) pss=$(sum_pss "$bin")"
    echo '--- log ---'
    head -n 20 /tmp/app.log 2>/dev/null || true
    echo '--- comms ---'
    ps -eo comm= | sort | uniq -c | head -n 40
    if kill -0 "$pid" 2>/dev/null; then
        version=$(dpkg-query -W -f '${Version}' "$pkg")
        pss=$(sum_pss "$bin")
        printf '%s|%s|1|%s|%s|no|pss\n' "$pkg" "$version" "$pss" "$command" >> "$OUT"
        sleep 2
        pss=$(sum_pss "$bin")
        printf '%s|%s|2|%s|%s|no|pss\n' "$pkg" "$version" "$pss" "$command" >> "$OUT"
    fi
    kill "$pid" 2>/dev/null || true
    pkill -x "$bin" 2>/dev/null || true
    pkill -x expect 2>/dev/null || true
    sleep 1
}

try_one w3m w3m "w3m -v"
try_one w3m w3m "w3m"
try_one neomutt neomutt "neomutt -n"
try_one mc mc "mc -a"
echo done
sync
