import { useState } from "react";
import { Link } from "react-router-dom";
import { motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Toggle } from "../components/ui/Toggle";
import { Spinner } from "../components/ui/Spinner";
import { StatusDot, StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { WifiJoinList } from "../components/WifiJoinList";
import { IconBroadcast, IconGlobe, IconRefresh, IconShield, IconShieldBlock, IconWifi } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { useUpdates } from "../components/UpdatesProvider";
import { rise } from "../lib/motion";
import { api } from "../lib/api";
import type { WifiCredentials, WifiLinkStatus } from "../lib/types";
import { usePolling } from "../hooks/usePolling";
import { CaptivePortalNote, Page, PageHeader, uplinkHealth } from "./common";

// The home screen is a live control panel: see the active uplink, join Wi-Fi
// from an auto-refreshing list, and flip Tailscale / the hotspot — all without
// leaving the page. Deep configuration lives on the sidebar pages.
export function Overview() {
  return (
    <Page>
      <PageHeader title="Control panel" subtitle="Connect, toggle, and see everything live." />
      <UpdateBanner />
      <UplinkPanel />
      <WifiPanel />
      <div className="grid gap-5 sm:grid-cols-2">
        <TailscalePanel />
        <HotspotPanel />
        <AdblockPanel />
      </div>
    </Page>
  );
}

/* ---------------------------- Update banner ---------------------------- */

// A slim, low-key nudge on the homepage when an update is available — the
// persistent indicator is the dot on the Settings icon; this is the discovery
// hint. Hidden when there's nothing to update.
function UpdateBanner() {
  const { hasUpdate, availability } = useUpdates();
  if (!hasUpdate || !availability) return null;

  const appAvail = availability.app.available;
  const sys = availability.system_count;
  const label =
    appAvail && sys > 0
      ? "App and system updates available"
      : appAvail
        ? `App update available${availability.app.latest ? ` — v${availability.app.latest}` : ""}`
        : `${sys} system update${sys === 1 ? "" : "s"} available`;

  return (
    <motion.div variants={rise}>
      <Link
        to="/settings"
        className="no-tap-highlight flex items-center gap-3 rounded-2xl border border-accent/30 bg-accent/10 px-4 py-3 text-sm transition-colors hover:bg-accent/15"
      >
        <span className="size-2 shrink-0 animate-pulse rounded-full bg-accent" />
        <span className="flex-1 font-medium text-fg">{label}</span>
        <span className="text-xs text-muted">Update in Settings →</span>
      </Link>
    </motion.div>
  );
}

/* ------------------------------- Uplink ------------------------------- */

function UplinkPanel() {
  const { data: up, refresh, refreshing } = usePolling(api.network.status, 8000);
  const active = up?.active ?? "none";
  const health = uplinkHealth(up);

  const headline =
    active === "ethernet" ? "Ethernet" : active === "wifi" ? up?.ssid || "Wi-Fi" : "Offline";

  // Subtitle spells out the tri-state: reachable, linked-but-no-internet, or down.
  const subtitle = up
    ? active === "none"
      ? "No uplink"
      : up.internet
        ? `${up.ipv4 || "—"} · via ${up.gateway || "—"}`
        : "Connected, but no internet"
    : "…";

  return (
    <motion.div variants={rise}>
      <Card className="relative overflow-hidden">
        <div className="pointer-events-none absolute -right-16 -top-20 size-56 rounded-full bg-accent/10 blur-3xl" />
        <CardHeader
          icon={<IconGlobe />}
          title="Internet"
          subtitle={subtitle}
          action={
            <div className="flex items-center gap-2">
              <StatusPill tone={health.tone} pulse={health.online}>
                {health.label}
              </StatusPill>
              <RefreshButton onClick={refresh} spinning={refreshing} />
            </div>
          }
        />
        <p className="relative text-2xl font-semibold tracking-tight text-fg">{headline}</p>

        {up && up.links.length > 0 && (
          <div className="mt-4 flex flex-wrap gap-2">
            {up.links.map((l) => (
              <span
                key={l.iface}
                className={
                  "inline-flex items-center gap-2 rounded-full border px-3 py-1.5 text-xs " +
                  (l.primary ? "border-accent/40 bg-accent/10 text-fg" : "border-hairline bg-surface-2 text-muted")
                }
              >
                {l.type === "ethernet" ? <IconGlobe className="size-3.5" /> : <IconWifi className="size-3.5" />}
                <span className="font-mono">{l.iface}</span>
                {l.type === "wifi" && l.ssid ? `· ${l.ssid}` : ""}
                <StatusDot tone={l.primary ? "good" : l.state === "connected" ? "good" : "muted"} />
              </span>
            ))}
          </div>
        )}

        {up?.captive_portal && (
          <div className="mt-4">
            <CaptivePortalNote />
          </div>
        )}
      </Card>
    </motion.div>
  );
}

/* -------------------------------- Wi-Fi -------------------------------- */

function WifiPanel() {
  const { data: link, refresh: refreshLink } = usePolling(api.wifi.status, 12000);

  return (
    <motion.div variants={rise}>
      <Card>
        <CardHeader
          icon={<IconWifi />}
          title="Wi-Fi"
          subtitle={
            link?.connected ? `Connected to ${link.ssid}` : link?.configured ? "Not connected" : "Uplink is Ethernet"
          }
          action={
            <Link to="/wifi" className="text-xs text-muted transition-colors hover:text-fg">
              Details →
            </Link>
          }
        />
        {link && !link.configured ? (
          <p className="rounded-xl border border-hairline bg-surface-2/50 px-4 py-3 text-sm text-muted">
            This router uses Ethernet for internet. Assign a Wi-Fi interface as the upstream on the{" "}
            <Link to="/hotspot" className="text-accent hover:underline">
              Hotspot
            </Link>{" "}
            page to join networks here.
          </p>
        ) : (
          <WifiScanner link={link} onConnected={refreshLink} />
        )}
      </Card>
    </motion.div>
  );
}

// WifiScanner auto-refreshes the network list (quietly) and offers one-tap join.
// It only mounts once we know a Wi-Fi uplink exists, so it never scans on an
// Ethernet-only device.
function WifiScanner({ link, onConnected }: { link: WifiLinkStatus | null; onConnected: () => void }) {
  const toast = useToast();
  const { data: networks, refresh, refreshing, loading } = usePolling(api.wifi.scan, 15000);
  const [connectingSSID, setConnectingSSID] = useState<string | null>(null);
  const [disconnecting, setDisconnecting] = useState(false);

  async function connect(ssid: string, creds: WifiCredentials) {
    setConnectingSSID(ssid);
    try {
      await api.wifi.connect({ ssid, ...creds });
      toast.success(`Connected to ${ssid}`);
      onConnected();
      void refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Connect failed");
    } finally {
      setConnectingSSID(null);
    }
  }

  async function disconnect() {
    setDisconnecting(true);
    try {
      await api.wifi.disconnect();
      toast.success("Disconnected");
      onConnected();
      void refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Disconnect failed");
    } finally {
      setDisconnecting(false);
    }
  }

  return (
    <div>
      <div className="mb-2 flex items-center justify-end">
        <RefreshButton onClick={refresh} spinning={refreshing} small />
      </div>

      {loading && networks === null ? (
        <div className="flex items-center gap-3 py-6 text-muted">
          <Spinner className="size-5" /> Scanning…
        </div>
      ) : networks && networks.length === 0 ? (
        <p className="py-4 text-sm text-faint">No networks in range.</p>
      ) : (
        <WifiJoinList
          networks={networks ?? []}
          connectedSSID={link?.connected ? link.ssid : ""}
          connectingSSID={connectingSSID}
          disconnecting={disconnecting}
          onConnect={(ssid, creds) => connect(ssid, creds)}
          onDisconnect={disconnect}
        />
      )}
    </div>
  );
}

/* ------------------------------ Tailscale ------------------------------ */

function TailscalePanel() {
  const toast = useToast();
  const { data: ts, error, refresh } = usePolling(api.tailscale.status, 8000);
  const [busy, setBusy] = useState(false);

  const needsLogin = ts?.backend_state === "NeedsLogin";
  const running = ts?.backend_state === "Running";
  // "Running" is the reliable connected signal (Self.Online is often false).
  // When Tailscale needs a login or we can't read its state, we don't try to
  // handle it inline — we point the user at the Tailscale page, where the full
  // sign-in flow lives. (Only treat an error as a problem if we're not running,
  // so a transient status poll blip doesn't hide the toggle.)
  const needsSetup = needsLogin || (!!error && !running);
  const tone: Tone = running ? "good" : needsLogin ? "warn" : error ? "bad" : "muted";

  async function toggle(v: boolean) {
    setBusy(true);
    try {
      await (v ? api.tailscale.up() : api.tailscale.down());
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <motion.div variants={rise} className="h-full">
      <Card className="flex h-full flex-col">
        <CardHeader
          icon={<IconShield />}
          title="Tailscale"
          subtitle={ts?.self || "Private network"}
          action={<Link to="/tailscale" className="text-xs text-muted transition-colors hover:text-fg">Details →</Link>}
        />
        <div className="mt-auto flex items-center justify-between gap-2">
          <StatusPill tone={tone} pulse={running}>
            {running ? "Connected" : needsLogin ? "Needs login" : error ? "Unreachable" : ts ? ts.backend_state : "…"}
          </StatusPill>
          {needsSetup ? (
            <Link
              to="/tailscale"
              className="no-tap-highlight inline-flex h-11 items-center gap-1.5 rounded-full bg-fg px-5 text-sm font-medium text-ink transition-colors hover:bg-white"
            >
              {needsLogin ? "Set up →" : "Open settings →"}
            </Link>
          ) : (
            <Toggle checked={running} loading={busy} onChange={toggle} label="Tailscale" />
          )}
        </div>
      </Card>
    </motion.div>
  );
}

/* ------------------------------- Hotspot ------------------------------- */

function HotspotPanel() {
  const toast = useToast();
  const { data: hs, refresh } = usePolling(api.hotspot.status, 8000);
  const [busy, setBusy] = useState(false);

  async function toggle(v: boolean) {
    setBusy(true);
    try {
      await (v ? api.wifi.apStart() : api.wifi.apStop());
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <motion.div variants={rise} className="h-full">
      <Card className="flex h-full flex-col">
        <CardHeader
          icon={<IconBroadcast />}
          title="Hotspot"
          subtitle={hs ? `${hs.ssid} · ${hs.clients} device${hs.clients === 1 ? "" : "s"}` : "…"}
          action={<Link to="/hotspot" className="text-xs text-muted transition-colors hover:text-fg">Details →</Link>}
        />
        <div className="mt-auto flex items-center justify-between">
          <StatusPill tone={hs?.running ? "good" : "muted"} pulse={hs?.running}>
            {hs ? (hs.running ? "Broadcasting" : "Stopped") : "…"}
          </StatusPill>
          <Toggle checked={hs?.running ?? false} loading={busy} onChange={toggle} label="Hotspot" />
        </div>
      </Card>
    </motion.div>
  );
}

/* ------------------------------ Ad blocking ---------------------------- */

function AdblockPanel() {
  const toast = useToast();
  const { data, refresh } = usePolling(api.wifi.adblock, 0);
  const [busy, setBusy] = useState(false);
  const enabled = data?.enabled ?? false;

  // Enabling downloads a blocklist and reloads dnsmasq, so this can take a few
  // seconds — the Toggle spins until the server confirms the new state.
  async function toggle(v: boolean) {
    setBusy(true);
    try {
      await api.wifi.setAdblock(v);
      toast.success(v ? "Ad blocking on" : "Ad blocking off");
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <motion.div variants={rise} className="h-full">
      <Card className="flex h-full flex-col">
        <CardHeader
          icon={<IconShieldBlock />}
          title="Ad blocking"
          subtitle="Ads & trackers, network-wide"
          action={<Link to="/hotspot" className="text-xs text-muted transition-colors hover:text-fg">Details →</Link>}
        />
        <div className="mt-auto flex items-center justify-between">
          <StatusPill tone={enabled ? "good" : "muted"}>
            {data ? (enabled ? "On" : "Off") : "…"}
          </StatusPill>
          <Toggle checked={enabled} loading={busy} onChange={toggle} label="Ad blocking" />
        </div>
      </Card>
    </motion.div>
  );
}

/* ------------------------------- shared -------------------------------- */

function RefreshButton({ onClick, spinning, small }: { onClick: () => void; spinning?: boolean; small?: boolean }) {
  return (
    <button
      onClick={onClick}
      aria-label="Refresh"
      className={
        "no-tap-highlight grid place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg " +
        (small ? "size-8" : "size-9")
      }
    >
      <IconRefresh className={(small ? "size-4 " : "size-5 ") + (spinning ? "animate-spin" : "")} />
    </button>
  );
}
