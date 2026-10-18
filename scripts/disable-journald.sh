#!/bin/sh
# Stop and mask journald on an already installed system.
set -eu

mkdir -p /etc/systemd/system.conf.d
cat > /etc/systemd/system.conf.d/no-journal.conf << 'EOF'
[Manager]
LogTarget=kmsg
EOF

for unit in \
    systemd-journald.service \
    systemd-journald.socket \
    systemd-journald-dev-log.socket \
    systemd-journald-audit.socket \
    systemd-journald-varlink.socket \
    systemd-journal-flush.service
do
    systemctl mask "$unit" || true
done
systemctl stop systemd-journald.service systemd-journald.socket || true
echo "journald masked"
