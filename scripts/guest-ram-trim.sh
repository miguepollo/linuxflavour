#!/bin/sh
# Apply the idle RAM trim inside the reference VM and install the staged kernel.
# The host share is mounted at /mnt/host. Network is already up.
set -eu

export DEBIAN_FRONTEND=noninteractive

root=/mnt/host/ram-trim
if [ ! -d "$root" ]; then
    echo "ram-trim payload is missing" >&2
    exit 1
fi

i=0
while [ "$i" -lt 30 ]; do
    if getent hosts deb.debian.org >/dev/null 2>&1; then
        break
    fi
    i=$((i + 1))
    sleep 1
done
if ! getent hosts deb.debian.org >/dev/null 2>&1; then
    echo "deb.debian.org did not resolve" >&2
    exit 1
fi

apt-get update
apt-get install -y -o APT::Install-Recommends=false dhcpcd

install -m 755 "$root/flavour-udev-idle.sh" /usr/local/sbin/flavour-udev-idle
cp "$root/flavour-udev-idle.service" /etc/systemd/system/flavour-udev-idle.service
cp "$root/setup-base.sh" /tmp/setup-base.sh
chmod 755 /tmp/setup-base.sh
/tmp/setup-base.sh

if [ -f /mnt/host/kernel/release ]; then
    "$root/install-flavour-kernel.sh"
fi

echo "ram trim applied"
systemctl is-enabled dhcpcd.service
systemctl is-enabled flavour-udev-idle.service
if systemctl is-enabled systemd-networkd.service >/dev/null 2>&1; then
    echo "systemd-networkd is still enabled" >&2
    exit 1
fi
