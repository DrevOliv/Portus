#!/bin/bash -e
# Configure services inside the image (runs in the chroot).

# We run hostapd through our own unit (portable-router-hostapd.service), so mask
# Debian's stock hostapd.service to make sure it can never start and grab the
# interface. `mask` works whether or not the stock unit is present.
systemctl mask hostapd || true

# The daemon owns the hostapd/dnsmasq lifecycle — neither auto-starts at boot.
# (Our portable-router-hostapd.service is intentionally left disabled too; the
# daemon starts it when it applies the AP config.)
systemctl disable dnsmasq || true

# The network stack + our daemon should start at boot.
systemctl enable NetworkManager
systemctl enable portable-router
