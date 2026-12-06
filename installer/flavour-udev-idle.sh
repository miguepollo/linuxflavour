#!/bin/sh
# Coldplug has already run. Stop udev so it does not stay resident.
# A device attached later is not handled until udev is started again.
set -u

udevadm settle --timeout=30 || true

stop_unit() {
    unit=$1
    if [ ! -e "/usr/lib/systemd/system/$unit" ] && [ ! -e "/lib/systemd/system/$unit" ]; then
        return 0
    fi
    if ! timeout 20 systemctl stop "$unit"; then
        echo "flavour-udev-idle: stop $unit failed" >&2
    fi
}

# Sockets first, so a uevent cannot start the daemon again.
stop_unit systemd-udevd-kernel.socket
stop_unit systemd-udevd-control.socket
stop_unit systemd-udevd.service

# Hugepages stay off even if the kernel command line did not say so.
if [ -w /sys/kernel/mm/transparent_hugepage/enabled ]; then
    printf 'never\n' > /sys/kernel/mm/transparent_hugepage/enabled || true
fi
if [ -w /sys/kernel/mm/transparent_hugepage/defrag ]; then
    printf 'never\n' > /sys/kernel/mm/transparent_hugepage/defrag || true
fi
exit 0
