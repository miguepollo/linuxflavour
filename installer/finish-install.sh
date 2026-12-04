#!/bin/sh
# Copy the flavour files into the target and apply the base configuration.
# Runs in the Debian Installer environment, where /target is the new system.
set -eu

mkdir -p \
    /target/usr/local/sbin \
    /target/usr/local/bin \
    /target/usr/share/flavour \
    /target/etc/systemd/system \
    /target/tmp \
    /target/root \
    /target/var/lib/flavour

cp /flavour/setup-base.sh /target/tmp/setup-base.sh
cp /flavour/flavour-sample.sh /target/usr/local/sbin/flavour-sample
cp /flavour/flavour-test-boot.sh /target/usr/local/sbin/flavour-test-boot
cp /flavour/flavour-udev-idle.sh /target/usr/local/sbin/flavour-udev-idle
cp /flavour/flavour-sample.service /target/etc/systemd/system/flavour-sample.service
cp /flavour/flavour-test.service /target/etc/systemd/system/flavour-test.service
cp /flavour/flavour-udev-idle.service /target/etc/systemd/system/flavour-udev-idle.service
chmod 755 \
    /target/tmp/setup-base.sh \
    /target/usr/local/sbin/flavour-sample \
    /target/usr/local/sbin/flavour-test-boot \
    /target/usr/local/sbin/flavour-udev-idle

if [ -f /flavour/interactive ]; then
    touch /target/tmp/flavour-interactive
fi
if [ -x /flavour/payload/flavour ]; then
    cp /flavour/payload/flavour /target/usr/local/bin/flavour
    chmod 755 /target/usr/local/bin/flavour
fi
if [ -d /flavour/payload/modules ]; then
    cp -a /flavour/payload/modules /target/usr/share/flavour/modules
fi
if [ -f /flavour/payload/catalog.json ]; then
    cp /flavour/payload/catalog.json /target/usr/share/flavour/catalog.json
    cp /flavour/payload/catalog.json /target/var/lib/flavour/catalog.json
fi
if [ -f /flavour/xinitrc ]; then
    cp /flavour/xinitrc /target/root/.xinitrc
fi
if [ -f /flavour/issue ]; then
    cp /flavour/issue /target/etc/issue
fi
if [ -f /flavour/motd ]; then
    cp /flavour/motd /target/etc/motd
fi

in-target /tmp/setup-base.sh
