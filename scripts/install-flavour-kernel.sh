#!/bin/sh
# Copy the trimmed kernel from the host share and build its initramfs.
set -eu

ver=$(cat /mnt/host/kernel/release)
echo "installing $ver"

cp "/mnt/host/kernel/boot/vmlinuz-$ver" "/boot/vmlinuz-$ver"
if [ -f "/mnt/host/kernel/boot/config-$ver" ]; then
    cp "/mnt/host/kernel/boot/config-$ver" "/boot/config-$ver"
fi
rm -rf "/lib/modules/$ver"
mkdir -p /lib/modules
cp -a "/mnt/host/kernel/lib/modules/$ver" /lib/modules/
rm -f "/lib/modules/$ver/build" "/lib/modules/$ver/source"
depmod -a "$ver"
update-initramfs -c -k "$ver"

if [ -f /etc/default/grub ]; then
    sed -i "s|^GRUB_DEFAULT=.*|GRUB_DEFAULT=\"Advanced options for Debian GNU/Linux>Debian GNU/Linux, with Linux ${ver}\"|" /etc/default/grub
    update-grub || true
fi

cp "/boot/initrd.img-$ver" /mnt/host/kernel/boot/ || true
echo "kernel $ver installed"
ls -lh "/boot/vmlinuz-$ver" "/boot/initrd.img-$ver"
