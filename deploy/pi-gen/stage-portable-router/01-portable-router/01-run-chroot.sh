#!/bin/bash -e
# Configure services inside the image (runs in the chroot).

# hostapd ships masked on Raspberry Pi OS.
systemctl unmask hostapd

# The daemon owns hostapd/dnsmasq lifecycle — they must not auto-start at boot.
systemctl disable hostapd
systemctl disable dnsmasq

# The network stack + our daemon should start at boot.
systemctl enable NetworkManager
systemctl enable portable-router
