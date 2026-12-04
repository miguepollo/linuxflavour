#!/bin/bash
# Build the preseeded installer initrd.
# measurement: QEMU reference image, powers off after the RAM sample.
# interactive: VirtualBox (and any other hypervisor), stays up, includes the TUI.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

mode=${1:-measurement}
if [ "$mode" != measurement ] && [ "$mode" != interactive ]; then
    echo "usage: make-initrd.sh measurement|interactive" >&2
    exit 2
fi

if [ ! -f "$ISO" ]; then
    echo "Debian ISO is missing. Run scripts/prepare-installer.sh" >&2
    exit 1
fi

overlay="$BUILD/installer-work/overlay-$mode"
initrd_cpio="$BUILD/installer-work/initrd-$mode.cpio"
stock_initrd="$BUILD/installer-work/iso/install.amd/initrd.gz"
rm -rf "$overlay"
mkdir -p "$overlay/flavour" "$BUILD/installer-work/iso"

if [ ! -f "$stock_initrd" ]; then
    bsdtar -xf "$ISO" -C "$BUILD/installer-work/iso" install.amd/initrd.gz
fi

if [ "$mode" = interactive ]; then
    password=flavour
else
    password=$(python3 -c 'import secrets, string; alphabet = string.ascii_letters + string.digits; print("".join(secrets.choice(alphabet) for _ in range(24)))')
    umask 077
    printf '%s\n' "$password" > "$BUILD/root.password"
    umask 022
fi

packages=$(awk 'NF && $1 !~ /^#/ { printf "%s ", $1 }' "$ROOT/installer/packages.list")
if [ "$mode" = interactive ]; then
    packages="$packages$(awk 'NF && $1 !~ /^#/ { printf "%s ", $1 }' \
        "$ROOT/installer/profiles/wm.list" \
        "$ROOT/installer/profiles/virtualbox.list")"
fi

sed \
    -e "s|__ROOT_PASSWORD__|${password}|g" \
    -e "s|__PACKAGES__|${packages}|g" \
    -e "s|__KERNEL_PACKAGE__|${KERNEL_PACKAGE}|g" \
    "$ROOT/installer/preseed.cfg" > "$overlay/preseed.cfg"
sed \
    -e "s|__SETTLE_SECONDS__|${SAMPLE_SETTLE_SECONDS}|g" \
    "$ROOT/installer/flavour-sample.service" > "$overlay/flavour/flavour-sample.service"
cp "$ROOT/installer/setup-base.sh" "$overlay/flavour/setup-base.sh"
cp "$ROOT/installer/finish-install.sh" "$overlay/flavour/finish-install.sh"
cp "$ROOT/installer/flavour-sample.sh" "$overlay/flavour/flavour-sample.sh"
cp "$ROOT/installer/flavour-test-boot.sh" "$overlay/flavour/flavour-test-boot.sh"
cp "$ROOT/installer/flavour-udev-idle.sh" "$overlay/flavour/flavour-udev-idle.sh"
cp "$ROOT/installer/flavour-test.service" "$overlay/flavour/flavour-test.service"
cp "$ROOT/installer/flavour-udev-idle.service" "$overlay/flavour/flavour-udev-idle.service"
chmod 755 \
    "$overlay/flavour/setup-base.sh" \
    "$overlay/flavour/finish-install.sh" \
    "$overlay/flavour/flavour-sample.sh" \
    "$overlay/flavour/flavour-test-boot.sh" \
    "$overlay/flavour/flavour-udev-idle.sh"

if [ "$mode" = interactive ]; then
    touch "$overlay/flavour/interactive"
    cp "$ROOT/installer/xinitrc" "$overlay/flavour/xinitrc"
    cp "$ROOT/installer/issue" "$overlay/flavour/issue"
    cp "$ROOT/installer/motd" "$overlay/flavour/motd"
    mkdir -p "$overlay/flavour/payload"
    cp -a "$ROOT/modules" "$overlay/flavour/payload/modules"
    if [ ! -f "$ROOT/catalog/catalog.json" ]; then
        echo "catalog/catalog.json is missing" >&2
        exit 1
    fi
    cp "$ROOT/catalog/catalog.json" "$overlay/flavour/payload/catalog.json"
    go_bin="$BUILD/_sdk/go/bin/go"
    if [ ! -x "$go_bin" ]; then
        go_bin=$(command -v go)
    fi
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
        "$go_bin" build -o "$overlay/flavour/payload/flavour" "$ROOT/cmd/flavour"
fi

echo "append preseed to initrd ($mode)"
gunzip -c "$stock_initrd" > "$initrd_cpio"
(
    cd "$overlay"
    find . -print | sed 's|^\./||;/^$/d' | cpio -o -H newc --quiet -A -F "$initrd_cpio"
)
if [ "$mode" = interactive ]; then
    gzip -1 -c "$initrd_cpio" > "$BUILD/initrd-interactive.gz"
else
    gzip -1 -c "$initrd_cpio" > "$BUILD/initrd-preseed.gz"
fi
rm -f "$initrd_cpio"
echo "initrd ready ($mode)"
