#!/bin/sh
# Exercise the TUI inside the reference VM: a service module, an app, and an
# apt install made outside the TUI.
set -eu

export DEBIAN_FRONTEND=noninteractive
export FLAVOUR_MODULES=/mnt/host/modules
export FLAVOUR_STATE=/var/lib/flavour/state.toml
flavour=/mnt/host/flavour

rm -f "$FLAVOUR_STATE"

"$flavour" tui --keys 'open audio,install'
status=$(dpkg-query -W -f '${Status}' alsa-utils 2>/dev/null || true)
if [ "$status" != "install ok installed" ]; then
    echo "alsa-utils was not installed from the TUI" >&2
    exit 1
fi
"$flavour" tui --keys 'open audio,uninstall'
status=$(dpkg-query -W -f '${Status}' alsa-utils 2>/dev/null || true)
if [ "$status" = "install ok installed" ]; then
    echo "alsa-utils is still installed" >&2
    exit 1
fi

"$flavour" tui --keys 'open links,install'
status=$(dpkg-query -W -f '${Status}' links 2>/dev/null || true)
if [ "$status" != "install ok installed" ]; then
    echo "links was not installed from the TUI" >&2
    exit 1
fi
"$flavour" tui --keys 'open links,uninstall'
status=$(dpkg-query -W -f '${Status}' links 2>/dev/null || true)
if [ "$status" = "install ok installed" ]; then
    echo "links is still installed" >&2
    exit 1
fi

apt-get update
apt-get install -y -o APT::Install-Recommends=false links
view=$("$flavour" tui --keys 'open links')
printf '%s\n' "$view"
printf '%s\n' "$view" | grep -q 'Origin: external'
"$flavour" tui --keys 'open links,uninstall'
status=$(dpkg-query -W -f '${Status}' links 2>/dev/null || true)
if [ "$status" = "install ok installed" ]; then
    echo "external links is still installed" >&2
    exit 1
fi
echo "tui ok"
