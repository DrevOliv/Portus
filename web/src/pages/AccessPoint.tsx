import { useEffect, useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { Field, PasswordField } from "../components/ui/Field";
import { StatusPill } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { Toggle } from "../components/ui/Toggle";
import { IconBroadcast } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { Note, Page, PageHeader, UnsavedBadge } from "./common";

// The Access point page: everything about the Wi-Fi network the Pi broadcasts —
// edit its name/password/country, start/stop it, assign interface roles, and see
// who's connected.
export function AccessPoint() {
  return (
    <Page>
      <PageHeader title="Access point" subtitle="The Wi-Fi network your devices connect to." />
      <AccessPointCard />
      <AdblockCard />
      <InterfaceRolesCard />
      <ConnectedDevicesCard />
    </Page>
  );
}

// AdblockCard toggles DNS-level ad/tracker/malware blocking for every device on
// the hotspot. Enabling downloads a curated blocklist and reloads dnsmasq, so
// the request can take a few seconds — the Toggle shows a spinner meanwhile and
// only flips once the server confirms the new state.
function AdblockCard() {
  const toast = useToast();
  const { data, refresh } = usePolling(api.wifi.adblock, 0);
  const [busy, setBusy] = useState(false);
  const enabled = data?.enabled ?? false;

  async function toggle(next: boolean) {
    setBusy(true);
    try {
      await api.wifi.setAdblock(next);
      toast.success(next ? "Ad blocking turned on" : "Ad blocking turned off");
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not change ad blocking");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card>
      <CardHeader title="Ad & tracker blocking" subtitle="Filter ads, trackers, and malware for every connected device." />
      <div className="flex items-center justify-between gap-4">
        <p className="text-sm text-muted">
          Blocks known ad, tracking, telemetry, and malware domains at the DNS level using HaGeZi&apos;s curated
          blocklist — no setup needed on the devices themselves. The list refreshes automatically with updates.
        </p>
        {!data ? (
          <Spinner className="size-5" />
        ) : (
          <Toggle checked={enabled} onChange={toggle} loading={busy} label="Ad blocking" />
        )}
      </div>
    </Card>
  );
}

function AccessPointCard() {
  const toast = useToast();
  const { data: cfg, refresh } = usePolling(api.wifi.apConfig, 0);
  const { data: hs, refresh: refreshHs } = usePolling(api.hotspot.status, 8000);
  const running = hs?.running ?? false;

  const [ssid, setSsid] = useState("");
  const [password, setPassword] = useState("");
  const [country, setCountry] = useState("");
  const [seeded, setSeeded] = useState(false);
  const [saving, setSaving] = useState(false);
  const [apBusy, setApBusy] = useState<"start" | "stop" | null>(null);

  useEffect(() => {
    if (!cfg || seeded) return;
    setSsid(cfg.ssid);
    setPassword(cfg.password);
    setCountry(cfg.country);
    setSeeded(true);
  }, [cfg, seeded]);

  const dirty =
    !!cfg && (ssid.trim() !== cfg.ssid || password !== cfg.password || country.trim().toUpperCase() !== cfg.country);

  async function save() {
    setSaving(true);
    try {
      await api.wifi.setApConfig({ ssid: ssid.trim(), password, country: country.trim().toUpperCase() });
      toast.success("Access point updated");
      await refresh();
      await refreshHs();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not save the access point");
    } finally {
      setSaving(false);
    }
  }

  async function apAction(action: "start" | "stop") {
    setApBusy(action);
    try {
      await (action === "start" ? api.wifi.apStart() : api.wifi.apStop());
      toast.success(action === "start" ? "Hotspot started" : "Hotspot stopped");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setApBusy(null);
      refreshHs();
    }
  }

  return (
    <Card>
      <CardHeader
        icon={<IconBroadcast />}
        title={cfg?.ssid || "Hotspot"}
        subtitle="Broadcast name, password, and country."
        action={
          <StatusPill tone={running ? "good" : "muted"} pulse={running}>
            {hs ? (running ? "Broadcasting" : "Stopped") : "…"}
          </StatusPill>
        }
      />
      {!cfg ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : (
        <div className="grid gap-3">
          <Field label="Network name (SSID)" value={ssid} onChange={(e) => setSsid(e.target.value)} />
          <PasswordField label="Wi-Fi password" placeholder="At least 8 characters" value={password} onChange={(e) => setPassword(e.target.value)} />
          <Field
            label="Country code"
            placeholder="US"
            maxLength={2}
            hint="Two-letter regulatory domain — sets the legal Wi-Fi channels/power."
            value={country}
            onChange={(e) => setCountry(e.target.value.toUpperCase())}
            className="sm:w-40"
          />
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex gap-2">
              <Button variant="secondary" onClick={() => apAction("start")} loading={apBusy === "start"} disabled={apBusy === "stop"}>
                {running ? "Restart" : "Start"}
              </Button>
              <Button variant="ghost" onClick={() => apAction("stop")} loading={apBusy === "stop"} disabled={apBusy === "start" || !running}>
                Stop
              </Button>
            </div>
            <div className="flex items-center gap-3">
              <UnsavedBadge show={dirty} />
              <Button onClick={save} loading={saving} disabled={!dirty}>Save access point</Button>
            </div>
          </div>
        </div>
      )}
    </Card>
  );
}

function InterfaceRolesCard() {
  const toast = useToast();
  const { data: hs, refresh } = usePolling(api.hotspot.status, 0);
  const { data: link } = usePolling(api.wifi.status, 0);
  const { data: ifaces } = usePolling(api.wifi.interfaces, 0);

  const [apIface, setApIface] = useState("");
  const [upstreamIface, setUpstreamIface] = useState("");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    if (hs) setApIface(hs.iface);
  }, [hs]);
  useEffect(() => {
    if (link) setUpstreamIface(link.configured ? link.iface : "");
  }, [link]);

  const ifaceList = ifaces ?? [];
  const currentUpstream = link?.configured ? link.iface : "";
  const dirty = hs != null && (apIface !== hs.iface || upstreamIface !== currentUpstream);

  async function save() {
    if (apIface && apIface === upstreamIface) {
      toast.error("AP and upstream must be different interfaces.");
      return;
    }
    setSaving(true);
    try {
      await api.wifi.setRoles(apIface, upstreamIface);
      toast.success("Interface roles updated");
      refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Failed to update roles");
    } finally {
      setSaving(false);
    }
  }

  return (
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
      <div className="mt-5 flex items-center gap-3">
        <UnsavedBadge show={dirty} />
        <Button onClick={save} loading={saving} disabled={!dirty}>
          Save roles
        </Button>
      </div>
    </Card>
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

function ConnectedDevicesCard() {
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
