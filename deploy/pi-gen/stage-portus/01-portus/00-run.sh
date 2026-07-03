#!/bin/bash -e
# Install the daemon binary, systemd unit, and sysctl drop-in into the image.
# `make stage` copies the freshly built binary + unit into files/ before the build.

install -v -m 755 files/portus                  "${ROOTFS_DIR}/usr/local/bin/portus"
install -v -m 644 files/portus.service          "${ROOTFS_DIR}/etc/systemd/system/portus.service"
install -v -m 644 files/portus-hostapd.service  "${ROOTFS_DIR}/etc/systemd/system/portus-hostapd.service"
install -v -m 644 files/99-portus.conf          "${ROOTFS_DIR}/etc/sysctl.d/99-portus.conf"
