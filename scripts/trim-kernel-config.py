#!/usr/bin/env python3
"""Build a .config from Debian's cloud kernel plus laptop drivers as modules.

Idle RAM stays close to the cloud kernel. Wifi, USB and graphics are modules,
so they do not sit in RAM until the hardware is present.

The locked symbols drop idle allocations that the cloud config keeps for
servers: a 32-CPU cap, no NUMA, no memory hotplug, and no BPF syscall.
CONFIG_BPF itself stays, because CONFIG_NET selects the classic interpreter.
Machines with more than 32 hardware threads boot with 32 CPUs.
"""

from __future__ import annotations

import sys
from pathlib import Path

KEEP_PREFIXES = (
    "CONFIG_USB",
    "CONFIG_HID",
    "CONFIG_WLAN",
    "CONFIG_CFG80211",
    "CONFIG_MAC80211",
    "CONFIG_RFKILL",
    "CONFIG_IWL",
    "CONFIG_ATH",
    "CONFIG_BRCM",
    "CONFIG_RTW",
    "CONFIG_MT76",
    "CONFIG_DRM",
    "CONFIG_SND",
    "CONFIG_SOUND",
    "CONFIG_HOTPLUG_PCI",
)

# Values that must survive olddefconfig. "n" may disappear when a dependency
# is off; a missing "n" still counts as held.
OVERRIDES = {
    "CONFIG_NR_CPUS": "32",
    "CONFIG_MAXSMP": "n",
    "CONFIG_DEBUG_INFO": "n",
    "CONFIG_DEBUG_INFO_NONE": "y",
    "CONFIG_DEBUG_INFO_BTF": "n",
    "CONFIG_DEBUG_INFO_DWARF_TOOLCHAIN_DEFAULT": "n",
    "CONFIG_DEBUG_INFO_DWARF4": "n",
    "CONFIG_DEBUG_INFO_DWARF5": "n",
    "CONFIG_MEMCG": "n",
    "CONFIG_MEMCG_KMEM": "n",
    "CONFIG_NUMA": "n",
    "CONFIG_MEMORY_HOTPLUG": "n",
    "CONFIG_MEMORY_HOTREMOVE": "n",
    "CONFIG_ACPI_HOTPLUG_MEMORY": "n",
    "CONFIG_BPF_SYSCALL": "n",
    "CONFIG_AF_KCM": "n",
    "CONFIG_BPF_JIT": "n",
    "CONFIG_BPF_LSM": "n",
    "CONFIG_CGROUP_BPF": "n",
    "CONFIG_XDP_SOCKETS": "n",
    "CONFIG_IPV6_SEG6_LWTUNNEL": "n",
    "CONFIG_IPV6_SEG6_HMAC": "n",
    "CONFIG_IPV6_SEG6_BPF": "n",
    "CONFIG_NETFILTER_XT_MATCH_BPF": "n",
    "CONFIG_NET_CLS_BPF": "n",
    "CONFIG_NET_ACT_BPF": "n",
    "CONFIG_BPF_STREAM_PARSER": "n",
    "CONFIG_LWTUNNEL_BPF": "n",
    "CONFIG_BPF_EVENTS": "n",
    "CONFIG_LOCALVERSION": '"-flavour"',
}


def load(path: Path) -> dict[str, str]:
    config: dict[str, str] = {}
    for raw in path.read_text(errors="replace").splitlines():
        line = raw.strip()
        if line.startswith("# CONFIG_") and line.endswith("is not set"):
            key = line.split()[1]
            config[key] = "n"
            continue
        if line.startswith("CONFIG_") and "=" in line:
            key, value = line.split("=", 1)
            config[key] = value
    return config


def apply_overrides(config: dict[str, str]) -> None:
    config.update(OVERRIDES)


def mismatches(config: dict[str, str]) -> list[str]:
    bad: list[str] = []
    for key, value in OVERRIDES.items():
        got = config.get(key)
        if got == value:
            continue
        if value == "n" and got is None:
            continue
        bad.append(f"{key}: want {value}, have {got}")
    return bad


def write(path: Path, config: dict[str, str]) -> None:
    lines = [f"{key}={value}" if value != "n" else f"# {key} is not set" for key, value in sorted(config.items())]
    path.write_text("\n".join(lines) + "\n")
    print(f"wrote {path} ({len(config)} symbols)")


def main() -> None:
    if len(sys.argv) == 3 and sys.argv[1] in ("--lock", "--check"):
        path = Path(sys.argv[2])
        config = load(path)
        if sys.argv[1] == "--check":
            bad = mismatches(config)
            if bad:
                print("\n".join(bad), file=sys.stderr)
                raise SystemExit(1)
            print("kernel config lock holds")
            return
        apply_overrides(config)
        write(path, config)
        return
    if len(sys.argv) != 4:
        print("usage: trim-kernel-config.py CLOUD GENERIC OUTPUT", file=sys.stderr)
        print("       trim-kernel-config.py --lock|--check CONFIG", file=sys.stderr)
        raise SystemExit(2)
    cloud = load(Path(sys.argv[1]))
    generic = load(Path(sys.argv[2]))
    output = Path(sys.argv[3])
    merged = dict(cloud)
    for key, value in generic.items():
        if key.startswith(KEEP_PREFIXES):
            merged[key] = value
    apply_overrides(merged)
    write(output, merged)


if __name__ == "__main__":
    main()
