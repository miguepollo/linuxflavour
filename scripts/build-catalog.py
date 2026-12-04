#!/usr/bin/env python3
"""Turn catalog-runs.tsv into the JSON catalogue the TUI reads."""

from __future__ import annotations

import json
import statistics
import sys
from collections import defaultdict
from pathlib import Path


def read_text(path: str) -> str:
    file = Path(path)
    if not file.exists():
        return ""
    return file.read_text().strip()


def main() -> None:
    source = Path(sys.argv[1])
    output = Path(sys.argv[2])
    date = read_text(sys.argv[3]) if len(sys.argv) > 3 else ""
    debian = read_text(sys.argv[4]) if len(sys.argv) > 4 else ""
    grouped: dict[str, dict] = defaultdict(lambda: {"runs": [], "notes": []})
    for line in source.read_text().splitlines():
        if not line.strip():
            continue
        package, version, run, ram, command, graphical, note = line.split("|", 6)
        item = grouped[package]
        item["version"] = version
        item["command"] = command
        item["graphical"] = graphical == "yes"
        item["notes"].append(note)
        if note != "install-failed":
            try:
                value = int(ram)
            except ValueError:
                value = None
            if value is not None and value > 0:
                item["runs"].append(value)
            item["run_ids"] = item.get("run_ids", [])
            item["run_ids"].append(int(run))
    apps = []
    for package, item in grouped.items():
        runs = item["runs"]
        median = int(statistics.median(runs)) if runs else 0
        stable = True
        if len(runs) >= 2:
            gap = abs(runs[0] - runs[1])
            base = max(runs[0], runs[1], 1)
            stable = gap <= 8192 or gap / base <= 0.25
        method = "delta of MemTotal-MemAvailable, 12s after launch, versus the moment before launch"
        if "pss" in item["notes"]:
            method = "sum of the app process PSS at initial open"
        apps.append(
            {
                "package": package,
                "version": item.get("version", ""),
                "ram_kib": median,
                "runs_kib": runs,
                "command": item.get("command", ""),
                "graphical": item.get("graphical", False),
                "method": method,
                "date": date,
                "stable": stable,
                "notes": item["notes"],
            }
        )
    apps.sort(key=lambda app: (app["ram_kib"] == 0, app["ram_kib"], app["package"]))
    document = {
        "debian_version": debian,
        "date": date,
        "metric": "MemTotal-MemAvailable delta at initial open",
        "vm": {
            "arch": "x86_64",
            "cpus": 2,
            "ram_mib": 2048,
            "display": "Xorg dummy driver on :99 with twm",
        },
        "apps": apps,
    }
    output.parent.mkdir(parents=True, exist_ok=True)
    output.write_text(json.dumps(document, indent=2) + "\n")
    for app in apps:
        print(
            f"{app['package']}: {app['ram_kib']} KiB runs={app['runs_kib']} stable={app['stable']}"
        )


if __name__ == "__main__":
    main()
