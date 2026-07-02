import { useEffect, useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { StatusPill } from "../components/ui/Status";
import { IconBroadcast } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { DataRow, Note, Page, PageHeader } from "./common";

// The Hotspot page: shows the broadcast config, lets you (re)start/stop the AP,
// and reassign which interface is the AP vs the upstream uplink.
export function Hotspot() {
  const toast = useToast();
  const { data: sys, refresh } = usePolling(api.status, 0);
  const [apBusy, setApBusy] = useState<"start" | "stop" | null>(null);

  // Local editable copy of the interface roles.
  const [apIface, setApIface] = useState("");
  const [upstreamIface, setUpstreamIface] = useState("");
  const [savingRoles, setSavingRoles] = useState(false);

  useEffect(() => {
    if (sys) {
      setApIface(sys.ap.iface);
      setUpstreamIface(sys.upstream.iface);
    }
  }, [sys]);

  const ifaces = sys?.interfaces ?? [];
  const rolesDirty = sys ? apIface !== sys.ap.iface || upstreamIface !== sys.upstream.iface : false;
  const running = sys?.ap.running ?? false;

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
          title={sys?.ap.ssid || "Hotspot"}
          subtitle="Access point configuration."
          action={
            <StatusPill tone={running ? "good" : "muted"} pulse={running}>
              {sys ? (running ? "Broadcasting" : "Stopped") : "…"}
            </StatusPill>
          }
        />
        <div className="divide-y divide-hairline">
          <DataRow label="Network name" value={sys?.ap.ssid || "…"} />
          <DataRow label={running ? "Broadcasting on" : "Configured on"} value={sys?.ap.iface || "…"} mono />
          <DataRow label="Country" value={sys?.ap.country || "…"} />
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

      <Card>
        <CardHeader title="Interface roles" subtitle="Which radio broadcasts, and which reaches upstream." />
        <div className="grid gap-4 sm:grid-cols-2">
          <RoleSelect
            label="Access point"
            value={apIface}
            onChange={setApIface}
            options={ifaces.map((i) => ({ value: i.name, label: i.name + (i.ap_capable ? "" : " (no AP)") }))}
          />
          <RoleSelect
            label="Upstream (Wi-Fi uplink)"
            value={upstreamIface}
            onChange={setUpstreamIface}
            options={[{ value: "", label: "Ethernet / none" }, ...ifaces.filter((i) => i.name !== apIface).map((i) => ({ value: i.name, label: i.name }))]}
          />
        </div>
        {ifaces.length === 0 && <Note>No wireless interfaces were detected.</Note>}
        <div className="mt-5">
          <Button onClick={saveRoles} loading={savingRoles} disabled={!rolesDirty}>
            Save roles
          </Button>
        </div>
      </Card>
    </Page>
  );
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
