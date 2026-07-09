#!/bin/bash -e
# Slim the image and speed up boot. Runs in the chroot, last in our stage (after
# the daemon and Tailscale are installed) so nothing we keep is pulled out from
# under us. Everything here is safe for a headless router appliance: no desktop,
# no interactive config, no local user beyond SSH admin.

# ---------------------------------------------------------------------------
# 1. Remove packages an appliance never uses
# ---------------------------------------------------------------------------
# - raspi-config: interactive setup tool (we configure via the web UI). It is
#   the main thing pulling in Python on Lite. First-boot filesystem expansion is
#   handled by raspberrypi-sys-mods' firstboot (kept), not by raspi-config, so
#   removing it is safe.
# - dphys-swapfile: swap on an SD card is slow and wears the card — a router
#   doesn't need it. Removing the package also removes its boot service.
# - triggerhappy: a GPIO hotkey daemon we don't use.
# - modemmanager: for cellular modems we don't have; it also delays networking.
# - rsyslog: journald already handles logging; dropping it avoids duplicate
#   /var/log writes to the SD card.
# - man-db / manpages: no on-box man reader needed on an appliance.
# - rpicam-apps / libcamera-apps: the camera capture stack — a router has no
#   camera. (Reinstallable later if ever needed.)
# (Bluetooth, audio, and all Wi-Fi/USB firmware are deliberately kept — a USB
# Wi-Fi adapter needs its vendor firmware, so we never touch firmware-*.)
# Best-effort: a package missing on a given release must not fail the build.
export DEBIAN_FRONTEND=noninteractive
for pkg in raspi-config dphys-swapfile triggerhappy modemmanager \
	rsyslog man-db manpages \
	rpicam-apps rpicam-apps-lite libcamera-apps; do
	apt-get purge -y "$pkg" 2>/dev/null || true
done

# Python is now only present (if at all) as a leftover dependency. Mark the
# runtime auto so autoremove drops it *iff* nothing else still needs it — we
# never force it out, so an image that genuinely needs Python still boots.
apt-mark auto 'python3' 'python3-minimal' 'libpython3-stdlib' 'libpython3.*' 2>/dev/null || true

apt-get autoremove --purge -y || true
apt-get clean
# NB: do NOT `rm -rf /var/lib/apt/lists/*` here. This is the last sub-stage of
# stage-portus; pi-gen's export-image stage runs next and installs userconf-pi
# (export-image/01-user-rename). An empty apt index makes that fail with
# "Unable to locate package userconf-pi". pi-gen's own finalise step clears the
# lists from the exported image, so we lose no size by leaving them in place.

# Strip documentation, man pages, and unused locales — pure size savings on a
# headless box (no man reader, a single locale). Keeps English and C.
rm -rf /usr/share/doc/* /usr/share/man/* /usr/share/info/* /usr/share/lintian /usr/share/bug 2>/dev/null || true
find /usr/share/locale -mindepth 1 -maxdepth 1 -type d ! -name 'en*' ! -name 'C*' -exec rm -rf {} + 2>/dev/null || true

# ---------------------------------------------------------------------------
# 2. Disable services that slow or clutter boot
# ---------------------------------------------------------------------------
# NetworkManager-wait-online blocks boot until the network is "up" — the daemon
# doesn't need that, and it can cost tens of seconds. The apt/man timers do
# background work (updates, index rebuilds) an appliance shouldn't. timesyncd,
# avahi (router.local), fstrim (SD health), and Bluetooth are left enabled.
systemctl mask NetworkManager-wait-online.service 2>/dev/null || true
systemctl mask systemd-networkd-wait-online.service 2>/dev/null || true
systemctl disable apt-daily.timer apt-daily-upgrade.timer 2>/dev/null || true
systemctl mask apt-daily.service apt-daily-upgrade.service 2>/dev/null || true
systemctl disable man-db.timer 2>/dev/null || true

# Cap the journal so logs can't slowly fill the SD card on a long-lived router.
mkdir -p /etc/systemd/journald.conf.d
cat >/etc/systemd/journald.conf.d/00-portus.conf <<'EOF'
# Keep on-disk logs bounded on an appliance that runs for months.
[Journal]
SystemMaxUse=50M
EOF

# ---------------------------------------------------------------------------
# 3. Quiet, quick boot (firmware + kernel cmdline)
# ---------------------------------------------------------------------------
BOOTDIR=/boot/firmware
[ -d "$BOOTDIR" ] || BOOTDIR=/boot
CONFIG="$BOOTDIR/config.txt"
CMDLINE="$BOOTDIR/cmdline.txt"

# config.txt: skip the rainbow splash and the boot delay.
if [ -f "$CONFIG" ] && ! grep -q "Portus slim" "$CONFIG"; then
	cat >>"$CONFIG" <<'EOF'

# --- Portus slim boot ---
disable_splash=1
boot_delay=0
EOF
fi

# cmdline.txt is a single line: append quiet + a low kernel log level so boot is
# fast and clean. Leave everything else (root=, rootwait, the firstboot init)
# untouched.
if [ -f "$CMDLINE" ] && ! grep -qw quiet "$CMDLINE"; then
	sed -i 's/[[:space:]]*$/ quiet loglevel=3/' "$CMDLINE"
fi
