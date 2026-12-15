#!/bin/sh
# Apply the base configuration inside the installed system.
# Run via Debian Installer's in-target. No recommends, journald masked,
# dhcpcd + iwd, udev stopped after coldplug, and ssh/timesync/dbus left off.
set -eu

export DEBIAN_FRONTEND=noninteractive

mkdir -p /etc/apt/apt.conf.d
cat > /etc/apt/apt.conf.d/99no-recommends << 'EOF'
APT::Install-Recommends "false";
APT::Install-Suggests "false";
EOF

mkdir -p /etc/systemd/system.conf.d
cat > /etc/systemd/system.conf.d/no-journal.conf << 'EOF'
[Manager]
LogTarget=kmsg
EOF

mkdir -p /etc/sysctl.d
cat > /etc/sysctl.d/99-flavour.conf << 'EOF'
vm.swappiness = 1
vm.min_free_kbytes = 2048
vm.watermark_scale_factor = 1
vm.lowmem_reserve_ratio = 0 256 32
vm.percpu_pagelist_high_fraction = 1048576
EOF

mkdir -p /etc/systemd/system.conf.d
cat > /etc/systemd/system.conf.d/accounting.conf << 'EOF'
[Manager]
DefaultCPUAccounting=no
DefaultIOAccounting=no
DefaultIPAccounting=no
DefaultMemoryAccounting=no
DefaultTasksAccounting=no
EOF

rm -f /etc/systemd/network/20-wired.network /etc/systemd/network/25-wireless.network

# iwd associates and configures wi-fi, including DHCP and DNS.
# dhcpcd does the same for Ethernet. NameResolvingService is left unset
# so iwd writes resolv.conf when a wireless lease arrives.
mkdir -p /etc/iwd
cat > /etc/iwd/main.conf << 'EOF'
[General]
EnableNetworkConfiguration=true
EOF

if [ ! -f /etc/dhcpcd.conf ]; then
    echo "dhcpcd.conf is missing. Install the dhcpcd package." >&2
    exit 1
fi
marker='# flavour: iwd owns wireless'
if ! grep -q -F "$marker" /etc/dhcpcd.conf; then
    cat >> /etc/dhcpcd.conf << EOF

$marker
denyinterfaces wl*
nohook hostname
nohook timesyncd.conf
EOF
fi

if ! grep -q -x 'noarp' /etc/dhcpcd.conf; then
    printf 'noarp\n' >> /etc/dhcpcd.conf
fi

mkdir -p /etc/systemd/system/dhcpcd.service.d
cat > /etc/systemd/system/dhcpcd.service.d/after-udev.conf << 'EOF'
[Unit]
After=flavour-udev-idle.service
Wants=flavour-udev-idle.service
EOF

# ifupdown ships in the base system and would run a second DHCP client.
printf 'auto lo\niface lo inet loopback\n' > /etc/network/interfaces
systemctl disable networking.service || true

systemctl disable systemd-networkd.service || true
systemctl mask systemd-networkd.service || true
systemctl disable systemd-networkd.socket || true
systemctl mask systemd-networkd.socket || true
systemctl disable systemd-networkd-wait-online.service || true
systemctl mask systemd-networkd-wait-online.service || true
systemctl enable dhcpcd.service
systemctl enable flavour-udev-idle.service
systemctl enable iwd.service

for unit in flavour-sample.service flavour-test.service; do
    path="/etc/systemd/system/$unit"
    if [ -f "$path" ]; then
        sed -i 's/^After=systemd-networkd\.service$/After=dhcpcd.service/' "$path"
    fi
done

# Drop services that pkgsel may have pulled in as recommends before this
# apt config existed. Packages that are not installed are skipped.
purge_if_installed() {
    pkg=$1
    status=$(dpkg-query -W -f='${Status}' "$pkg" 2>/dev/null || true)
    if [ "$status" = "install ok installed" ]; then
        apt-get purge -y "$pkg"
    fi
}

purge_if_installed dbus
purge_if_installed dbus-broker
purge_if_installed systemd-timesyncd
purge_if_installed openssh-server
purge_if_installed cron
purge_if_installed popularity-contest

# Keep the units masked even when the packages are absent, so nothing
# socket-activates them on first boot.
systemctl mask \
    dbus.service \
    dbus.socket \
    systemd-timesyncd.service \
    systemd-logind.service \
    ssh.service \
    ssh.socket \
    qemu-guest-agent.service \
    cron.service \
    systemd-journald.service \
    systemd-journald.socket \
    systemd-journald-dev-log.socket \
    systemd-journald-audit.socket \
    systemd-journald-varlink.socket \
    systemd-journal-flush.service \
    sys-kernel-debug.mount \
    sys-kernel-tracing.mount \
    sys-kernel-config.mount \
    sys-fs-fuse-connections.mount \
    systemd-pstore.service \
    modprobe@efi_pstore.service \
    apt-daily.timer \
    apt-daily-upgrade.timer \
    dpkg-db-backup.timer \
    man-db.timer \
    || true

