#!/bin/bash
# Build the trimmed flavour kernel and stage it for the guest installer.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

src="$BUILD/src/linux-6.12.107"
cloud="$BUILD/boot/config-6.12.113+deb13-cloud-amd64"
generic="$BUILD/boot/config-6.12.107+deb13-amd64"
export PATH="$BUILD/tools/usr/bin:$PATH"

for need in "$src/Makefile" "$cloud" "$generic"; do
    if [ ! -f "$need" ]; then
        echo "missing $need" >&2
        exit 1
    fi
done

python3 "$ROOT/scripts/trim-kernel-config.py" "$cloud" "$generic" "$src/.config"
make -C "$src" olddefconfig
python3 "$ROOT/scripts/trim-kernel-config.py" --lock "$src/.config"
make -C "$src" olddefconfig
python3 "$ROOT/scripts/trim-kernel-config.py" --check "$src/.config"

make -C "$src" -j"$(nproc)" bzImage modules
ver=$(make -C "$src" -s kernelrelease)
modpath="$BUILD/kernel-install"
rm -rf "$modpath"
make -C "$src" modules_install INSTALL_MOD_PATH="$modpath"

stage="$BUILD/share/kernel"
mkdir -p "$stage/boot" "$stage/lib/modules"
cp "$src/arch/x86/boot/bzImage" "$stage/boot/vmlinuz-$ver"
cp "$src/.config" "$stage/boot/config-$ver"
rm -rf "$stage/lib/modules/$ver"
cp -a "$modpath/lib/modules/$ver" "$stage/lib/modules/"
rm -f "$stage/lib/modules/$ver/build" "$stage/lib/modules/$ver/source"
printf '%s\n' "$ver" > "$stage/release"
echo "staged $ver"
