import { useState } from "react";
import { Link } from "react-router-dom";
import { motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { Toggle } from "../components/ui/Toggle";
import { Spinner } from "../components/ui/Spinner";
import { StatusDot, StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { WifiJoinList } from "../components/WifiJoinList";
import { IconBroadcast, IconGlobe, IconRefresh, IconShield, IconWifi } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { rise } from "../lib/motion";
import { api } from "../lib/api";
import type { WifiLinkStatus } from "../lib/types";
import { usePolling } from "../hooks/usePolling";
import { Page, PageHeader } from "./common";

// The home screen is a live control panel: see the active uplink, join Wi-Fi
// from an auto-refreshing list, and flip Tailscale / the hotspot — all without
// leaving the page. Deep configuration lives on the sidebar pages.
export function Overview() {
  return (
    <Page>
      <PageHeader title="Control panel" subtitle="Connect, toggle, and see everything live." />
      <UplinkPanel />
      <WifiPanel />
      <div className="grid gap-5 sm:grid-cols-2">
        <TailscalePanel />
        <HotspotPanel />
      </div>
    </Page>
  );
}

/* ------------------------------- Uplink ------------------------------- */

function UplinkPanel() {
  const { data: up, refresh, refreshing } = usePolling(api.network.status, 8000);
  const active = up?.active ?? "none";
  const online = active !== "none";

  const headline =
    active === "ethernet" ? "Ethernet" : active === "wifi" ? up?.ssid || "Wi-Fi" : "Offline";

  return (
    <motion.div variants={rise}>
      <Card className="relative overflow-hidden">
        <div className="pointer-events-none absolute -right-16 -top-20 size-56 rounded-full bg-accent/10 blur-3xl" />
        <CardHeader
          icon={<IconGlobe />}
          title="Internet"
          subtitle={up ? (online ? `${up.ipv4 || "—"} · via ${up.gateway || "—"}` : "No uplink") : "…"}
          action={
            <div className="flex items-center gap-2">
              <StatusPill tone={online ? "good" : "bad"} pulse={online}>
                {online ? "Online" : "Offline"}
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

  async function connect(ssid: string, password: string) {
    setConnectingSSID(ssid);
    try {
      await api.wifi.connect(ssid, password);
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
          onConnect={(ssid, password) => connect(ssid, password)}
          onDisconnect={disconnect}
        />
      )}
    </div>
  );
}

/* ------------------------------ Tailscale ------------------------------ */

function TailscalePanel() {
  const toast = useToast();
  const { data: ts, refresh } = usePolling(api.tailscale.status, 8000);
  const [busy, setBusy] = useState(false);

  const needsLogin = ts?.backend_state === "NeedsLogin";
  const running = ts?.backend_state === "Running";
  // "Running" is the reliable connected signal (Self.Online is often false).
  const tone: Tone = running ? "good" : needsLogin ? "warn" : "muted";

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

  async function login() {
    setBusy(true);
    try {
      const { auth_url } = await api.tailscale.login();
      if (auth_url) {
        window.open(auth_url, "_blank", "noopener");
        toast.show("Opened Tailscale login in a new tab.");
      }
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Login failed");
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
        <div className="mt-auto flex items-center justify-between">
          <StatusPill tone={tone} pulse={running}>
            {ts ? (running ? "Connected" : ts.backend_state) : "…"}
          </StatusPill>
          {needsLogin ? (
            <Button onClick={login} loading={busy}>Connect</Button>
          ) : (
            <Toggle checked={running} disabled={busy} onChange={toggle} label="Tailscale" />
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
          <Toggle checked={hs?.running ?? false} disabled={busy} onChange={toggle} label="Hotspot" />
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
