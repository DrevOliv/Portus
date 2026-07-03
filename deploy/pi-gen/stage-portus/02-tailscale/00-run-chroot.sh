#!/bin/bash -e
# Install Tailscale from its official repo and enable the daemon (login happens
# at runtime via the web UI). Derives the release codename from the image so it
# always matches whatever pi-gen built.

. /etc/os-release # sets VERSION_CODENAME (e.g. trixie)

curl -fsSL "https://pkgs.tailscale.com/stable/raspbian/${VERSION_CODENAME}.noarmor.gpg" \
	-o /usr/share/keyrings/tailscale-archive-keyring.gpg
curl -fsSL "https://pkgs.tailscale.com/stable/raspbian/${VERSION_CODENAME}.tailscale-keyring.list" \
	-o /etc/apt/sources.list.d/tailscale.list

apt-get update
apt-get install -y tailscale

systemctl enable tailscaled
