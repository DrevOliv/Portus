import { useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { ConfirmDialog } from "../components/ui/ConfirmDialog";
import { Toggle } from "../components/ui/Toggle";
import { Spinner } from "../components/ui/Spinner";
import { StatusDot, StatusPill } from "../components/ui/Status";
import { WifiJoinList } from "../components/WifiJoinList";
import { IconGlobe, IconRefresh, IconWifi } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import type { SavedConnection, WifiCredentials } from "../lib/types";
import { usePolling } from "../hooks/usePolling";
import { CaptivePortalNote, DataRow, Note, Page, PageHeader, uplinkHealth } from "./common";

// The Internet page: the detailed uplink view — which link owns the default
// route, every candidate link's live state, and (when a Wi-Fi uplink exists)
// an auto-refreshing scan + one-tap join. The Overview is the quick version;
// this is the full picture.
export function Internet() {
  const { data: up, refresh: refreshUplink, refreshing } = usePolling(api.network.status, 8000);
  const { data: link, refresh: refreshLink } = usePolling(api.wifi.status, 10000);
  const wifiConfigured = link?.configured ?? false;
  const active = up?.active ?? "none";
  const health = uplinkHealth(up);

  return (
    <Page>
      <PageHeader title="Internet" subtitle="Which link the router uses to reach the world." onRefresh={refreshUplink} refreshing={refreshing} />

      <Card>
        <CardHeader
          icon={<IconGlobe />}
          title="Active uplink"
          subtitle={active === "none" ? "No route to the internet" : `Routing through ${up?.iface || "—"}`}
          action={
            <StatusPill tone={health.tone} pulse={health.online}>
              {active === "none"
                ? "Offline"
                : `${active === "ethernet" ? "Ethernet" : "Wi-Fi"}${up?.internet ? "" : " · no internet"}`}
            </StatusPill>
          }
        />
        <div className="divide-y divide-hairline">
          <DataRow label="Internet access" value={health.label} />
          <DataRow label="IP address" value={up?.ipv4 || "—"} mono />
          <DataRow label="Gateway" value={up?.gateway || "—"} mono />
        </div>
        {active !== "none" && up?.captive_portal ? (
          <CaptivePortalNote />
        ) : active !== "none" && !up?.internet ? (
          <Note tone="bad">
            Connected to a network, but the internet isn't reachable. Check the upstream connection (the modem/router this
            Pi connects to may be offline).
          </Note>
        ) : null}
      </Card>

      {up && up.links.length > 0 && (
        <Card>
          <CardHeader title="Links" subtitle="Ethernet is preferred; Wi-Fi takes over when it's the only one up." />
          <div className="grid gap-2">
            {up.links.map((l) => (
              <div
                key={l.iface}
                className={
                  "flex items-center gap-3 rounded-xl border px-4 py-3 " +
                  (l.primary ? "border-accent/40 bg-accent/10" : "border-hairline bg-surface-2")
                }
              >
                {l.type === "ethernet" ? <IconGlobe className="size-5 text-muted" /> : <IconWifi className="size-5 text-muted" />}
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium text-fg">
                    <span className="font-mono">{l.iface}</span>
                    {l.type === "wifi" && l.ssid ? ` · ${l.ssid}` : ""}
                  </p>
                  <p className="text-xs text-faint">
                    {l.ipv4 || "no address"} · {l.state}
                    {l.type === "ethernet" && !l.carrier ? " · no cable" : ""}
                  </p>
                </div>
                {l.primary ? (
                  <StatusPill tone="good">In use</StatusPill>
                ) : (
                  <StatusDot tone={l.state === "connected" ? "good" : l.carrier ? "warn" : "muted"} />
                )}
              </div>
            ))}
          </div>
        </Card>
      )}

      {wifiConfigured ? (
        <NearbyNetworks connectedSSID={link?.connected ? link.ssid : ""} onChanged={() => { refreshUplink(); refreshLink(); }} />
      ) : (
        <Card>
          <CardHeader icon={<IconWifi />} title="Wi-Fi uplink not configured" subtitle="This router currently uses Ethernet for internet." />
          <Note>
            To join a Wi-Fi network as the uplink, assign a Wi-Fi interface to the “upstream” role on the Hotspot page.
          </Note>
        </Card>
      )}

      <SavedNetworks />
    </Page>
  );
}

