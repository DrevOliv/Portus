# Image build process & configuration reference

This explains, step by step, how a flashable `portus` image is produced
and documents **every** file and setting the build adds to the OS. It's a
companion to `README.md` (which is the short how-to).

---

## 1. The pipeline at a glance

```
docker build                                            docker run --privileged
┌──────────────────────────────────────┐    ┌──────────────────────────────────────┐
│ Stage 1a (node)  build web UI ──┐    │    │ Stage 2 image (debian + pi-gen)      │
│ Stage 1b (golang) go build ◀────┘    │──▶ │  pi-gen ./build.sh                   │
│   → static arm64 binary (UI embedded)│    │   stage0 → stage1 → stage2 →         │
└──────────────────────────────────────┘    │   stage-portus → .img       │
                                            └──────────────────────────────────────┘
                                                             │
                                                             ▼
                                                     output/*.img(.xz)
```

- **`docker build`** compiles the Go daemon (stage 1) and assembles a pi-gen
  build environment (stage 2) with our custom stage baked in.
- **`docker run`** executes pi-gen, which debootstraps Raspberry Pi OS and runs
  each stage in order, ending with our stage, then exports the image.

Everything happens inside Docker; the host only needs Docker.

---

## 2. The Dockerfile (`deploy/pi-gen/Dockerfile`)

Multi-stage:

**Stage 1a — `webbuild` (`FROM node:22`)**
- `npm ci` (from `web/package-lock.json`) then `npm run build` — type-checks and
  bundles the SPA into `/web/dist`.
- Kept separate because the `golang` image has no Node; the built assets are
  copied into the Go stage next.

**Stage 1b — `gobuild` (`FROM golang:1.26`)**
- `go mod download`, then overlays the built UI (`COPY --from=webbuild /web/dist`)
  so `go:embed` bakes the SPA into the binary — independent of whatever `web/dist`
  was in the build context (it's `.dockerignore`'d).
- `go build` with `CGO_ENABLED=0 GOOS=linux GOARCH=arm64`.
- Produces a **static** arm64 binary (`/out/portus`) with the web UI
  embedded — no libc/runtime dependency, so it runs on the Pi image unchanged.

**Stage 2 — `imgbuild` (`FROM debian:trixie`)**  (matches the target release)
- `git clone -b arm64 pi-gen` — the **arm64 branch** builds 64-bit images.
- Installs exactly the packages pi-gen lists in its own `depends` file (parsed
  from the clone), so the deps always match what pi-gen actually needs — no
  hand-maintained list to drift.
- Copies our custom stage, `config`, the systemd unit, and the compiled binary
  into the pi-gen tree.
- `touch stage2/SKIP_IMAGES` — stops pi-gen exporting the plain Lite image, so
  only *our* image is produced.
- `CMD ["./build.sh"]` — pi-gen's native builder (we're already in a container,
  so we don't use its `build-docker.sh`).

Must be run `--privileged` because pi-gen mounts loopback image files.

---

## 3. pi-gen concepts (how stages run)

pi-gen builds an image as a series of **stages**, each layered on the previous:

| Stage | What it is |
|-------|-----------|
| stage0 | bootstrap: minimal Debian rootfs |
| stage1 | truly minimal boot |
| stage2 | **Raspberry Pi OS Lite** (our base) |
| stage-portus | **our custom stage** (adds the router) |

Within a stage, **sub-stage** directories (e.g. `01-portus/`) run in
name order. Inside each, files run by convention:
- `NN-packages` — apt packages to install.
- `NN-run.sh` — a script run on the **host**, with `${ROOTFS_DIR}` pointing at
  the image's filesystem (used to copy files in).
- `NN-run-chroot.sh` — a script run **inside the image** (chroot), used for
  `systemctl`, `apt`, etc.

Two marker files in our stage:
- `prerun.sh` — required boilerplate: `copy_previous` starts our stage from the
  finished stage2 rootfs.
- `EXPORT_IMAGE` — tells pi-gen to export a flashable image at the end of this
  stage (sets `IMG_SUFFIX=""`).

---

