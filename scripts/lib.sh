#!/bin/bash
# Shared paths and QEMU helpers for the phase 1 harness.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
# shellcheck disable=SC1091
source "$ROOT/vm/reference.env"

BUILD="$ROOT/build"
HOST="$BUILD/host"
DISK="$BUILD/reference.qcow2"
ISO="$BUILD/$ISO_NAME"
VARS="$BUILD/OVMF_VARS.fd"

mkdir -p "$BUILD"

qemu_system() {
    if [ -x "$HOST/bin/qemu-system-x86_64" ]; then
        echo "$HOST/bin/qemu-system-x86_64"
    elif command -v qemu-system-x86_64 >/dev/null 2>&1; then
        command -v qemu-system-x86_64
    else
        echo "qemu-system-x86_64 is missing. Run: python3 scripts/bootstrap-host-tools.py" >&2
        exit 1
    fi
}

qemu_img() {
    if [ -x "$HOST/bin/qemu-img" ]; then
        echo "$HOST/bin/qemu-img"
    elif command -v qemu-img >/dev/null 2>&1; then
        command -v qemu-img
    else
        echo "qemu-img is missing. Run: python3 scripts/bootstrap-host-tools.py" >&2
        exit 1
    fi
}

ovmf_code() {
    local candidate
    for candidate in \
        "$HOST/usr/share/edk2/x64/OVMF_CODE.4m.fd" \
        "$HOST/usr/share/edk2/x64/OVMF_CODE.fd" \
        /usr/share/edk2/x64/OVMF_CODE.4m.fd \
        /usr/share/edk2/x64/OVMF_CODE.fd
    do
        if [ -f "$candidate" ]; then
            echo "$candidate"
            return 0
        fi
    done
    echo "OVMF code firmware not found." >&2
    exit 1
}

ovmf_vars_template() {
    local candidate
    for candidate in \
        "$HOST/usr/share/edk2/x64/OVMF_VARS.4m.fd" \
        "$HOST/usr/share/edk2/x64/OVMF_VARS.fd" \
        /usr/share/edk2/x64/OVMF_VARS.4m.fd \
        /usr/share/edk2/x64/OVMF_VARS.fd
    do
        if [ -f "$candidate" ]; then
            echo "$candidate"
            return 0
        fi
    done
    echo "OVMF vars template not found." >&2
    exit 1
}

# Devices shared by the install boot and the measurement boots.
# Headless: no VGA, no balloon, virtio disk and NIC, 2 vCPU, 2048 MiB.
# Measurement turns off empty chipset devices (SATA, USB, HPET) so their
# drivers are not part of the idle figure. The installer keeps SATA for the CD.
qemu_common_args() {
    local code vars serial_log profile machine
    code=$(ovmf_code)
    vars=$1
    serial_log=$2
    profile=$3
    machine="q35,accel=kvm"
    local -a display_args=(-display none -vga none)
    if [ "$profile" = "measure" ]; then
        machine="q35,accel=kvm,sata=off,usb=off,hpet=off,i8042=off,smbus=off,graphics=off"
        display_args=(-display none)
    fi
    QEMU_ARGS=(
        -name flavour-reference
        -machine "$machine"
        -cpu host
        -smp "$VM_CPUS"
        -m "$VM_RAM_MB"
        -no-reboot
        "${display_args[@]}"
        -serial "file:${serial_log}"
        -object rng-random,filename=/dev/urandom,id=rng0
        -device virtio-rng-pci,rng=rng0
        -netdev user,id=net0
        -device virtio-net-pci,netdev=net0
        -drive "if=pflash,format=raw,unit=0,readonly=on,file=${code}"
        -drive "if=pflash,format=raw,unit=1,file=${vars}"
        -drive "if=none,id=hd,format=qcow2,file=${DISK},discard=unmap"
        -device virtio-blk-pci,drive=hd,bootindex=1
    )
}