// SavedNetworks lists the Wi-Fi profiles the router remembers, and lets you flip
// auto-join or forget each one. Hidden entirely when there are none.
function SavedNetworks() {
  const toast = useToast();
  const { data: saved, refresh } = usePolling(api.wifi.connections, 0);
  const [confirm, setConfirm] = useState<SavedConnection | null>(null);
  const [busy, setBusy] = useState<string | null>(null); // "<uuid>:forget" | "<uuid>:auto"

  const list = saved ?? [];
  if (list.length === 0) return null;

  async function forget(c: SavedConnection) {
    setBusy(`${c.uuid}:forget`);
    try {
      await api.wifi.forget(c.uuid);
      toast.success(`Forgot ${c.ssid || c.name}`);
      setConfirm(null);
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not forget the network");
    } finally {
      setBusy(null);
    }
  }

  async function setAuto(c: SavedConnection, enabled: boolean) {
    setBusy(`${c.uuid}:auto`);
    try {
      await api.wifi.setAutoconnect(c.uuid, enabled);
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not update the network");
    } finally {
      setBusy(null);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconWifi />} title="Saved networks" subtitle="Networks this router remembers and can auto-join." />
      <div className="grid gap-2">
        {list.map((c) => (
          <div key={c.uuid} className="flex flex-wrap items-center gap-x-4 gap-y-3 rounded-xl border border-hairline bg-surface-2 px-4 py-3">
            <div className="min-w-0 flex-1">
              <p className="flex items-center gap-2 truncate text-sm font-medium text-fg">
                {c.ssid || c.name}
                {c.active && <StatusPill tone="good">In use</StatusPill>}
              </p>
              <p className="truncate text-xs text-faint">{c.security}</p>
            </div>
            <label className="flex items-center gap-2 text-xs text-muted">
              Auto-join
              <Toggle
                checked={c.autoconnect}
                loading={busy === `${c.uuid}:auto`}
                onChange={(v) => setAuto(c, v)}
                label={`Auto-join ${c.ssid || c.name}`}
              />
            </label>
            <Button variant="ghost" onClick={() => setConfirm(c)} loading={busy === `${c.uuid}:forget`}>
              Forget
            </Button>
          </div>
        ))}
      </div>

      <ConfirmDialog
        open={!!confirm}
        danger
        title="Forget this network?"
        message={
          confirm
            ? `The router will no longer auto-join “${confirm.ssid || confirm.name}.” You can add it again by connecting.`
            : ""
        }
        confirmLabel="Forget"
        loading={busy?.endsWith(":forget") ?? false}
        onConfirm={() => confirm && forget(confirm)}
        onCancel={() => setConfirm(null)}
      />
    </Card>
  );
}

// NearbyNetworks auto-refreshes the scan on a timer (like the Overview panel),
// so the list stays current without the user tapping "Scan". It only mounts
// once a Wi-Fi uplink exists, so it never scans on an Ethernet-only device.
function NearbyNetworks({ connectedSSID, onChanged }: { connectedSSID: string; onChanged: () => void }) {
  const toast = useToast();
  const { data: networks, refresh, refreshing, loading } = usePolling(api.wifi.scan, 15000);
  const [connectingSSID, setConnectingSSID] = useState<string | null>(null);
  const [disconnecting, setDisconnecting] = useState(false);

  async function connect(ssid: string, creds: WifiCredentials) {
    setConnectingSSID(ssid);
    try {
      await api.wifi.connect({ ssid, ...creds });
      toast.success(`Connected to ${ssid}`);
      onChanged();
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
      onChanged();
      void refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Disconnect failed");
    } finally {
      setDisconnecting(false);
    }
  }

  return (
    <Card>
      <CardHeader
        icon={<IconWifi />}
        title="Nearby networks"
        subtitle="Scans automatically. Tap a network to join it as your uplink."
        action={
          <button
            onClick={refresh}
            aria-label="Rescan"
            className="no-tap-highlight grid size-9 place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg"
          >
            <IconRefresh className={"size-4 " + (refreshing ? "animate-spin" : "")} />
          </button>
        }
      />

      {loading && networks === null ? (
        <div className="flex items-center gap-3 py-6 text-muted">
          <Spinner className="size-5" /> Scanning the airwaves…
        </div>
      ) : networks && networks.length === 0 ? (
        <Note>No networks in range.</Note>
      ) : (
        <WifiJoinList
          networks={networks ?? []}
          connectedSSID={connectedSSID}
          connectingSSID={connectingSSID}
          disconnecting={disconnecting}
          onConnect={(ssid, creds) => connect(ssid, creds)}
          onDisconnect={disconnect}
        />
      )}
    </Card>
  );
}
