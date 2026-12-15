#!/usr/bin/env python3
"""Median of MemTotal - MemAvailable across phase 1 sample files."""

from __future__ import annotations

import json
import statistics
import sys
from pathlib import Path

TABLES = (
    ("slab", "Largest slab caches", 15),
    ("vmalloc", "Largest vmalloc users", 15),
    ("modules", "Loaded modules", None),
)


def parse_sample(path: Path) -> dict:
    fields: dict[str, str] = {}
    processes: list[tuple[int, int, int, str]] = []
    services: list[str] = []
    tables: dict[str, list[tuple[str, int]]] = {}
    section = ""
    for line in path.read_text().splitlines():
        if line.startswith("---"):
            section = line.strip("-")
            continue
        if not line.strip():
            continue
        if section in {key for key, _title, _limit in TABLES}:
            name, _sep, kib = line.rpartition(" ")
            if name and kib.isdigit():
                tables.setdefault(section, []).append((name, int(kib)))
            continue
        if "=" in line and not line[0].isdigit():
            key, value = line.split("=", 1)
            fields[key] = value
            continue
        if ".service" in line:
            services.append(line)
            continue
        parts = line.split(maxsplit=3)
        if len(parts) == 4 and parts[0].isdigit() and parts[1].isdigit():
            processes.append((int(parts[0]), int(parts[1]), int(parts[2]), parts[3]))
    used = int(fields["mem_used_kb"])
    return {
        "path": str(path),
        "used_kb": used,
        "fields": fields,
        "processes": processes,
        "services": services,
        "tables": tables,
    }


def kib_to_mib(value: int) -> str:
    return f"{value / 1024:.1f} MiB"


def main() -> None:
    rundir = Path(sys.argv[1])
    output = Path(sys.argv[2])
    samples = [parse_sample(path) for path in sorted(rundir.glob("sample-*.txt"))]
    if not samples:
        raise SystemExit(f"no samples in {rundir}")
    used = [sample["used_kb"] for sample in samples]
    median = int(statistics.median(used))
    closest = min(samples, key=lambda sample: abs(sample["used_kb"] - median))
    target = 30720
    env_path = Path(__file__).resolve().parents[1] / "vm" / "reference.env"
    for line in env_path.read_text().splitlines():
        if line.startswith("HEADLESS_TARGET_KIB="):
            target = int(line.split("=", 1)[1])
    userspace = [item for item in closest["processes"] if item[1] > 0]
    harness = {"flavour-sample", "sort"}
    product = [item for item in userspace if item[3] not in harness]
    product_pss = sum(item[1] for item in product)
    iwd_running = any(item[3] == "iwd" for item in closest["processes"])
    top = userspace[:12]
    lines = [
        "Phase 1 headless idle RAM",
        "Metric: MemTotal - MemAvailable, 60s after the sample service starts, median of boots.",
        f"Boots: {len(samples)}",
        f"Samples KiB: {', '.join(str(value) for value in used)}",
        f"Median: {median} KiB ({kib_to_mib(median)})",
        f"Min: {min(used)} KiB ({kib_to_mib(min(used))})",
        f"Max: {max(used)} KiB ({kib_to_mib(max(used))})",
        f"Headless target: {target} KiB ({kib_to_mib(target)})",
        f"Target met: {'yes' if median <= target else 'no'}",
        f"Debian: {closest['fields'].get('debian_version', 'unknown')}",
        f"Kernel: {closest['fields'].get('kernel', 'unknown')}",
        f"SwapTotal on median boot: {closest['fields'].get('swap_total_kb', 'unknown')} KiB",
        f"Userspace PSS excluding the sampler: {product_pss} KiB ({kib_to_mib(product_pss)})",
        f"iwd running: {'yes' if iwd_running else 'no (reference VM has no wifi device)'}",
        "The official figure includes kernel memory. Userspace PSS is much smaller.",
        "The headless target is met." if median <= target else "The headless target is not met.",
        "",
        "Largest userspace processes on the boot closest to the median (PSS KiB, RSS KiB, name):",
    ]
    for pid, pss, rss, name in top:
        lines.append(f"  {pss:8d}  {rss:8d}  {name}  pid={pid}")
    fields = closest["fields"]
    breakdown = (
        ("sunreclaim_kb", "SUnreclaim"),
        ("sreclaimable_kb", "SReclaimable"),
        ("kernel_stack_kb", "KernelStack"),
        ("page_tables_kb", "PageTables"),
        ("percpu_kb", "Percpu"),
        ("vmalloc_used_kb", "VmallocUsed"),
        ("anon_pages_kb", "AnonPages"),
        ("pcp_free_kb", "Per-CPU free lists"),
    )
    if any(key in fields for key, _label in breakdown):
        lines.append("")
        lines.append("Kernel counters on that boot:")
        for key, label in breakdown:
            if key not in fields:
                continue
            value = int(fields[key])
            lines.append(f"  {label}: {value} KiB ({kib_to_mib(value)})")
        if "min_free_kbytes" in fields:
            lines.append(f"  min_free_kbytes: {fields['min_free_kbytes']}")
        if "modules_loaded" in fields:
            lines.append(f"  modules loaded: {fields['modules_loaded']}")
        if "kthreads" in fields:
            lines.append(f"  kernel threads: {fields['kthreads']}")
    for key, title, limit in TABLES:
        rows = closest["tables"].get(key)
        if not rows:
            continue
        lines.append("")
        lines.append(f"{title} on that boot (KiB):")
        for name, kib in rows[:limit]:
            lines.append(f"  {kib:8d}  {name}")
    lines.append("")
    lines.append("Running services on that boot:")
    for service in closest["services"]:
        lines.append(f"  {service}")
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text("\n".join(lines) + "\n")
    payload = {
        "metric": "MemTotal-MemAvailable",
        "unit": "KiB",
        "samples": used,
        "median_kib": median,
        "target_kib": target,
        "target_met": median <= target,
        "debian_version": closest["fields"].get("debian_version"),
        "kernel": closest["fields"].get("kernel"),
        "swap_total_kb": int(closest["fields"].get("swap_total_kb", "0")),
        "top_processes": [
            {"pid": pid, "pss_kb": pss, "rss_kb": rss, "name": name}
            for pid, pss, rss, name in top
        ],
        "services": closest["services"],
        "tables": closest["tables"],
    }
    output.with_suffix(".json").write_text(json.dumps(payload, indent=2) + "\n")
    print("\n".join(lines))


if __name__ == "__main__":
    main()
