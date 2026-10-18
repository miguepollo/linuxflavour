#!/bin/bash
# Boot the installed reference VM five times and collect idle RAM samples.
set -euo pipefail

# shellcheck disable=SC1091
source "$(dirname "$0")/lib.sh"

if [ ! -f "$BUILD/install.ok" ]; then
    echo "reference VM is not installed. Run scripts/install-reference-vm.sh" >&2
    exit 1
fi

rundir="$BUILD/samples"
rm -rf "$rundir"
mkdir -p "$rundir"
qemu=$(qemu_system)

for index in $(seq 1 "$SAMPLE_RUNS"); do
    sample="$rundir/sample-${index}.txt"
    serial="$rundir/serial-${index}.log"
    rm -f "$sample"
    qemu_common_args "$VARS" "$serial" measure
    echo "measurement boot $index/$SAMPLE_RUNS"
    set +e
    timeout 300 "$qemu" \
        "${QEMU_ARGS[@]}" \
        -chardev "file,id=meas,path=${sample}" \
        -device virtio-serial-pci \
        -device "virtserialport,chardev=meas,name=flavour.measure"
    status=$?
    set -e
    if [ ! -s "$sample" ]; then
        echo "boot $index produced no sample (qemu exit $status). Serial:" >&2
        tail -n 60 "$serial" >&2 || true
        exit 1
    fi
done

result="${RESULT_PATH:-$ROOT/results/phase1-headless.txt}"
python3 "$ROOT/scripts/summarize-samples.py" "$rundir" "$result"
echo "wrote $result"
