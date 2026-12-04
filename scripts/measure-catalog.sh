#!/bin/bash
# Boot the reference VM and measure the v1 application catalogue.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

cp "$ROOT/scripts/catalog-guest.sh" "$BUILD/share/run-test.sh"
chmod 755 "$BUILD/share/run-test.sh"
rm -f "$BUILD/share/test-status.txt" "$BUILD/share/test-output.txt" "$BUILD/share/catalog-runs.tsv"

serial="$BUILD/catalog-serial.log"
qemu_common_args "$VARS" "$serial" measure
echo "measuring catalogue (log: $BUILD/share/test-output.txt)"
set +e
timeout 5400 "$(qemu_system)" \
    "${QEMU_ARGS[@]}" \
    -kernel "$BUILD/boot/vmlinuz-6.12.107+deb13-amd64" \
    -initrd "$BUILD/boot/initrd.img-6.12.107+deb13-amd64" \
    -append "root=UUID=df71a2fd-dd17-49ab-8e2a-67e1c1cd1f4d ro console=ttyS0,115200 ${IDLE_KERNEL_ARGS} flavour.test" \
    -fsdev "local,security_model=none,id=host,path=$BUILD/share" \
    -device virtio-9p-pci,fsdev=host,mount_tag=host
status=$?
set -e
echo "guest exit $status"
if [ ! -s "$BUILD/share/catalog-runs.tsv" ]; then
    echo "no catalogue measurements were written" >&2
    tail -n 40 "$BUILD/share/test-output.txt" >&2 || true
    exit 1
fi
mkdir -p "$ROOT/catalog"
python3 "$ROOT/scripts/build-catalog.py" \
    "$BUILD/share/catalog-runs.tsv" \
    "$ROOT/catalog/catalog.json" \
    "$BUILD/share/catalog-date.txt" \
    "$BUILD/share/catalog-debian.txt"
echo "wrote $ROOT/catalog/catalog.json"
