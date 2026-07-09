import { useEffect, useMemo, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { ConfirmDialog } from "../components/ui/ConfirmDialog";
import { Field, PasswordField } from "../components/ui/Field";
import { StatusPill } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { Wordmark } from "../components/ui/Logo";
import { IconCheck, IconChevronRight, IconLock, IconLogout, IconRefresh, IconSettings, IconSync, IconX } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { useUpdates } from "../components/UpdatesProvider";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import type { RsyncSettings, SystemUpdateState } from "../lib/types";
import { cn } from "../lib/cn";
import { DataRow, Note, Page, PageHeader, UnsavedBadge } from "./common";

// General settings: the device summary, the backup server (rsync) config, the
// admin password, and the session. Per-feature configuration (access point,
// Tailscale) each has its own page under the Settings section of the sidebar.
export function Settings({ onLogout }: { onLogout: () => void }) {
  return (
    <Page>
      <PageHeader title="General" subtitle="Device, backups, and your admin account." />
      <UpdatesCard />
      <DeviceCard />
      <BackupServerCard />
      <AdminPasswordCard />
      <SessionCard onLogout={onLogout} />
      <div className="flex items-center justify-center gap-2 pt-2 text-faint">
        <Wordmark />
      </div>
    </Page>
  );
}

// ---------------------------------------------------------------------------
// Updates (app self-update + system apt packages)
// ---------------------------------------------------------------------------

function UpdatesCard() {
  const toast = useToast();
  const { availability, refresh } = useUpdates();
  const [checking, setChecking] = useState(false);
  const [confirm, setConfirm] = useState<"app" | "system" | null>(null);
  const [appPhase, setAppPhase] = useState<"idle" | "applying" | "restarting">("idle");
  const [sysBusy, setSysBusy] = useState(false);
  const [sysResult, setSysResult] = useState<SystemUpdateState | null>(null);
  const [rebooting, setRebooting] = useState(false);

  const app = availability?.app;
  const sysCount = availability?.system_count ?? 0;

  async function checkNow() {
    setChecking(true);
    // Run both checks in parallel and refresh the card as each one lands, so the
    // fast app (manifest) result shows immediately without waiting on the slow
    // `apt-get update`. The spinner stays until both have finished.
    const app = api.updates.appCheck().then(refresh).catch(() => {});
    const sys = api.updates.systemCheck().then(refresh).catch(() => {});
    try {
      await Promise.allSettled([app, sys]);
    } finally {
      setChecking(false);
    }
  }

  // --- app update: apply → (daemon downloads/installs) → restart → reload SPA ---
  async function applyApp() {
    setConfirm(null);
    setAppPhase("applying");
    try {
      await api.updates.appApply();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not start the update");
      setAppPhase("idle");
    }
  }
  useEffect(() => {
    if (appPhase !== "applying") return;
    const t = setInterval(async () => {
      try {
        const st = await api.updates.appStatus();
        if (!st.running) {
          if (st.success) setAppPhase("restarting");
          else {
            toast.error(st.error || "Update failed");
            setAppPhase("idle");
          }
        }
      } catch {
        setAppPhase("restarting"); // daemon is likely restarting onto the new build
      }
    }, 2000);
    return () => clearInterval(t);
  }, [appPhase, toast]);
  useEffect(() => {
    if (appPhase !== "restarting") return;
    const t = setInterval(async () => {
      try {
        await api.health();
        window.location.reload(); // daemon is back — load the new embedded SPA
      } catch {
        /* still restarting */
      }
    }, 2000);
    return () => clearInterval(t);
  }, [appPhase]);

  // --- system update: apply → poll status → done (+ reboot if required) ---
  async function applySystem() {
    setConfirm(null);
    setSysBusy(true);
    setSysResult(null);
    try {
      await api.updates.systemApply();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not start the update");
      setSysBusy(false);
    }
  }
  useEffect(() => {
    if (!sysBusy) return;
    const t = setInterval(async () => {
      try {
        const st = await api.updates.systemStatus();
        if (!st.running) {
          setSysBusy(false);
          setSysResult(st);
          if (st.success) {
            toast.success(st.reboot_required ? "Updated — reboot to finish" : "System updated");
            void refresh();
          } else {
            toast.error(st.error || "Update failed");
          }
        }
      } catch {
        /* networking may drop mid-update; keep polling until it's back */
      }
    }, 3000);
    return () => clearInterval(t);
  }, [sysBusy, toast, refresh]);

  async function reboot() {
    setRebooting(true);
    try {
      await api.system.reboot();
      toast.show("Rebooting…");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Reboot failed");
      setRebooting(false);
    }
  }

  const appUpdating = appPhase !== "idle";
  const rebootNeeded = sysResult?.reboot_required ?? false;

  return (
    <Card>
      <CardHeader
        icon={<IconSync />}
        title="Updates"
        subtitle="Keep Portus and the system current."
        action={
          <button
            onClick={checkNow}
            aria-label="Check for updates"
            className="no-tap-highlight grid size-9 place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg"
          >
            <IconRefresh className={cn("size-4", checking && "animate-spin")} />
          </button>
        }
      />

      <div className="grid gap-3">
        {app?.available && (
          <div className="flex items-start justify-between gap-3 rounded-xl border border-accent/30 bg-accent/10 p-4">
            <div className="min-w-0">
              <p className="font-medium tracking-tight text-fg">App update — v{app.latest}</p>
              <p className="mt-0.5 truncate text-xs text-muted">
                Running v{app.current}
                {app.notes ? ` · ${app.notes}` : ""}
              </p>
            </div>
            <Button onClick={() => setConfirm("app")} loading={appUpdating}>
              {appPhase === "restarting" ? "Restarting…" : appPhase === "applying" ? "Updating…" : "Update"}
            </Button>
          </div>
        )}

        {sysCount > 0 && (
          <div className="flex items-start justify-between gap-3 rounded-xl border border-hairline bg-surface-2 p-4">
            <div className="min-w-0">
              <p className="font-medium tracking-tight text-fg">
                {sysCount} system update{sysCount === 1 ? "" : "s"}
              </p>
              <p className="mt-0.5 truncate text-xs text-faint">
                {availability?.system_packages.slice(0, 6).join(", ")}
                {sysCount > 6 ? "…" : ""}
              </p>
            </div>
            {rebootNeeded ? (
              <Button variant="secondary" onClick={reboot} loading={rebooting}>Reboot now</Button>
            ) : (
              <Button onClick={() => setConfirm("system")} loading={sysBusy}>
                {sysBusy ? "Updating…" : "Update"}
              </Button>
            )}
          </div>
        )}

        {rebootNeeded && sysCount === 0 && (
          <div className="flex items-center justify-between gap-3 rounded-xl border border-warn/30 bg-warn/5 p-4">
            <p className="text-sm font-medium text-fg">Reboot required to finish the update.</p>
            <Button variant="secondary" onClick={reboot} loading={rebooting}>Reboot now</Button>
          </div>
        )}

        {!app?.available && sysCount === 0 && !rebootNeeded && (
          <Note>Everything is up to date{app?.current ? ` — app v${app.current}` : ""}.</Note>
        )}
      </div>

      <ConfirmDialog
        open={confirm === "app"}
        title="Update the app?"
        message="Portus will download the new version and restart. You'll be disconnected for a few seconds while it reloads."
        confirmLabel="Update"
        onConfirm={applyApp}
        onCancel={() => setConfirm(null)}
      />
      <ConfirmDialog
        open={confirm === "system"}
        danger
        title="Install system updates?"
        message="This may briefly drop the Wi-Fi hotspot, and some updates need a reboot to finish. Continue?"
        confirmLabel="Update"
        onConfirm={applySystem}
        onCancel={() => setConfirm(null)}
      />
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Device summary
// ---------------------------------------------------------------------------

function DeviceCard() {
  const { data: hs } = usePolling(api.hotspot.status, 0);
  const { data: up } = usePolling(api.network.status, 0);
  const { availability } = useUpdates();
  const version = availability?.app.current;

  const uplink = up
    ? up.active === "wifi"
      ? `Wi-Fi (${up.iface})${up.internet ? "" : " · no internet"}`
      : up.active === "ethernet"
        ? `Ethernet (${up.iface})${up.internet ? "" : " · no internet"}`
        : "Offline"
    : "…";

  return (
    <Card>
      <CardHeader icon={<IconSettings />} title="Device" subtitle="This Portus." action={<StatusPill tone="good" pulse>Set up</StatusPill>} />
      <div className="divide-y divide-hairline">
        <DataRow label="Version" value={version ? `v${version}` : "…"} mono />
        <DataRow label="Hotspot" value={hs?.ssid || "…"} />
        <DataRow label="AP interface" value={hs?.iface || "…"} mono />
        <DataRow label="Uplink" value={uplink} />
        <DataRow label="Country" value={hs?.country || "…"} />
      </div>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Backup server (rsync settings)
// ---------------------------------------------------------------------------

function BackupServerCard() {
  const toast = useToast();
  const { data: settings, refresh } = usePolling(api.sync.settings, 0);

  const [host, setHost] = useState("");
  const [user, setUser] = useState("");
  const [port, setPort] = useState("22");
  const [bwlimit, setBwlimit] = useState("");
  const [flagsText, setFlagsText] = useState("");
  const [advanced, setAdvanced] = useState(false);
  const [saving, setSaving] = useState(false);
  const [seeded, setSeeded] = useState(false);
  const [testing, setTesting] = useState(false);
  const [testResult, setTestResult] = useState<{ reachable: boolean; detail?: string } | null>(null);

  useEffect(() => {
    if (!settings || seeded) return;
    setHost(settings.server.host);
    setUser(settings.server.user);
    setPort(String(settings.server.port || 22));
    setBwlimit(settings.bwlimit);
    setFlagsText(settings.flags.join("\n"));
    setSeeded(true);
  }, [settings, seeded]);

  const flags = useMemo(() => flagsText.split("\n").map((f) => f.trim()).filter(Boolean), [flagsText]);

  // Dirty = the form differs from what's saved. Recomputed against the fetched
  // settings, so it clears itself once a save refreshes them.
  const dirty =
    !!settings &&
    (host.trim() !== settings.server.host ||
      user.trim() !== settings.server.user ||
      (Number(port) || 22) !== (settings.server.port || 22) ||
      bwlimit.trim() !== settings.bwlimit ||
      flags.join("\n") !== settings.flags.join("\n"));

  // A stale test result would be misleading once the address changes, so drop it.
  useEffect(() => {
    setTestResult(null);
  }, [host, user, port]);

  async function save() {
    setSaving(true);
    try {
      const next: RsyncSettings = {
        flags,
        bwlimit: bwlimit.trim(),
        server: { host: host.trim(), user: user.trim(), port: Number(port) || 22 },
      };
      await api.sync.setSettings(next);
      toast.success("Backup server saved");
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not save settings");
    } finally {
      setSaving(false);
    }
  }

  async function test() {
    setTesting(true);
    setTestResult(null);
    try {
      setTestResult(await api.sync.testServer({ host: host.trim(), user: user.trim(), port: Number(port) || 22 }));
    } catch (e) {
      setTestResult({ reachable: false, detail: e instanceof Error ? e.message : "Test failed" });
    } finally {
      setTesting(false);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconSync />} title="Backup server" subtitle="Where backups are copied to (rsync over SSH)." />
      {!settings ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : (
        <div className="grid gap-3">
          <Note>
            The router must be able to reach this server over the network — it needs internet (or LAN) access to it for a
            backup to run.
          </Note>
          <KeyAuthBox />
          <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto]">
            <Field label="Server host" placeholder="nas.local" value={host} onChange={(e) => setHost(e.target.value)} />
            <Field label="User" placeholder="backup" value={user} onChange={(e) => setUser(e.target.value)} />
            <Field label="Port" inputMode="numeric" value={port} onChange={(e) => setPort(e.target.value)} className="sm:w-24" />
          </div>
          <Field
            label="Bandwidth limit"
            placeholder="unlimited"
            hint="rsync --bwlimit, e.g. 5m or 500k. Protects the shared uplink."
            value={bwlimit}
            onChange={(e) => setBwlimit(e.target.value)}
          />
          <div>
            <button
              type="button"
              onClick={() => setAdvanced((v) => !v)}
              className="no-tap-highlight flex items-center gap-1.5 text-sm text-muted transition-colors hover:text-fg"
            >
              <IconChevronRight className={cn("size-4 transition-transform", advanced && "rotate-90")} />
              Advanced: rsync flags
            </button>
            <AnimatePresence initial={false}>
              {advanced && (
                <motion.div initial={{ height: 0, opacity: 0 }} animate={{ height: "auto", opacity: 1 }} exit={{ height: 0, opacity: 0 }} className="overflow-hidden">
                  <textarea
                    value={flagsText}
                    onChange={(e) => setFlagsText(e.target.value)}
                    spellCheck={false}
                    rows={Math.max(4, flags.length + 1)}
                    className="scroll-slim mt-2 w-full rounded-xl border border-hairline bg-surface-2 p-3 font-mono text-xs text-fg focus:border-accent focus:outline-none"
                  />
                  <p className="mt-1.5 text-xs text-faint">One flag per line. The SSH transport is added automatically.</p>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          <TestResult result={testResult} testing={testing} dirty={dirty} />

          <div className="flex flex-wrap items-center justify-between gap-3">
            <UnsavedBadge show={dirty} />
            <div className="flex gap-2">
              <Button variant="secondary" onClick={test} loading={testing} disabled={!host.trim() || !user.trim()}>
                Test connection
              </Button>
              <Button onClick={save} loading={saving} disabled={!dirty}>Save backup server</Button>
            </div>
          </div>
        </div>
      )}
    </Card>
  );
}

// KeyAuthBox shows the daemon's public SSH key so the user can authorize it on
// the backup server — the auth model for unattended backups (no stored password).
function KeyAuthBox() {
  const toast = useToast();
  const { data } = usePolling(api.sync.serverKey, 0);
  const key = data?.public_key ?? "";
  const [copied, setCopied] = useState(false);

  async function copy() {
    try {
      await navigator.clipboard.writeText(key);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      toast.error("Couldn't copy — select and copy the key manually.");
    }
  }

  return (
    <div className="rounded-xl border border-hairline bg-surface-2 p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="text-sm font-medium text-fg">Authorize this router</p>
          <p className="mt-0.5 text-sm text-muted">
            Backups sign in with an SSH key (no password is stored). Add this router's public key to your server's
            authorized keys, then use “Test connection”.
          </p>
        </div>
        <Button variant="secondary" onClick={copy} disabled={!key}>
          {copied ? <IconCheck className="size-4" /> : null}
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      {/* Wrap the key (break-all) rather than scroll it: a long single-token key
          would otherwise force the whole page wider than a phone screen. */}
      <pre className="mt-3 whitespace-pre-wrap break-all rounded-lg border border-hairline bg-ink px-3 py-2 font-mono text-xs text-muted">
        {key || "Generating key…"}
      </pre>
      <p className="mt-2 text-xs text-faint">
        On TrueNAS: Credentials → Local Users → edit your user → “Authorized Keys”. On a plain Linux server, append it to{" "}
        <span className="font-mono">~/.ssh/authorized_keys</span>.
      </p>
    </div>
  );
}

// TestResult shows the outcome of a "Test connection" check inline: green when
// the server answered, red with the reason when it didn't.
function TestResult({ result, testing, dirty }: { result: { reachable: boolean; detail?: string } | null; testing: boolean; dirty: boolean }) {
  if (testing || !result) return null;
  return (
    <div
      className={cn(
        "flex items-start gap-2 rounded-xl border px-4 py-3 text-sm",
        result.reachable ? "border-good/20 bg-good/10 text-good" : "border-bad/20 bg-bad/10 text-bad",
      )}
    >
      {result.reachable ? <IconCheck className="mt-0.5 size-4 shrink-0" /> : <IconX className="mt-0.5 size-4 shrink-0" />}
      <div className="min-w-0">
        <p className="font-medium">{result.reachable ? "Server reachable" : "Could not reach the server"}</p>
        {!result.reachable && result.detail && <p className="mt-0.5 break-words text-xs opacity-90">{result.detail}</p>}
        {result.reachable && dirty && <p className="mt-0.5 text-xs opacity-90">Tested the current values — remember to save.</p>}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Admin password
// ---------------------------------------------------------------------------

function AdminPasswordCard() {
  const toast = useToast();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [saving, setSaving] = useState(false);

  const canSave = current.length > 0 && next.length >= 8 && next === confirm && !saving;

  async function save() {
    setSaving(true);
    try {
      await api.auth.changePassword(current, next);
      toast.success("Admin password changed");
      setCurrent("");
      setNext("");
      setConfirm("");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not change password");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconLock />} title="Admin password" subtitle="Used to sign in here (and for SSH)." />
      <div className="grid gap-3">
        <PasswordField label="Current password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
        <PasswordField label="New password" placeholder="At least 8 characters" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
        <PasswordField
          label="Confirm new password"
          autoComplete="new-password"
          value={confirm}
          error={confirm.length > 0 && confirm !== next ? "Passwords don't match." : null}
          onChange={(e) => setConfirm(e.target.value)}
        />
        <div className="flex justify-end">
          <Button onClick={save} loading={saving} disabled={!canSave}>Change password</Button>
        </div>
      </div>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------

function SessionCard({ onLogout }: { onLogout: () => void }) {
  const toast = useToast();
  const [busy, setBusy] = useState(false);

  async function logout() {
    setBusy(true);
    try {
      await api.auth.logout();
      toast.success("Signed out");
      onLogout();
    } catch {
      onLogout();
    }
  }

  return (
    <Card>
      <CardHeader title="Session" subtitle="You're signed in as the admin." />
      <Button variant="danger" onClick={logout} loading={busy}>
        <IconLogout className="size-4" />
        Sign out
      </Button>
    </Card>
  );
}
