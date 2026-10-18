#!/bin/bash
# Install Debian into the reference VM from the preseeded netinst initrd.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

if [ -f "$BUILD/install.ok" ] && [ "${FORCE:-0}" != "1" ]; then
    echo "reference VM already installed ($BUILD/install.ok)"
    exit 0
fi

if [ ! -f "$BUILD/vmlinuz" ] || [ ! -f "$BUILD/initrd-preseed.gz" ]; then
    echo "installer image is missing. Run scripts/prepare-installer.sh" >&2
    exit 1
fi

img=$(qemu_img)
"$img" create -f qcow2 "$DISK" "${VM_DISK_GB}G"
cp "$(ovmf_vars_template)" "$VARS"

serial="$BUILD/install-serial.log"
rm -f "$serial"
qemu_common_args "$VARS" "$serial" install
qemu=$(qemu_system)

echo "installing reference VM (serial log: $serial)"
set +e
"$qemu" \
    "${QEMU_ARGS[@]}" \
    -cdrom "$ISO" \
    -kernel "$BUILD/vmlinuz" \
    -initrd "$BUILD/initrd-preseed.gz" \
    -append "auto=true priority=critical preseed/file=/preseed.cfg debian-installer/locale=en_US.UTF-8 keymap=us console=ttyS0,115200n8"
status=$?
set -e

if grep -E -q 'Installation (is )?complete|Installation finished|will now (reboot|power off)|[Pp]ower(ing)? off|Power down|new system' "$serial"; then
    date -u +%Y-%m-%dT%H:%M:%SZ > "$BUILD/install.ok"
    echo "install finished"
    exit 0
fi

echo "install did not report completion (qemu exit $status). Last serial lines:" >&2
tail -n 80 "$serial" >&2 || true
exit 1
