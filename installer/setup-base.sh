#!/bin/sh
# Apply the base configuration inside the installed system.
# Run via Debian Installer's in-target. No recommends, journald masked,
# networkd + iwd, and ssh/timesync/dbus left off.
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
vm.min_free_kbytes = 4096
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

mkdir -p /etc/systemd/network
cat > /etc/systemd/network/20-wired.network << 'EOF'
[Match]
Name=en* eth*

[Network]
DHCP=yes
LLMNR=no
LLDP=no

[DHCPv4]
UseDNS=yes
EOF

cat > /etc/systemd/network/25-wireless.network << 'EOF'
[Match]
Name=wl*

[Network]
DHCP=yes
LLMNR=no
LLDP=no

[DHCPv4]
UseDNS=yes
EOF

mkdir -p /etc/iwd
cat > /etc/iwd/main.conf << 'EOF'
[General]
EnableNetworkConfiguration=false

[Network]
NameResolvingService=none
EOF

# ifupdown ships in the base system and would run a second DHCP client.
printf 'auto lo\niface lo inet loopback\n' > /etc/network/interfaces
systemctl disable networking.service || true

systemctl enable systemd-networkd.service
systemctl disable systemd-networkd-wait-online.service || true
systemctl mask systemd-networkd-wait-online.service || true
systemctl enable iwd.service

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
    || true

# The atomic recipe creates a swap partition. Runtime swap stays off.
if [ -f /etc/fstab ]; then
    sed -i '/[[:space:]]swap[[:space:]]/d' /etc/fstab
fi
systemctl mask swap.target || true

if [ -f /etc/default/grub ]; then
    sed -i 's/^GRUB_CMDLINE_LINUX=.*/GRUB_CMDLINE_LINUX="console=ttyS0,115200 mitigations=off"/' /etc/default/grub
    sed -i 's/^GRUB_TIMEOUT=.*/GRUB_TIMEOUT=1/' /etc/default/grub
    if ! grep -q '^GRUB_DISABLE_OS_PROBER=' /etc/default/grub; then
        printf 'GRUB_DISABLE_OS_PROBER=true\n' >> /etc/default/grub
    fi
    # serial-getty would add a process that is not part of the product console.
    ln -sfn /dev/null /etc/systemd/system/serial-getty@ttyS0.service
    generic=$(ls /boot/vmlinuz-*-amd64 2>/dev/null | sed 's|.*/vmlinuz-||' | grep -v cloud | head -n 1 || true)
    cloud=$(ls /boot/vmlinuz-*-cloud-amd64 2>/dev/null | sed 's|.*/vmlinuz-||' | head -n 1 || true)
    if [ -n "$generic" ] && [ -n "$cloud" ]; then
        sed -i "s|^GRUB_DEFAULT=.*|GRUB_DEFAULT=\"Advanced options for Debian GNU/Linux>Debian GNU/Linux, with Linux ${generic}\"|" /etc/default/grub
    fi
    update-grub
fi

# The product console is tty1. Mask the extra virtual terminals.
for tty in 2 3 4 5 6; do
    systemctl mask "getty@tty${tty}.service" || true
done

mkdir -p /etc/flavour /var/lib/flavour /usr/local/sbin
touch /etc/flavour/sample-on-boot
systemctl enable flavour-sample.service
systemctl enable flavour-test.service
