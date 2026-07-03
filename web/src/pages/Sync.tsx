import { useEffect, useMemo, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { Field } from "../components/ui/Field";
import { StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { useToast } from "../components/ui/Toast";
import { FolderPicker } from "../components/FolderPicker";
import {
  IconChevronRight,
  IconDrive,
  IconFolder,
  IconPlay,
  IconSettings,
  IconSync,
} from "../components/ui/icons";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import type { Drive, JobState, RsyncSettings, SyncJob } from "../lib/types";
import { cn } from "../lib/cn";
import { rise } from "../lib/motion";
import { Note, Page, PageHeader } from "./common";

// The Sync page ties the backup backend together: configure rsync once
// (settings), mount drives, pick a source + destination folder, start a job,
// and watch it run. Jobs are ephemeral — remove them when done, retry on fail.
export function Sync() {
  const toast = useToast();
  const jobsState = usePolling(api.sync.jobs, 2000); // live progress
  const drivesState = usePolling(api.sync.drives, 8000);
  const settingsState = usePolling(api.sync.settings, 0);

  const jobs = jobsState.data ?? [];
  const settings = settingsState.data;
  const serverReady = !!settings?.server.host && !!settings?.server.user;

  return (
    <Page>
      <PageHeader
        title="Sync"
        subtitle="Back up folders from a drive to your server."
        onRefresh={jobsState.refresh}
        refreshing={jobsState.refreshing}
      />

      <JobsCard
        jobs={jobs}
        loading={jobsState.loading}
        onChanged={jobsState.refresh}
      />

      <NewBackupCard
        serverReady={serverReady}
        server={settings?.server}
        onCreated={jobsState.refresh}
      />

      <DrivesCard
        drives={drivesState.data ?? []}
        loading={drivesState.loading}
        onChanged={drivesState.refresh}
      />

      <SettingsCard
        settings={settings}
        onSaved={() => {
          void settingsState.refresh();
          toast.success("Rsync settings saved");
        }}
      />
    </Page>
  );
}

// ---------------------------------------------------------------------------
// Jobs
// ---------------------------------------------------------------------------

function JobsCard({
  jobs,
  loading,
  onChanged,
}: {
  jobs: SyncJob[];
  loading: boolean;
  onChanged: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);

  async function act(id: string, fn: () => Promise<unknown>, ok?: string) {
    setBusy(id);
    try {
      await fn();
      if (ok) toast.success(ok);
      await onChanged();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(null);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconSync />} title="Backups" subtitle="Running and finished jobs." />
      {loading ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : jobs.length === 0 ? (
        <Note>No backups yet. Start one below.</Note>
      ) : (
        <div className="grid gap-2.5">
          <AnimatePresence initial={false}>
            {jobs.map((job) => (
              <JobRow
                key={job.id}
                job={job}
                busy={busy === job.id}
                onCancel={() => act(job.id, () => api.sync.cancelJob(job.id), "Cancelling…")}
                onRetry={() => act(job.id, () => api.sync.retryJob(job.id), "Restarting backup")}
                onRemove={() => act(job.id, () => api.sync.removeJob(job.id))}
              />
            ))}
          </AnimatePresence>
        </div>
      )}
    </Card>
  );
}

const JOB_TONE: Record<JobState, Tone> = {
  queued: "muted",
  running: "warn",
  succeeded: "good",
  failed: "bad",
  cancelled: "muted",
};

const JOB_LABEL: Record<JobState, string> = {
  queued: "Queued",
  running: "Running",
  succeeded: "Done",
  failed: "Failed",
  cancelled: "Cancelled",
};

function JobRow({
  job,
  busy,
  onCancel,
  onRetry,
  onRemove,
}: {
  job: SyncJob;
  busy: boolean;
  onCancel: () => void;
  onRetry: () => void;
  onRemove: () => void;
}) {
  const active = job.state === "queued" || job.state === "running";
  const showBar = active || job.state === "succeeded";

  return (
    <motion.div
      layout
      variants={rise}
      exit={{ opacity: 0, height: 0, marginTop: 0 }}
      className="rounded-xl border border-hairline bg-surface-2 p-4"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="truncate font-medium tracking-tight text-fg">{job.name || basename(job.source)}</p>
          <p className="mt-0.5 flex items-center gap-1.5 truncate font-mono text-xs text-faint">
            <span className="truncate">{job.source}</span>
            <IconChevronRight className="size-3 shrink-0" />
            <span className="truncate">{job.dest_path}</span>
          </p>
        </div>
        <StatusPill tone={JOB_TONE[job.state]} pulse={job.state === "running"}>
          {JOB_LABEL[job.state]}
        </StatusPill>
      </div>

      {showBar && (
        <div className="mt-3">
          <ProgressBar percent={job.progress.percent} indeterminate={job.state === "queued"} />
          {job.state === "running" && (
            <div className="mt-1.5 flex justify-between text-xs text-muted">
              <span>{job.progress.percent}%</span>
              <span>
                {formatBytes(job.progress.bytes)}
                {job.progress.speed ? ` · ${job.progress.speed}` : ""}
              </span>
            </div>
          )}
        </div>
      )}

      {job.error && job.state === "failed" && (
        <p className="mt-3 rounded-lg border border-bad/20 bg-bad/10 px-3 py-2 text-xs text-bad">{job.error}</p>
      )}

      <div className="mt-3 flex justify-end gap-2">
        {active ? (
          <Button variant="danger" onClick={onCancel} loading={busy}>
            Cancel
          </Button>
        ) : (
          <>
            {(job.state === "failed" || job.state === "cancelled") && (
              <Button variant="secondary" onClick={onRetry} loading={busy}>
                Retry
              </Button>
            )}
            <Button variant="ghost" onClick={onRemove} loading={busy}>
              Remove
            </Button>
          </>
        )}
      </div>
    </motion.div>
  );
}

function ProgressBar({ percent, indeterminate }: { percent: number; indeterminate?: boolean }) {
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface">
      {indeterminate ? (
        <motion.div
          className="h-full w-1/3 rounded-full bg-accent/60"
          animate={{ x: ["-100%", "300%"] }}
          transition={{ duration: 1.4, repeat: Infinity, ease: "easeInOut" }}
        />
      ) : (
        <motion.div
          className="h-full rounded-full bg-accent"
          animate={{ width: `${Math.max(0, Math.min(100, percent))}%` }}
          transition={{ type: "spring", stiffness: 120, damping: 20 }}
        />
      )}
    </div>
  );
}

// ---------------------------------------------------------------------------
// New backup
// ---------------------------------------------------------------------------

function NewBackupCard({
  serverReady,
  server,
  onCreated,
}: {
  serverReady: boolean;
  server: RsyncSettings["server"] | undefined;
  onCreated: () => void;
}) {
  const toast = useToast();
  const [source, setSource] = useState("");
  const [dest, setDest] = useState("");
  const [name, setName] = useState("");
  const [picker, setPicker] = useState<"source" | "dest" | null>(null);
  const [starting, setStarting] = useState(false);

  const canStart = serverReady && !!source && !!dest && !starting;

  async function start() {
    setStarting(true);
    try {
      await api.sync.createJob({ name: name.trim(), source, dest_path: dest });
      toast.success("Backup started");
      setSource("");
      setDest("");
      setName("");
      await onCreated();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not start backup");
    } finally {
      setStarting(false);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconPlay />} title="New backup" subtitle="Copy a folder to your server." />

      {!serverReady && (
        <Note tone="bad">Set a destination server in Rsync settings below before starting a backup.</Note>
      )}

      <div className="mt-1 grid gap-2.5">
        <PickerRow
          label="Source folder"
          value={source}
          placeholder="Choose a folder on a drive…"
          onClick={() => setPicker("source")}
        />
        <PickerRow
          label="Destination folder"
          value={dest}
          placeholder={serverReady ? "Choose a folder on the server…" : "Configure a server first"}
          disabled={!serverReady}
          onClick={() => setPicker("dest")}
        />
      </div>

      <div className="mt-3">
        <Field
          label="Name (optional)"
          placeholder="e.g. Photos → NAS"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </div>

      <Button className="mt-4" full disabled={!canStart} loading={starting} onClick={start}>
        <IconPlay className="size-4" />
        Start backup
      </Button>

      <FolderPicker
        open={picker === "source"}
        title="Choose source folder"
        subtitle="A folder on this device (mount a drive first if needed)."
        initialPath={source || "/mnt"}
        browse={api.sync.browse}
        onPick={(p) => {
          setSource(p);
          setPicker(null);
        }}
        onClose={() => setPicker(null)}
      />
      <FolderPicker
        open={picker === "dest"}
        title="Choose destination folder"
        subtitle={server ? `On ${server.user}@${server.host}` : undefined}
        initialPath={dest || "/"}
        browse={api.sync.browseRemote}
        onMkdir={api.sync.remoteMkdir}
        onPick={(p) => {
          setDest(p);
          setPicker(null);
        }}
        onClose={() => setPicker(null)}
      />
    </Card>
  );
}

function PickerRow({
  label,
  value,
  placeholder,
  disabled,
  onClick,
}: {
  label: string;
  value: string;
  placeholder: string;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className={cn(
        "no-tap-highlight flex w-full items-center gap-3 rounded-xl border border-hairline bg-surface-2 px-4 py-3 text-left transition-colors",
        disabled ? "cursor-not-allowed opacity-50" : "hover:border-hairline-2",
      )}
    >
      <IconFolder className="size-5 shrink-0 text-accent" />
      <span className="min-w-0 flex-1">
        <span className="block text-xs text-muted">{label}</span>
        <span className={cn("block truncate text-sm", value ? "font-mono text-fg" : "text-faint")}>
          {value || placeholder}
        </span>
      </span>
      <IconChevronRight className="size-4 shrink-0 text-faint" />
    </button>
  );
}

// ---------------------------------------------------------------------------
// Drives
// ---------------------------------------------------------------------------

function DrivesCard({
  drives,
  loading,
  onChanged,
}: {
  drives: Drive[];
  loading: boolean;
  onChanged: () => void;
}) {
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);

  async function toggle(drive: Drive) {
    setBusy(drive.path);
    try {
      if (drive.mountpoint) {
        await api.sync.unmount(drive.path);
        toast.success(`Unmounted ${drive.label || drive.name}`);
      } else {
        const { mountpoint } = await api.sync.mount(drive.path);
        toast.success(`Mounted at ${mountpoint}`);
      }
      await onChanged();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(null);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconDrive />} title="Drives" subtitle="Attach a drive to back up from." />
      {loading ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : drives.length === 0 ? (
        <Note>No drives detected. Plug in a USB drive and refresh.</Note>
      ) : (
        <div className="grid gap-2.5">
          {drives.map((drive) => (
            <div
              key={drive.path}
              className="flex items-center gap-3 rounded-xl border border-hairline bg-surface-2 px-4 py-3"
            >
              <IconDrive className="size-5 shrink-0 text-muted" />
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium tracking-tight text-fg">
                  {drive.label || drive.name}
                </p>
                <p className="truncate text-xs text-faint">
                  {[drive.size, drive.fstype || "unknown", drive.mountpoint || "not mounted"]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              </div>
              <Button
                variant={drive.mountpoint ? "ghost" : "secondary"}
                onClick={() => toggle(drive)}
                loading={busy === drive.path}
              >
                {drive.mountpoint ? "Unmount" : "Mount"}
              </Button>
            </div>
          ))}
        </div>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Rsync settings
// ---------------------------------------------------------------------------

function SettingsCard({
  settings,
  onSaved,
}: {
  settings: RsyncSettings | null;
  onSaved: () => void;
}) {
  const toast = useToast();
  const [host, setHost] = useState("");
  const [user, setUser] = useState("");
  const [port, setPort] = useState("22");
  const [bwlimit, setBwlimit] = useState("");
  const [flagsText, setFlagsText] = useState("");
  const [advanced, setAdvanced] = useState(false);
  const [saving, setSaving] = useState(false);
  const [ready, setReady] = useState(false);

  // Seed the form from the fetched settings once they arrive.
  useEffect(() => {
    if (!settings || ready) return;
    setHost(settings.server.host);
    setUser(settings.server.user);
    setPort(String(settings.server.port || 22));
    setBwlimit(settings.bwlimit);
    setFlagsText(settings.flags.join("\n"));
    setReady(true);
  }, [settings, ready]);

  const flags = useMemo(
    () => flagsText.split("\n").map((f) => f.trim()).filter(Boolean),
    [flagsText],
  );

  async function save() {
    setSaving(true);
    try {
      const next: RsyncSettings = {
        flags,
        bwlimit: bwlimit.trim(),
        server: { host: host.trim(), user: user.trim(), port: Number(port) || 22 },
      };
      await api.sync.setSettings(next);
      onSaved();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not save settings");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Card>
      <CardHeader icon={<IconSettings />} title="Rsync settings" subtitle="Destination server and options for every backup." />

      {!settings ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : (
        <div className="grid gap-3">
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
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  className="overflow-hidden"
                >
                  <textarea
                    value={flagsText}
                    onChange={(e) => setFlagsText(e.target.value)}
                    spellCheck={false}
                    rows={Math.max(4, flags.length + 1)}
                    className="scroll-slim mt-2 w-full rounded-xl border border-hairline bg-surface-2 p-3 font-mono text-xs text-fg focus:border-accent focus:outline-none"
                  />
                  <p className="mt-1.5 text-xs text-faint">
                    One flag per line. The SSH transport is added automatically.
                  </p>
                </motion.div>
              )}
            </AnimatePresence>
          </div>

          <div className="flex justify-end">
            <Button onClick={save} loading={saving}>
              Save settings
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

function basename(p: string): string {
  const trimmed = p.replace(/\/+$/, "");
  return trimmed.split("/").pop() || p;
}

function formatBytes(n: number): string {
  if (n <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.min(units.length - 1, Math.floor(Math.log(n) / Math.log(1024)));
  return `${(n / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}
