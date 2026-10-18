#!/bin/bash
# Copy kernels and initrds out of the installed disk without mounting it.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

img=$(qemu_img)
raw="$BUILD/extract.raw"
root="$BUILD/extract.ext4"
out="$BUILD/boot"
rm -rf "$out"
mkdir -p "$out"

"$img" convert -O raw "$DISK" "$raw"
start=$(fdisk -l "$raw" | awk '/Linux filesystem/ { print $2; exit }')
sectors=$(fdisk -l "$raw" | awk '/Linux filesystem/ { print $4; exit }')
if [ -z "$start" ] || [ -z "$sectors" ]; then
    echo "Linux filesystem partition not found" >&2
    exit 1
fi
dd if="$raw" of="$root" bs=512 iflag=skip_bytes,count_bytes skip=$((start * 512)) count=$((sectors * 512)) conv=sparse status=none

debugfs -R 'ls /boot' "$root" | awk '{ print $NF }' | while read -r name; do
    case "$name" in
        vmlinuz-*|initrd.img-*|config-*)
            debugfs -R "dump /boot/$name $out/$name" "$root"
            ;;
    esac
done
debugfs -R 'cat /etc/fstab' "$root" > "$out/fstab"
rm -f "$raw" "$root"
echo "boot files in $out"
ls -1 "$out"
