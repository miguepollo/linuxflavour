#!/bin/sh
# Runs inside the reference VM. Applies and purges the four system modules.
set -eu

fail() {
    echo "--- failure diagnostics ---"
    systemctl --no-pager --full status dbus.socket dbus.service || true
    ls -l /etc/systemd/system/dbus.service /etc/systemd/system/dbus.socket || true
    journalctl -u dbus.service -u dbus.socket --no-pager -n 40 || true
    exit 1
}

export DEBIAN_FRONTEND=noninteractive
export FLAVOUR_MODULES=/mnt/host/modules
export FLAVOUR_STATE=/var/lib/flavour/state.toml

i=0
while [ "$i" -lt 30 ]; do
    if getent hosts deb.debian.org >/dev/null 2>&1; then
        break
    fi
    i=$((i + 1))
    sleep 1
done

flavour=/mnt/host/flavour
for id in audio ssh timesync dbus; do
    "$flavour" apply "$id" || fail
done
"$flavour" status
for id in dbus timesync ssh audio; do
    "$flavour" purge "$id" || fail
done

for pkg in alsa-utils openssh-server systemd-timesyncd dbus; do
    status=$(dpkg-query -W -f '${Status}' "$pkg" 2>/dev/null || true)
    if [ "$status" = "install ok installed" ]; then
        echo "leftover package $pkg" >&2
        exit 1
    fi
done

echo "module purge left no packages"
