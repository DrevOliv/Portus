#!/bin/bash -e
# Install the daemon binary, systemd unit, and sysctl drop-in into the image.
# `make stage` copies the freshly built binary + unit into files/ before the build.

install -v -m 755 files/portable-router                  "${ROOTFS_DIR}/usr/local/bin/portable-router"
install -v -m 644 files/portable-router.service          "${ROOTFS_DIR}/etc/systemd/system/portable-router.service"
install -v -m 644 files/portable-router-hostapd.service  "${ROOTFS_DIR}/etc/systemd/system/portable-router-hostapd.service"
install -v -m 644 files/99-portable-router.conf          "${ROOTFS_DIR}/etc/sysctl.d/99-portable-router.conf"
