# Building the portable-router image

Everything is automated in one Docker image (`Dockerfile`): it compiles the
arm64 daemon and then builds the flashable Raspberry Pi OS image with pi-gen —
including cloning pi-gen itself. You don't need Go or pi-gen installed, just
Docker.

## Build the builder image
Run from the **repo root** (the build context must be the repo root):

```bash
docker build -f deploy/pi-gen/Dockerfile -t portable-router-image .
```

This compiles the daemon (Go stage) and prepares the pi-gen environment with our
custom stage, config, unit, and binary baked in.

## Run it to produce the .img
pi-gen needs loop devices and mounts, so run **privileged**, and mount a folder
to receive the image:

```bash
mkdir -p output
docker run --rm --privileged -v "$PWD/output:/pi-gen/deploy" portable-router-image
```

The build takes a while (it debootstraps a full OS). When it finishes, the
flashable `.img` (and `.img.xz`) are in `./output/`. Flash with Raspberry Pi
Imager or `dd`.

## First boot (ethernet-only for now)
There is no AP until the device is configured, so do initial setup over
**ethernet**: plug the Pi in, find its IP, open `http://<ip>:8080`, and complete
the wizard. The AP comes up afterwards. (A default "setup AP" for wireless
first-boot config is a planned enhancement.)

## What the image contains
- packages: `hostapd dnsmasq network-manager iw iptables rfkill` + `tailscale`
- `/usr/local/bin/portable-router` + its systemd unit (enabled), `ip_forward=1`
- hostapd unmasked; hostapd/dnsmasq autostart disabled (the daemon drives them)
- `NetworkManager`, `tailscaled`, and `portable-router` enabled at boot
- an `admin` user in the sudo group (from `FIRST_USER_NAME` in `config`)

## Notes
- On Apple Silicon the arm64 image builds natively (fast). On Intel it uses
  qemu via `binfmt` (slower).
- To change the tailscale channel, admin username, hostname, etc., edit `config`
  and the stage scripts, then rebuild.
- `make stage` is **not** needed for this Docker path — it only stages a locally
  built binary for the manual `scp` deploy (`prepare-pi.sh`).
