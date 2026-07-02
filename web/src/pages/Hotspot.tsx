import { useEffect, useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { StatusPill } from "../components/ui/Status";
import { IconBroadcast } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { DataRow, Note, Page, PageHeader } from "./common";

// The Hotspot page: broadcast config + start/stop, the connected devices (live
// from hostapd), and interface-role assignment.
export function Hotspot() {
  const toast = useToast();
  const { data: hs, refresh } = usePolling(api.hotspot.status, 8000);
  const { data: link } = usePolling(api.wifi.status, 0);
  const { data: ifaces } = usePolling(api.wifi.interfaces, 0);
  const [apBusy, setApBusy] = useState<"start" | "stop" | null>(null);
  const running = hs?.running ?? false;

  // Local editable copy of the interface roles, seeded once status arrives.
  const [apIface, setApIface] = useState("");
  const [upstreamIface, setUpstreamIface] = useState("");
  const [savingRoles, setSavingRoles] = useState(false);

  useEffect(() => {
    if (hs) setApIface(hs.iface);
  }, [hs]);
  useEffect(() => {
    if (link) setUpstreamIface(link.configured ? link.iface : "");
  }, [link]);

  const ifaceList = ifaces ?? [];
  const currentUpstream = link?.configured ? link.iface : "";
  const rolesDirty = hs != null && (apIface !== hs.iface || upstreamIface !== currentUpstream);

  async function apAction(action: "start" | "stop") {
    setApBusy(action);
    try {
      await (action === "start" ? api.wifi.apStart() : api.wifi.apStop());
      toast.success(action === "start" ? "Hotspot started" : "Hotspot stopped");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setApBusy(null);
      refresh();
    }
  }

  async function saveRoles() {
    if (apIface && apIface === upstreamIface) {
      toast.error("AP and upstream must be different interfaces.");
      return;
    }
    setSavingRoles(true);
    try {
      await api.wifi.setRoles(apIface, upstreamIface);
      toast.success("Interface roles updated");
      refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Failed to update roles");
    } finally {
      setSavingRoles(false);
    }
  }

  return (
    <Page>
      <PageHeader title="Hotspot" subtitle="The Wi-Fi network your devices connect to." onRefresh={refresh} />

      <Card>
        <CardHeader
          icon={<IconBroadcast />}
          title={hs?.ssid || "Hotspot"}
          subtitle="Access point configuration."
          action={
            <StatusPill tone={running ? "good" : "muted"} pulse={running}>
              {hs ? (running ? "Broadcasting" : "Stopped") : "…"}
            </StatusPill>
          }
        />
        <div className="divide-y divide-hairline">
          <DataRow label="Network name" value={hs?.ssid || "…"} />
          <DataRow label={running ? "Broadcasting on" : "Configured on"} value={hs?.iface || "…"} mono />
          <DataRow label="Country" value={hs?.country || "…"} />
          <DataRow label="Connected devices" value={hs ? String(hs.clients) : "…"} />
        </div>
        <div className="mt-5 flex gap-3">
          <Button onClick={() => apAction("start")} loading={apBusy === "start"} disabled={apBusy === "stop"}>
            {running ? "Restart hotspot" : "Start hotspot"}
          </Button>
          <Button variant="danger" onClick={() => apAction("stop")} loading={apBusy === "stop"} disabled={apBusy === "start" || !running}>
            Stop
          </Button>
        </div>
      </Card>

      <DevicesCard />

      <Card>
        <CardHeader title="Interface roles" subtitle="Which radio broadcasts, and which reaches upstream." />
        <div className="grid gap-4 sm:grid-cols-2">
          <RoleSelect
            label="Access point"
            value={apIface}
            onChange={setApIface}
            options={ifaceList.map((i) => ({ value: i.name, label: i.name + (i.ap_capable ? "" : " (no AP)") }))}
          />
          <RoleSelect
            label="Upstream (Wi-Fi uplink)"
            value={upstreamIface}
            onChange={setUpstreamIface}
            options={[{ value: "", label: "Ethernet / none" }, ...ifaceList.filter((i) => i.name !== apIface).map((i) => ({ value: i.name, label: i.name }))]}
          />
        </div>
        {ifaceList.length === 0 && <Note>No wireless interfaces were detected.</Note>}
        <div className="mt-5">
          <Button onClick={saveRoles} loading={savingRoles} disabled={!rolesDirty}>
            Save roles
          </Button>
        </div>
      </Card>
    </Page>
  );
}

// DevicesCard lists the devices currently associated with the AP (live from
// hostapd), enriched with the IP/hostname from DHCP.
function DevicesCard() {
  const { data: devices } = usePolling(api.devices, 8000);
  return (
    <Card>
      <CardHeader title="Connected devices" subtitle="Live from the access point." />
      {devices == null ? (
        <Note>Loading…</Note>
      ) : devices.length === 0 ? (
        <Note>No devices connected right now.</Note>
      ) : (
        <div className="grid gap-2">
          {devices.map((d) => (
            <div key={d.mac} className="flex items-center gap-3 rounded-xl border border-hairline bg-surface-2 px-4 py-3">
              <div className="min-w-0 flex-1">
                <p className="truncate text-sm font-medium text-fg">{d.hostname || d.ip || d.mac}</p>
                <p className="truncate text-xs text-faint">
                  {d.ip || "—"} · <span className="font-mono">{d.mac}</span>
                </p>
              </div>
              <div className="text-right text-xs text-muted">
                {d.signal !== 0 && <p>{d.signal} dBm</p>}
                <p className="text-faint">{formatDuration(d.connected_seconds)}</p>
              </div>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}

function formatDuration(secs: number): string {
  if (secs <= 0) return "just now";
  const h = Math.floor(secs / 3600);
  const m = Math.floor((secs % 3600) / 60);
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m`;
  return `${secs}s`;
}

function RoleSelect({
  label,
  value,
  onChange,
  options,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
}) {
  return (
    <div>
      <span className="mb-1.5 block text-sm font-medium text-muted">{label}</span>
      <select
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="h-12 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
      >
        {options.map((o) => (
          <option key={o.value || "none"} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    </div>
  );
}
