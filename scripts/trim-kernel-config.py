#!/usr/bin/env python3
"""Build a .config from Debian's cloud kernel plus laptop drivers as modules.

Idle RAM stays close to the cloud kernel. Wifi, USB and graphics are modules,
so they do not sit in RAM until the hardware is present.

The locked symbols drop idle allocations that the cloud config keeps for
servers: a 32-CPU cap, no NUMA, no memory hotplug, and no BPF syscall.
CONFIG_BPF itself stays, because CONFIG_NET selects the classic interpreter.
Machines with more than 32 hardware threads boot with 32 CPUs.

Further locks keep resident RAM down on the running system, not only the
image size. Transparent hugepages, compaction, KSM, PSI, ftrace, kprobes,
and the extra cgroup controllers are off. The tick is idle, not full nohz.
The kernel is built with -Os, with the guess unwinder instead of ORC or
frame pointers, and debugfs is not built. NVMe, FUSE, and virtio-fs
are modules so they stay out of RAM until something opens them.
Xen guest support, hibernation, 32-bit emulation, kexec, IMA, and the
LSMs are left out of the image. So are netfilter, hugetlb, io_uring,
DAX, the IOMMU drivers, and IPsec. The framebuffer is a module. Perf
stays, because x86 always selects it.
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
    # Smaller image: -Os, function symbols only, guess unwinder (no ORC tables,
    # no frame-pointer text growth). Guess unwinder requires stack depot off.
    "CONFIG_CC_OPTIMIZE_FOR_SIZE": "y",
    "CONFIG_CC_OPTIMIZE_FOR_PERFORMANCE": "n",
    "CONFIG_KALLSYMS_ALL": "n",
    "CONFIG_UNWINDER_ORC": "n",
    "CONFIG_UNWINDER_FRAME_POINTER": "n",
    "CONFIG_UNWINDER_GUESS": "y",
    "CONFIG_STACKDEPOT": "n",
    "CONFIG_KFENCE": "n",
    # Do not inflate anonymous memory or scan for duplicate pages.
    "CONFIG_TRANSPARENT_HUGEPAGE": "n",
    "CONFIG_TRANSPARENT_HUGEPAGE_ALWAYS": "n",
    "CONFIG_TRANSPARENT_HUGEPAGE_MADVISE": "n",
    "CONFIG_KSM": "n",
    "CONFIG_COMPACTION": "n",
    # Tracing and debug hooks allocate tables and a debugfs tree at boot.
    "CONFIG_FTRACE": "n",
    "CONFIG_FUNCTION_TRACER": "n",
    "CONFIG_FUNCTION_GRAPH_TRACER": "n",
    "CONFIG_DYNAMIC_FTRACE": "n",
    "CONFIG_FTRACE_SYSCALLS": "n",
    "CONFIG_KPROBES": "n",
    "CONFIG_KPROBE_EVENTS": "n",
    "CONFIG_UPROBES": "n",
    "CONFIG_DYNAMIC_DEBUG": "n",
    "CONFIG_DYNAMIC_DEBUG_CORE": "n",
    "CONFIG_DEBUG_FS_ALLOW_ALL": "n",
    "CONFIG_DEBUG_FS_ALLOW_NONE": "n",
    "CONFIG_DEBUG_FS_DISALLOW_MOUNT": "n",
    "CONFIG_SCHED_DEBUG": "n",
    "CONFIG_SCHEDSTATS": "n",
    "CONFIG_TASK_XACCT": "n",
    "CONFIG_TASK_IO_ACCOUNTING": "n",
    "CONFIG_PSI": "n",
    "CONFIG_SLUB_DEBUG": "n",
    "CONFIG_BOOT_PRINTK_DELAY": "n",
    "CONFIG_X86_DEBUG_FPU": "n",
    "CONFIG_CRYPTO_MANAGER_DISABLE_TESTS": "y",
    # Idle tick. Full nohz keeps context tracking and RCU offload threads.
    # Generic dyntick accounting is what selects context tracking once full
    # nohz is gone, so the plain tick accounting has to take its place.
    "CONFIG_NO_HZ_FULL": "n",
    "CONFIG_NO_HZ_IDLE": "y",
    "CONFIG_RCU_NOCB_CPU": "n",
    "CONFIG_VIRT_CPU_ACCOUNTING_GEN": "n",
    "CONFIG_VIRT_CPU_ACCOUNTING_NATIVE": "n",
    "CONFIG_TICK_CPU_ACCOUNTING": "y",
    "CONFIG_CONTEXT_TRACKING_USER": "n",
    # Autogroup creates a scheduler group per session and forces the CPU
    # controller on. The net classid controller is only there for two
    # packet classifiers the base does not use.
    "CONFIG_SCHED_AUTOGROUP": "n",
    "CONFIG_NETFILTER_XT_MATCH_CGROUP": "n",
    "CONFIG_NET_CLS_CGROUP": "n",
    # Cgroup v2 stays. Controllers pid 1 does not need stay out of every cgroup.
    "CONFIG_BLK_CGROUP": "n",
    "CONFIG_BLK_CGROUP_IOCOST": "n",
    "CONFIG_BLK_DEV_THROTTLING": "n",
    "CONFIG_BLK_DEBUG_FS": "n",
    "CONFIG_CGROUP_SCHED": "n",
    "CONFIG_FAIR_GROUP_SCHED": "n",
    "CONFIG_CFS_BANDWIDTH": "n",
    "CONFIG_CGROUP_PIDS": "n",
    "CONFIG_CGROUP_RDMA": "n",
    "CONFIG_CGROUP_FREEZER": "n",
    "CONFIG_CGROUP_HUGETLB": "n",
    "CONFIG_CGROUP_DEVICE": "n",
    "CONFIG_CGROUP_CPUACCT": "n",
    "CONFIG_CGROUP_PERF": "n",
    "CONFIG_CGROUP_MISC": "n",
    "CONFIG_CGROUP_DEBUG": "n",
    "CONFIG_CGROUP_NET_PRIO": "n",
    "CONFIG_CGROUP_NET_CLASSID": "n",
    "CONFIG_CPUSETS": "n",
    # Not resident until the hardware or the mount shows up.
    "CONFIG_BLK_DEV_NVME": "m",
    "CONFIG_NVME_CORE": "m",
    "CONFIG_FUSE_FS": "m",
    "CONFIG_VIRTIO_FS": "m",
    # printk ring: 16 KiB, no extra per-CPU buffer. Four 8250 ports, not 32.
    "CONFIG_LOG_BUF_SHIFT": "14",
    "CONFIG_LOG_CPU_MAX_BUF_SHIFT": "0",
    "CONFIG_SERIAL_8250_NR_UARTS": "4",
    "CONFIG_SERIAL_8250_RUNTIME_UARTS": "4",
    # Built into vmlinux, so they occupy RAM on every boot. KVM and Hyper-V
    # guests stay. Xen PV cannot be a module. 32-bit binaries are not a target.
    "CONFIG_XEN": "n",
    "CONFIG_XEN_PV": "n",
    "CONFIG_XEN_PVH": "n",
    "CONFIG_XEN_PVHVM": "n",
    "CONFIG_HIBERNATION": "n",
    "CONFIG_IA32_EMULATION": "n",
    "CONFIG_KEXEC": "n",
    "CONFIG_KEXEC_FILE": "n",
    "CONFIG_CRASH_DUMP": "n",
    "CONFIG_KEXEC_CORE": "n",
    "CONFIG_MPTCP": "n",
    "CONFIG_AUDIT": "n",
    "CONFIG_AUDITSYSCALL": "n",
    "CONFIG_KALLSYMS": "n",
    "CONFIG_KALLSYMS_ABSOLUTE_PERCPU": "n",
    "CONFIG_PROFILING": "n",
    "CONFIG_X86_KERNEL_IBT": "n",
    "CONFIG_MODULE_SIG": "n",
    "CONFIG_MODULE_SIG_ALL": "n",
    "CONFIG_MODULE_SIG_FORMAT": "n",
    "CONFIG_PSTORE": "n",
    "CONFIG_ACPI_APEI": "n",
    "CONFIG_CHECKPOINT_RESTORE": "n",
    "CONFIG_MD": "n",
    "CONFIG_ACPI_EC_DEBUGFS": "n",
    "CONFIG_DEBUG_LIST": "n",
    "CONFIG_SUNRPC_DEBUG": "n",
    "CONFIG_NOTIFIER_ERROR_INJECTION": "n",
    "CONFIG_DEBUG_FS": "n",
    "CONFIG_FONT_8x8": "n",
    "CONFIG_FONT_TER16x32": "n",
    "CONFIG_FRAMEBUFFER_CONSOLE_ROTATION": "n",
    # IMA keeps a measurement list. AppArmor forces audit on, and lockdown
    # forces module signatures. None of those LSMs are part of the base.
    "CONFIG_IMA": "n",
    "CONFIG_IMA_APPRAISE": "n",
    "CONFIG_EVM": "n",
    "CONFIG_INTEGRITY": "n",
    "CONFIG_SECURITY_SELINUX": "n",
    "CONFIG_SECURITY_SMACK": "n",
    "CONFIG_SECURITY_TOMOYO": "n",
    "CONFIG_SECURITY_IPE": "n",
    "CONFIG_SECURITY_APPARMOR": "n",
    "CONFIG_SECURITY_LOCKDOWN_LSM": "n",
    "CONFIG_SECURITY_LOCKDOWN_LSM_EARLY": "n",
    "CONFIG_DEFAULT_SECURITY_APPARMOR": "n",
    "CONFIG_DEFAULT_SECURITY_DAC": "y",
    "CONFIG_SECURITY_YAMA": "n",
    "CONFIG_SECURITY_LANDLOCK": "n",
    "CONFIG_SECURITY": "n",
    "CONFIG_SECURITYFS": "n",
    # Firewall, IPsec, huge pages, io_uring and DAX are not part of the
    # idle base. The framebuffer loads only when a console needs it.
    "CONFIG_NETFILTER": "n",
    "CONFIG_NET_SCHED": "n",
    "CONFIG_DEFAULT_FQ_CODEL": "n",
    "CONFIG_IPV6_MIP6": "n",
    "CONFIG_NET_IPVTI": "n",
    "CONFIG_IPV6_VTI": "n",
    "CONFIG_INET_ESP": "n",
    "CONFIG_INET6_ESP": "n",
    "CONFIG_INET_AH": "n",
    "CONFIG_INET6_AH": "n",
    "CONFIG_INET_IPCOMP": "n",
    "CONFIG_INET6_IPCOMP": "n",
    "CONFIG_XFRM_USER": "n",
    "CONFIG_XFRM_INTERFACE": "n",
    "CONFIG_XFRM_SUB_POLICY": "n",
    "CONFIG_XFRM_MIGRATE": "n",
    "CONFIG_XFRM_STATISTICS": "n",
    "CONFIG_XFRM_AH": "n",
    "CONFIG_XFRM_ESP": "n",
    "CONFIG_XFRM_IPCOMP": "n",
    "CONFIG_XFRM_ALGO": "n",
    "CONFIG_NET_KEY": "n",
    "CONFIG_XFRM": "n",
    "CONFIG_HUGETLBFS": "n",
    "CONFIG_HUGETLB_PAGE": "n",
    "CONFIG_BLK_DEV_UBLK": "n",
    "CONFIG_IO_URING": "n",
    "CONFIG_FS_DAX": "n",
    "CONFIG_X86_PMEM_LEGACY": "n",
    "CONFIG_ACPI_NFIT": "n",
    "CONFIG_LIBNVDIMM": "n",
    "CONFIG_BLK_DEV_PMEM": "n",
    "CONFIG_DAX": "n",
    "CONFIG_INTEL_IOMMU": "n",
    "CONFIG_AMD_IOMMU": "n",
    "CONFIG_PCIEAER": "n",
    "CONFIG_MEMORY_FAILURE": "n",
    "CONFIG_RAS": "n",
    # The EFI framebuffer driver exists only when FB is built in. Keep FB
    # modular so that code stays out of RAM until a console is opened.
    # efifb itself is then unavailable; DRM's fbdev emulation covers the
    # screen once its module loads.
    "CONFIG_FB": "m",
    "CONFIG_FB_EFI": "n",
    "CONFIG_FRAMEBUFFER_CONSOLE": "y",
    "CONFIG_TCG_TPM": "m",
    "CONFIG_TCG_TIS": "m",
    "CONFIG_TCG_CRB": "m",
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
