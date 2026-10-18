#!/bin/sh
# Read the official idle RAM figure first, then the process table.
# systemd powers the machine off after this script exits.
set -u

mkdir -p /run /var/lib/flavour

mem=$(awk '
    /^MemTotal:/ { t = $2 }
    /^MemFree:/ { f = $2 }
    /^MemAvailable:/ { a = $2 }
    /^Buffers:/ { b = $2 }
    /^Cached:/ { c = $2 }
    /^SwapTotal:/ { s = $2 }
    /^SReclaimable:/ { r = $2 }
    /^SUnreclaim:/ { u = $2 }
    /^KernelStack:/ { k = $2 }
    /^PageTables:/ { p = $2 }
    /^AnonPages:/ { anon = $2 }
    /^VmallocUsed:/ { vmalloc = $2 }
    /^Percpu:/ { percpu = $2 }
    END {
        printf "mem_total_kb=%d\n", t + 0
        printf "mem_free_kb=%d\n", f + 0
        printf "mem_available_kb=%d\n", a + 0
        printf "mem_used_kb=%d\n", (t + 0) - (a + 0)
        printf "buffers_kb=%d\n", b + 0
        printf "cached_kb=%d\n", c + 0
        printf "swap_total_kb=%d\n", s + 0
        printf "sreclaimable_kb=%d\n", r + 0
        printf "sunreclaim_kb=%d\n", u + 0
        printf "kernel_stack_kb=%d\n", k + 0
        printf "page_tables_kb=%d\n", p + 0
        printf "anon_pages_kb=%d\n", anon + 0
        printf "vmalloc_used_kb=%d\n", vmalloc + 0
        printf "percpu_kb=%d\n", percpu + 0
    }
' /proc/meminfo)

uptime=$(awk '{print $1}' /proc/uptime)
debian_version=$(cat /etc/debian_version 2>/dev/null || echo unknown)
kernel=$(uname -r)
cmdline=$(cat /proc/cmdline)

{
    printf 'debian_version=%s\n' "$debian_version"
    printf 'kernel=%s\n' "$kernel"
    printf 'uptime_s=%s\n' "$uptime"
    printf 'sampler_pid=%s\n' "$$"
    printf 'cmdline=%s\n' "$cmdline"
    printf 'min_free_kbytes=%s\n' "$(cat /proc/sys/vm/min_free_kbytes 2>/dev/null || echo unknown)"
    printf 'modules_loaded=%s\n' "$(lsmod | awk 'END { print NR - 1 }')"
    printf '%s\n' "$mem"
    printf '---processes---\n'
    for status in /proc/[0-9]*/status; do
        dir=${status%/status}
        pid=${dir#/proc/}
        rollup=$dir/smaps_rollup
        if [ ! -r "$rollup" ]; then
            continue
        fi
        name=$(awk '/^Name:/ { print $2; exit }' "$status")
        rss=$(awk '/^VmRSS:/ { print $2; exit }' "$status")
        pss=$(awk '/^Pss:/ { print $2; exit }' "$rollup")
        if [ -z "${rss}" ]; then
            rss=0
        fi
        if [ -z "${pss}" ]; then
            pss=0
        fi
        printf '%s %s %s %s\n' "$pid" "$pss" "$rss" "$name"
    done | sort -k2,2nr
    printf '---services---\n'
    systemctl list-units --type=service --state=running --no-pager --no-legend --plain 2>/dev/null || true
    printf '---end---\n'
} > /run/flavour-sample.txt

cp /run/flavour-sample.txt /var/lib/flavour/last-sample.txt
sync

if [ -e /dev/virtio-ports/flavour.measure ]; then
    cat /run/flavour-sample.txt > /dev/virtio-ports/flavour.measure
elif [ -e /dev/vport0p1 ]; then
    cat /run/flavour-sample.txt > /dev/vport0p1
fi
sleep 1
# logind is masked, so a normal shutdown request never finishes.
/sbin/poweroff --force