# Drivers that are not part of the idle base. A balloon device must not attach.
mkdir -p /etc/modprobe.d /usr/lib/modprobe.d
cat > /etc/modprobe.d/flavour-idle.conf << 'EOF'
blacklist virtio_balloon
install virtio_balloon /bin/false
blacklist intel_rapl_msr
blacklist intel_rapl_common
blacklist intel_uncore
blacklist rapl
blacklist pcspkr
blacklist floppy
blacklist parport
blacklist parport_pc
blacklist ppdev
blacklist lp
blacklist kvm
blacklist kvm_intel
blacklist kvm_amd
blacklist irqbypass
blacklist iTCO_wdt
blacklist iTCO_vendor_support
blacklist intel_cstate
blacklist intel_powerclamp
blacklist x86_pkg_temp_thermal
EOF

printf 'install drm /bin/false\n' > /usr/lib/modprobe.d/flavour-gpu.conf
printf 'install soundcore /bin/false\ninstall snd /bin/false\n' > /usr/lib/modprobe.d/flavour-audio.conf
if dpkg-query -W -f='${Status}' xserver-xorg-core 2>/dev/null | grep -q 'install ok installed'; then
    : > /etc/modprobe.d/flavour-gpu.conf
fi

# The atomic recipe creates a swap partition. Runtime swap stays off.
if [ -f /etc/fstab ]; then
    sed -i '/[[:space:]]swap[[:space:]]/d' /etc/fstab
fi
systemctl mask swap.target || true

if [ -f /etc/default/grub ]; then
    # Keep this in sync with IDLE_KERNEL_ARGS in vm/reference.env and preseed.cfg.
    sed -i 's/^GRUB_CMDLINE_LINUX=.*/GRUB_CMDLINE_LINUX="console=tty0 console=ttyS0,115200 mitigations=off transparent_hugepage=never psi=0 nmi_watchdog=0 debugfs=off swiotlb=512 cgroup_disable=cpu,cpuacct,io,blkio,devices,pids,perf_event,hugetlb,rdma,misc,net_cls,net_prio,cpuset,memory thash_entries=4096 uhash_entries=256 audit=0"/' /etc/default/grub
    sed -i 's/^GRUB_TIMEOUT=.*/GRUB_TIMEOUT=1/' /etc/default/grub
    if ! grep -q '^GRUB_DISABLE_OS_PROBER=' /etc/default/grub; then
        printf 'GRUB_DISABLE_OS_PROBER=true\n' >> /etc/default/grub
    fi
    # serial-getty would add a process that is not part of the product console.
    ln -sfn /dev/null /etc/systemd/system/serial-getty@ttyS0.service
    flavour=$(ls /boot/vmlinuz-*-flavour 2>/dev/null | sed 's|.*/vmlinuz-||' | head -n 1 || true)
    generic=$(ls /boot/vmlinuz-*-amd64 2>/dev/null | sed 's|.*/vmlinuz-||' | grep -v cloud | head -n 1 || true)
    cloud=$(ls /boot/vmlinuz-*-cloud-amd64 2>/dev/null | sed 's|.*/vmlinuz-||' | head -n 1 || true)
    default=""
    if [ -n "$flavour" ]; then
        default=$flavour
    elif [ -n "$generic" ] && [ -n "$cloud" ]; then
        default=$generic
    fi
    if [ -n "$default" ]; then
        sed -i "s|^GRUB_DEFAULT=.*|GRUB_DEFAULT=\"Advanced options for Debian GNU/Linux>Debian GNU/Linux, with Linux ${default}\"|" /etc/default/grub
    fi
    update-grub
fi

if command -v update-initramfs > /dev/null; then
    update-initramfs -u -k all
fi

# The product console is tty1. Mask the extra virtual terminals.
for tty in 2 3 4 5 6; do
    systemctl mask "getty@tty${tty}.service" || true
done

mkdir -p /etc/flavour /var/lib/flavour /usr/local/sbin
# The measurement image powers off after the sample. An interactive install,
# including VirtualBox, stays up so the console can be used.
if [ -f /tmp/flavour-interactive ]; then
    systemctl disable flavour-sample.service || true
    systemctl disable flavour-test.service || true
    rm -f /etc/flavour/sample-on-boot
else
    touch /etc/flavour/sample-on-boot
    systemctl enable flavour-sample.service
    systemctl enable flavour-test.service
fi
