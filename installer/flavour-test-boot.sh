#!/bin/sh
# Boot hook for flavour.test. Mounts the host share, runs its script, powers off.
set -u

modprobe 9pnet_virtio 2>/dev/null || true
modprobe 9p 2>/dev/null || true
mkdir -p /mnt/host
if ! mount -t 9p -o trans=virtio,version=9p2000.L host /mnt/host; then
    echo "flavour-test: host share did not mount" >&2
    /sbin/poweroff --force
    exit 1
fi

status=1
if [ -x /mnt/host/run-test.sh ]; then
    /mnt/host/run-test.sh > /mnt/host/test-output.txt 2>&1
    status=$?
else
    echo "flavour-test: /mnt/host/run-test.sh is missing" > /mnt/host/test-output.txt
fi
printf '%s\n' "$status" > /mnt/host/test-status.txt
sync
/sbin/poweroff --force
