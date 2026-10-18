#!/bin/bash
# Download the Debian 13 netinst ISO and append the preseed to its initrd.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

OVERLAY="$BUILD/overlay"
WORKDIR="$BUILD/installer-work"
mkdir -p "$OVERLAY/flavour" "$WORKDIR"

if [ ! -f "$ISO" ]; then
    echo "download $ISO_NAME"
    curl -fL --retry 3 -o "$ISO.partial" "$ISO_URL"
    mv "$ISO.partial" "$ISO"
fi

echo "verify $ISO_NAME"
curl -fsSL -o "$WORKDIR/SHA256SUMS" "$ISO_SUMS_URL"
(
    cd "$BUILD"
    grep " ${ISO_NAME}\$" "$WORKDIR/SHA256SUMS" | sha256sum -c -
)

echo "extract installer kernel"
rm -rf "$WORKDIR/iso"
mkdir -p "$WORKDIR/iso"
bsdtar -xf "$ISO" -C "$WORKDIR/iso" install.amd/vmlinuz install.amd/initrd.gz
rm -f "$BUILD/vmlinuz"
cp "$WORKDIR/iso/install.amd/vmlinuz" "$BUILD/vmlinuz"
chmod u+w "$BUILD/vmlinuz"

password=$(python3 -c 'import secrets, string; alphabet = string.ascii_letters + string.digits; print("".join(secrets.choice(alphabet) for _ in range(24)))')
umask 077
printf '%s\n' "$password" > "$BUILD/root.password"
umask 022
packages=$(awk 'NF && $1 !~ /^#/ { printf "%s ", $1 }' "$ROOT/installer/packages.list")
sed \
    -e "s|__ROOT_PASSWORD__|${password}|g" \
    -e "s|__PACKAGES__|${packages}|g" \
    -e "s|__KERNEL_PACKAGE__|${KERNEL_PACKAGE}|g" \
    "$ROOT/installer/preseed.cfg" > "$OVERLAY/preseed.cfg"
sed \
    -e "s|__SETTLE_SECONDS__|${SAMPLE_SETTLE_SECONDS}|g" \
    "$ROOT/installer/flavour-sample.service" > "$OVERLAY/flavour/flavour-sample.service"
cp "$ROOT/installer/setup-base.sh" "$OVERLAY/flavour/setup-base.sh"
cp "$ROOT/installer/flavour-sample.sh" "$OVERLAY/flavour/flavour-sample.sh"
cp "$ROOT/installer/flavour-test-boot.sh" "$OVERLAY/flavour/flavour-test-boot.sh"
cp "$ROOT/installer/flavour-test.service" "$OVERLAY/flavour/flavour-test.service"
chmod 755 "$OVERLAY/flavour/setup-base.sh" "$OVERLAY/flavour/flavour-sample.sh" "$OVERLAY/flavour/flavour-test-boot.sh"

echo "append preseed to initrd"
gunzip -c "$WORKDIR/iso/install.amd/initrd.gz" > "$WORKDIR/initrd.cpio"
(
    cd "$OVERLAY"
    find . -print | sed 's|^\./||;/^$/d' | cpio -o -H newc --quiet -A -F "$WORKDIR/initrd.cpio"
)
gzip -1 -c "$WORKDIR/initrd.cpio" > "$BUILD/initrd-preseed.gz"
rm -f "$WORKDIR/initrd.cpio"
echo "installer ready"
