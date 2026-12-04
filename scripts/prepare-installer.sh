#!/bin/bash
# Download the Debian 13 netinst ISO and append the preseed to its initrd.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

WORKDIR="$BUILD/installer-work"
mkdir -p "$WORKDIR"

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

bash "$ROOT/scripts/make-initrd.sh" measurement
echo "installer ready"