## 4. `config` — the pi-gen top-level settings

| Setting | Value | Meaning |
|---|---|---|
| `IMG_NAME` | `portus` | base name of the output image |
| `RELEASE` | `trixie` | Debian/RPi OS release (must match the pi-gen arm64 branch) |
| `TARGET_HOSTNAME` | `router` | the Pi's hostname (`router.local`) |
| `FIRST_USER_NAME` | `admin` | **the login/admin account**, created in the `sudo` group. The daemon later sets this user's password to the web admin password. |
| `FIRST_USER_PASS` | `changeme` | temporary password until the setup wizard sets it |
| `ENABLE_SSH` | `1` | SSH enabled at boot (LAN admin) |
| `LOCALE_DEFAULT` | `en_US.UTF-8` | system locale |
| `KEYBOARD_KEYMAP` / `KEYBOARD_LAYOUT` | `us` / `English (US)` | console keyboard |
| `TIMEZONE_DEFAULT` | `Etc/UTC` | timezone |
| `STAGE_LIST` | `stage0 stage1 stage2 ./stage-portus` | which stages to build (Lite + ours; no desktop) |

---

## 5. Everything our custom stage adds

### 5.1 Packages — `01-portus/00-packages`
Installed with apt into the image. **Must live inside the numbered sub-stage
directory** (`01-portus/`) — pi-gen only reads `*-packages` files from
sub-stages, so a list at the stage root is silently ignored (nothing installs).

| Package | Why |
|---|---|
| `hostapd` | broadcasts the Wi-Fi access point |
| `dnsmasq` | DHCP for AP clients |
| `network-manager` | the network stack; the daemon drives it over D-Bus |
| `iw` | wireless tooling (present for diagnostics) |
| `nftables` | NAT for internet sharing; the daemon loads its ruleset with `nft -f` |
| `iptables` | the iptables-nft compat layer, for tailscale |
| `rfkill` | unblock the wifi radio |
| `ca-certificates`, `curl` | needed to fetch the tailscale repo/key |

