import { useCallback, useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { StatusDot, StatusPill } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { WifiJoinList } from "../components/WifiJoinList";
import { IconGlobe, IconRefresh, IconWifi } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api, ApiError } from "../lib/api";
import type { WifiNetwork } from "../lib/types";
import { usePolling } from "../hooks/usePolling";
import { DataRow, Note, Page, PageHeader } from "./common";

// The Internet page: the detailed uplink view — which link owns the default
// route, every candidate link's live state, and (when a Wi-Fi uplink exists)
// scan + join. The Overview is the quick version; this is the full picture.
export function Internet() {
  const toast = useToast();
  const { data: up, refresh: refreshUplink, refreshing } = usePolling(api.network.status, 8000);
  const { data: link } = usePolling(api.wifi.status, 10000);
  const wifiConfigured = link?.configured ?? false;
  const active = up?.active ?? "none";

  const [scanning, setScanning] = useState(false);
  const [networks, setNetworks] = useState<WifiNetwork[] | null>(null);
  const [scanError, setScanError] = useState<string | null>(null);
  const [connectingSSID, setConnectingSSID] = useState<string | null>(null);
  const [disconnecting, setDisconnecting] = useState(false);

  const scan = useCallback(async () => {
    setScanning(true);
    setScanError(null);
    try {
      setNetworks(await api.wifi.scan());
    } catch (e) {
      setScanError(e instanceof ApiError ? e.message : "Scan failed");
    } finally {
      setScanning(false);
    }
  }, []);

  async function connect(ssid: string, password: string) {
    setConnectingSSID(ssid);
    try {
      await api.wifi.connect(ssid, password);
      toast.success(`Connected to ${ssid}`);
      refreshUplink();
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
      refreshUplink();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Disconnect failed");
    } finally {
      setDisconnecting(false);
    }
  }

  return (
    <Page>
      <PageHeader title="Internet" subtitle="Which link the router uses to reach the world." onRefresh={refreshUplink} refreshing={refreshing} />

      <Card>
        <CardHeader
          icon={<IconGlobe />}
          title="Active uplink"
          subtitle={active === "none" ? "No route to the internet" : `Routing through ${up?.iface || "—"}`}
          action={
            <StatusPill tone={active === "none" ? "bad" : "good"} pulse={active !== "none"}>
              {active === "ethernet" ? "Ethernet" : active === "wifi" ? "Wi-Fi" : "Offline"}
            </StatusPill>
          }
        />
        <div className="divide-y divide-hairline">
          <DataRow label="IP address" value={up?.ipv4 || "—"} mono />
          <DataRow label="Gateway" value={up?.gateway || "—"} mono />
        </div>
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
        <Card>
          <CardHeader
            icon={<IconWifi />}
            title="Nearby networks"
            subtitle="Scan and join a Wi-Fi network as your uplink."
            action={
              <Button variant="secondary" onClick={scan} loading={scanning}>
                {!scanning && <IconRefresh className="size-4" />}
                Scan
              </Button>
            }
          />

          {scanError && <Note tone="bad">{scanError}</Note>}
          {networks === null && !scanning && !scanError && <Note>Tap “Scan” to look for networks in range.</Note>}
          {scanning && networks === null && (
            <div className="flex items-center gap-3 py-6 text-muted">
              <Spinner className="size-5" /> Scanning the airwaves…
            </div>
          )}

          {networks && networks.length > 0 && (
            <WifiJoinList
              networks={networks}
              connectedSSID={link?.connected ? link.ssid : ""}
              connectingSSID={connectingSSID}
              disconnecting={disconnecting}
              onConnect={(ssid, password) => connect(ssid, password)}
              onDisconnect={disconnect}
            />
          )}
        </Card>
      ) : (
        <Card>
          <CardHeader icon={<IconWifi />} title="Wi-Fi uplink not configured" subtitle="This router currently uses Ethernet for internet." />
          <Note>
            To join a Wi-Fi network as the uplink, assign a Wi-Fi interface to the “upstream” role on the Hotspot page.
          </Note>
        </Card>
      )}
    </Page>
  );
}
