#!/usr/bin/env bash
# Prepare a Raspberry Pi OS (Bookworm, arm64) system to run the portable-router
# daemon manually. Installs the packages the daemon drives and gets them out of
# its way (the daemon starts hostapd/dnsmasq itself; systemd must not).
#
# Run on the Pi as root:
#   sudo bash prepare-pi.sh
#
# Then run the daemon:
#   sudo ./portable-router
set -euo pipefail

if [[ $EUID -ne 0 ]]; then
	echo "must run as root: sudo bash $0" >&2
	exit 1
fi

echo "==> installing packages"
apt-get update
apt-get install -y hostapd dnsmasq network-manager iw

# hostapd ships masked on Raspberry Pi OS; unmask so we can start it.
echo "==> unmasking hostapd"
systemctl unmask hostapd || true

# The daemon owns hostapd/dnsmasq lifecycle. Stop + disable their boot autostart
# so systemd doesn't race us or hold the interface/port with a default config.
echo "==> disabling hostapd/dnsmasq autostart (the daemon drives them)"
systemctl disable --now hostapd || true
systemctl disable --now dnsmasq || true

# Wi-Fi is soft-blocked until a regulatory country is set; unblock it.
echo "==> unblocking wifi radios"
rfkill unblock wlan || true

# Enable IP forwarding now so NAT works once we add it (harmless otherwise).
echo "==> enabling ip_forward"
echo 'net.ipv4.ip_forward=1' >/etc/sysctl.d/99-portable-router.conf
sysctl --system >/dev/null

echo
echo "==> done. Start the daemon with:"
echo "      sudo ./portable-router"
echo "    then browse to http://<pi-ip>:8080 and complete setup."
