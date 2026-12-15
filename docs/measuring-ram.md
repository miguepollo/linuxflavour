# Measuring RAM

The official figure is `MemTotal - MemAvailable` from `/proc/meminfo`, read on the installed reference virtual machine. It includes kernel memory. There is no swap and no zram.

## Idle system

`scripts/measure-headless.sh` boots the reference VM five times. Each boot waits 60 seconds and records the figure. The published value is the median. The process table is diagnostic only.

```sh
bash scripts/measure-headless.sh
```

Results are written to `results/phase1-headless.txt`.

## Applications

`scripts/measure-catalog.sh` installs each catalogue package, opens it, waits 12 seconds, and subtracts the memory used just before launch. Page cache is dropped before that baseline. The package is then purged. The run is repeated. The catalogue stores the median of the two runs.

Text programs run in a terminal with `TERM` set. Graphical programs run as the user `flavour` on `DISPLAY=:99`, an Xorg dummy screen with twm. When the system-wide delta is swallowed by other memory moving around, the catalogue stores the sum of that program's PSS instead, and says so in `method`.

```sh
bash scripts/measure-catalog.sh
```

The JSON catalogue is `catalog/catalog.json`. Fields: package, version, RAM, both runs, launch command, method, date, Debian version, and the virtual machine description.

The TUI orders apps with these numbers.

## What the base trims

Part of `MemTotal - MemAvailable` is not memory in use. The kernel subtracts its zone reserves and watermarks, so lowering them moves the figure and also leaves that memory free for programs.

- `vm.lowmem_reserve_ratio = 0 256 32`: no reserve in `ZONE_DMA` (the first 16 MiB) against larger allocations.
- `vm.min_free_kbytes = 2048`: about a third of the kernel's default for 2 GiB. It sets the minimum watermark. On 2 GiB the low watermark sits 512 KiB above it, and the high watermark another 512 KiB above that. With the page cache filling RAM, network and wifi drivers have less room for atomic allocations and direct reclaim starts sooner. Raise it if `page allocation failure` shows up in `dmesg`.
- `vm.watermark_scale_factor = 1`: the gap between watermarks drops from 0.1% of RAM to 0.01%, or a quarter of the minimum watermark when that is larger.
- `vm.percpu_pagelist_high_fraction = 1048576`: the per-CPU free page lists stay at their floor, about 1 MiB per CPU and zone. Pages on those lists do not count as free, and by default each CPU may keep the zone's low watermark divided by the CPU count.
- Kernel command line (`IDLE_KERNEL_ARGS` in `vm/reference.env`): besides the flags listed in `docs/install.md`, `audit=0` for the Debian kernel, which still builds audit in, and TCP and UDP hash tables sized for a desktop instead of scaled with RAM.
- Kernel config: no function tracer, kprobes, KSM, zswap, hung task detector, block throttling, per-CPU partial slabs, or EFI pstore.
- dhcpcd runs with `noarp`: no ARP process per interface, no duplicate address check, no IPv4LL fallback.
- `kvm`, the watchdog, RAPL and other idle drivers are blacklisted in `/etc/modprobe.d/flavour-idle.conf`. Load kvm with `modprobe kvm_intel` or `modprobe kvm_amd`.
- GPU and sound drivers do not load in the base. The `logind` module allows GPU drivers and the `audio` module allows sound drivers, from the next boot. Install profiles with X allow GPU drivers from the start. The console uses the firmware framebuffer or VGA text mode.
- pstore, the apt and man-db timers, and the debugfs and tracefs mounts are masked.

The sample also records the per-CPU free lists, the kernel thread count, the largest slab caches, the largest vmalloc users, and every loaded module with its size. The summary prints them for the boot closest to the median.
