# Install

The image is Debian 13 (trixie) for x86_64. It installs with Debian Installer and a preseed that keeps the base small.

## Reference virtual machine

Measurements use one fixed machine so the numbers can be compared:

- 2 vCPU, 2048 MiB RAM, no memory balloon
- 20 GiB virtio disk, UEFI, no swap and no zram
- virtio network

Build and install it from a checkout:

```sh
python3 scripts/bootstrap-host-tools.py
bash scripts/prepare-installer.sh
bash scripts/install-reference-vm.sh
```

`prepare-installer.sh` downloads the Debian 13.7 netinst ISO and appends the preseed to the installer initrd. The root password for that image is written to `build/root.password`.

## What the base contains

The installed system boots to a tty. Ethernet comes up with `dhcpcd`. `iwd` associates to wi-fi and configures that interface, including its address. `systemd-networkd` is masked. `udev` enumerates the hardware present at boot and then stops; a device attached later is not set up until `udev` is started again. These stay off until you enable them: sshd, time synchronization, D-Bus, and audio. `apt` does not install recommended packages. journald is masked; pid 1 logs to the kernel console. debugfs, tracefs, and the fuse control filesystem are masked. The kernel command line turns mitigations, transparent hugepages, PSI, the NMI watchdog, debugfs, and audit off, caps the SWIOTLB pool at 1 MiB, sizes the TCP and UDP hash tables for a desktop, and disables cgroup controllers the base does not use. The minimum watermark is 2 MiB, `ZONE_DMA` keeps no reserve, and the per-CPU free page lists stay at their floor. kvm, the watchdog, RAPL, and other idle drivers are blacklisted. The flavour kernel allows 32 CPUs, is built for size, and uses the guess unwinder. Hugepages, compaction, KSM, KFENCE, ftrace, netfilter, packet scheduling, IPsec, io_uring, DAX, the IOMMU drivers, and the extra cgroup controllers are out. So are Xen, hibernation, 32-bit emulation, kexec, IMA, and the Linux security modules. The console uses the EFI framebuffer, built into the kernel. GPU and sound drivers stay blocked until the `logind` and `audio` modules allow them, from the next boot. Suspend, KVM guest support, EFI, and the wifi, USB, and graphics drivers stay. Perf stays in the image because the x86 architecture selects it. The classic BPF interpreter stays because the network stack selects it.

The ISO is expected to carry `non-free-firmware` so wifi works on real machines. The firmware packages come from Debian's non-free-firmware archive. The flavour's own code is separate from those blobs.

## VirtualBox

`bash scripts/build-iso.sh` writes `build/flavour-13.7.0-amd64.iso`. Attach that file as the optical drive. The Debian netinst ISO in `build/` is the upstream installer and does not install this system.

Create a new virtual machine:

- Type Linux, version Debian (64-bit)
- 2048 MiB RAM, one empty disk of at least 20 GiB
- Network attached, NAT is enough. The install downloads packages
- BIOS or EFI both boot. The menu starts the install after a few seconds

The installer picks the first disk (`/dev/sda` on VirtualBox, `/dev/vda` on QEMU) and powers the machine off when it finishes. Remove the ISO, then start the machine. It stays up. Log in as root. The password is `flavour`, and the login screen repeats it.

`startx` opens a small window manager and a terminal. Run `flavour` there. Enter opens an app, `i` installs it, `t` measures its RAM. That needs the graphical session: `t` does nothing useful on the text console.

The QEMU reference image is separate. It still powers off after the RAM sample, and its root password stays in `build/root.password`.

## Profiles

Package lists for the four install profiles live in `installer/profiles/`. The reference image uses the headless list. Graphical profiles add packages on top of that base. GNOME and KDE Plasma are not profiles. Install those, and any other session, later from the TUI. No profile and no TUI session starts a display manager.