(`tailscale` is **not** here — it's added from its own repo in 5.4.)

### 5.2 Files installed — `01-portus/00-run.sh` (host)
Copies these files into the image rootfs:

| Source (`files/`) | Destination in image | Purpose |
|---|---|---|
| `portus` | `/usr/local/bin/portus` (0755) | the daemon binary |
| `portus.service` | `/etc/systemd/system/portus.service` (0644) | its systemd unit |
| `portus-hostapd.service` | `/etc/systemd/system/portus-hostapd.service` (0644) | our own hostapd unit (see 5.3) |
| `99-portus.conf` | `/etc/sysctl.d/99-portus.conf` (0644) | kernel sysctl |

`99-portus.conf` contains:
```
net.ipv4.ip_forward=1
```
This enables IP forwarding at boot so the Pi can route/NAT traffic between the AP
and the upstream.

### 5.3 Service setup — `01-portus/01-run-chroot.sh` (in image)
Runs `systemctl` inside the image to set boot behavior:

| Command | Why |
|---|---|
| `systemctl mask hostapd` | we run hostapd via our own unit; mask the stock one so it can never start and grab the interface |
| `systemctl disable dnsmasq` | the daemon owns dnsmasq's lifecycle — it must not auto-start |
| `systemctl enable NetworkManager` | the network stack must be up at boot |
| `systemctl enable portus` | our daemon starts at boot |

hostapd runs under **our own unit**, `portus-hostapd.service`
(`ExecStart=/usr/sbin/hostapd /etc/hostapd/hostapd.conf`), installed in 5.2 but
left **disabled** — the daemon starts/stops it when it applies the AP config.
This avoids Debian's stock `hostapd.service`, which is masked by default and only
finds its config through the `/etc/default/hostapd` `DAEMON_CONF` indirection.

The "daemon owns hostapd/dnsmasq, nothing auto-starts" pattern is the key
reliability decision: **one process owns those services** so systemd and the
daemon never race for the interface/port.

### 5.4 Tailscale — `02-tailscale/00-run-chroot.sh` (in image)
- Adds Tailscale's signing key to `/usr/share/keyrings/` and its apt source to
  `/etc/apt/sources.list.d/tailscale.list` (codename read from `/etc/os-release`,
  so it matches the built release).
- `apt-get install -y tailscale`.
- `systemctl enable tailscaled` — the tailscale daemon runs at boot; **login
  happens at runtime** via the web UI (`POST /api/tailscale/login`), so no
  credentials are baked into the image.

### 5.5 Slimming & fast boot — `03-slim/00-run-chroot.sh` (in image)

Runs last so it never removes something an earlier sub-stage relies on. All
changes are safe for a headless appliance:

- **Removes** `raspi-config` (the main pull for Python — we configure via the
  web UI; first-boot resize is done by `raspberrypi-sys-mods`, not raspi-config),
  `dphys-swapfile` (no swap on SD), `triggerhappy` (GPIO hotkeys), `modemmanager`
  (cellular). Then `apt-mark auto python3…` + `autoremove --purge` drops Python
  **only if nothing else needs it**, so the image can't be left unbootable.
- **Disables/masks** boot-slowing or background services: `NetworkManager-wait-online`
  (the big one — the daemon doesn't wait for connectivity), and the `apt-daily*`
  and `man-db` timers. Left enabled on purpose: `systemd-timesyncd` (no RTC),
  `avahi-daemon` (`router.local`), `fstrim.timer`, and Bluetooth.
- **Caps the journal** at 50 MB (`journald.conf.d/00-portus.conf`) so logs can't
  fill the card over months of uptime.
- **Quiets boot**: appends `quiet loglevel=3` to `cmdline.txt`, and
  `disable_splash=1 boot_delay=0` to `config.txt`.

---

## 6. The systemd unit (`deploy/portus.service`)

| Field | Value | Meaning |
|---|---|---|
| `After` / `Wants` | `NetworkManager.service` | start after NM (we use its D-Bus and its reading of `unmanaged.conf`) |
| `ExecStart` | `/usr/local/bin/portus` | the daemon |
| `Restart` / `RestartSec` | `always` / `2` | crash-only: systemd restarts it; `Reconcile` re-applies the AP on each start |
| `Environment` | `PORTUS_DATA_FILE_PATH=/var/lib/portus/data.json` | where the config document lives |
| `StateDirectory` | `portus` | creates `/var/lib/portus` (0700, root) at start |
| (runs as root) | — | it writes `/etc/hostapd`, `/etc/dnsmasq.d`, calls `systemctl`, sets IPs and the admin password |

Hardening (`ProtectSystem=strict` + `ReadWritePaths`, `MountFlags=shared` for USB
drives) is intentionally deferred until v1.0 is validated on hardware.

---

## 7. What happens on first boot

1. systemd starts `NetworkManager`, `tailscaled`, and `portus`.
2. The daemon loads (or creates) `/var/lib/portus/data.json`. On a fresh
   image `SetupComplete=false`.
3. `EnsureWirelessEnabled` turns NM's wifi radio on; `Reconcile` **skips** the AP
   (nothing configured yet) and the server listens on `:8080`.
4. Because there's no AP yet, initial setup is done over **ethernet**: browse to
   `http://<pi-ip>:8080`, complete the wizard (admin password, AP SSID/pass,
   interface roles, country). The daemon then:
   - stores the config (only the scrypt **hash** of the password),
   - sets the `admin` user's system password to match,
   - renders `hostapd.conf` / `dnsmasq.conf` / NM `unmanaged.conf` and brings the
     AP up.
5. On every subsequent boot, `Reconcile` re-applies the AP from the stored
   config — no interaction needed.

---

## 8. Output & flashing

pi-gen writes the image to `/pi-gen/deploy` inside the container, which we mount
to `./output` on the host:

```
output/
  image_<date>-portus.img
  image_<date>-portus.img.xz
```

Flash the `.img` (or `.img.xz`) with Raspberry Pi Imager or `dd` to an SD card.
Re-running the build reproduces an equivalent image; per-device state (config,
passwords, AP creds) is created at first-boot setup, not baked in.
