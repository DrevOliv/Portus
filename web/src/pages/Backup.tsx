import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import { createPortal } from "react-dom";
import { AnimatePresence, motion } from "motion/react";
import { Link } from "react-router-dom";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { ConfirmDialog } from "../components/ui/ConfirmDialog";
import { useToast } from "../components/ui/Toast";
import {
  IconArrow,
  IconChevronRight,
  IconDrive,
  IconFile,
  IconFolder,
  IconPlay,
  IconPlus,
  IconSync,
} from "../components/ui/icons";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import type { BrowseListing, Drive, JobState, RsyncServer, SyncJob } from "../lib/types";
import { cn } from "../lib/cn";
import { rise } from "../lib/motion";
import { Note, Page, PageHeader } from "./common";

// The Backup page is task-first: the jobs list up top (running + finished), the
// attached drives you can mount below it, and a "New backup" button that opens a
// guided modal (pick a mounted drive + source folder, then a destination folder,
// name it, start). The destination server is configured once, in Settings.
export function Backup() {
  const toast = useToast();
  // Poll jobs fast while one is actually running (smooth, live progress) and
  // relax when everything is idle so we're not hammering the daemon for no
  // reason. The interval updates reactively as jobs start/finish.
  const [jobsInterval, setJobsInterval] = useState(1000);
  const jobsState = usePolling(api.sync.jobs, jobsInterval);
  const drivesState = usePolling(api.sync.drives, 8000);
  const settingsState = usePolling(api.sync.settings, 0);

  const jobs = jobsState.data ?? [];
  const drives = drivesState.data ?? [];

  const hasActiveJob = jobs.some((j) => j.state === "running" || j.state === "queued");
  useEffect(() => {
    setJobsInterval(hasActiveJob ? 300 : 4000);
  }, [hasActiveJob]);
  const settings = settingsState.data;
  const serverReady = !!settings?.server.host && !!settings?.server.user;
  const mountedDrives = drives.filter((d) => d.mountpoint);

  const [wizardOpen, setWizardOpen] = useState(false);

  return (
    <Page>
      <PageHeader
        title="Backup"
        subtitle="Copy folders from a drive to your server."
        onRefresh={jobsState.refresh}
        refreshing={jobsState.refreshing}
      />

      {!serverReady && <NoServerNote />}

      <JobsCard
        jobs={jobs}
        loading={jobsState.loading}
        canCreate={serverReady}
        onCreate={() => setWizardOpen(true)}
        onChanged={jobsState.refresh}
      />

      <DrivesCard drives={drives} loading={drivesState.loading} onChanged={drivesState.refresh} />

      <NewBackupScreen
        open={wizardOpen}
        mountedDrives={mountedDrives}
        server={settings?.server}
        onClose={() => setWizardOpen(false)}
        onCreated={() => {
          setWizardOpen(false);
          toast.success("Backup started");
          void jobsState.refresh();
        }}
      />
    </Page>
  );
}

// A prominent call-to-action when no destination server is configured yet — the
// one thing that must be set up (in Settings) before any backup can run.
function NoServerNote() {
  return (
    <Card className="border-warn/30 bg-warn/5">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <p className="font-medium tracking-tight text-fg">No backup server configured</p>
          <p className="mt-0.5 text-sm text-muted">
            Backups copy to an SSH server. Add its address before you can start one.
          </p>
        </div>
        <Link
          to="/settings"
          className="no-tap-highlight inline-flex h-11 shrink-0 items-center gap-2 self-start rounded-full bg-fg px-5 text-sm font-medium text-ink transition-colors hover:bg-white sm:self-auto"
        >
          Set up in Settings
          <IconChevronRight className="size-4" />
        </Link>
      </div>
    </Card>
  );
}

// ---------------------------------------------------------------------------
// Jobs
// ---------------------------------------------------------------------------

function JobsCard({
  jobs,
  loading,
  canCreate,
  onCreate,
  onChanged,
}: {
  jobs: SyncJob[];
  loading: boolean;
  canCreate: boolean;
  onCreate: () => void;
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
      <CardHeader
        icon={<IconSync />}
        title="Backups"
        subtitle="Running and finished jobs."
        action={
          <Button onClick={onCreate} disabled={!canCreate} title={canCreate ? undefined : "Configure a backup server first"}>
            <IconPlus className="size-4" />
            New backup
          </Button>
        }
      />
      {loading ? (
        <div className="grid place-items-center py-8 text-muted">
          <Spinner className="size-6" />
        </div>
      ) : jobs.length === 0 ? (
        <Note>No backups yet. {canCreate ? "Tap “New backup” to start one." : "Configure a server, then start one."}</Note>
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
  // rsync scans the whole tree before it moves a byte (--no-inc-recursive), so a
  // just-started job sits at 0%/0B for a bit. Show a spinner + "Preparing…" there
  // instead of a stuck-looking "0%", so it never reads as frozen.
  const preparing = active && job.progress.bytes === 0 && job.progress.percent === 0;

  return (
    <motion.div layout variants={rise} exit={{ opacity: 0, height: 0, marginTop: 0 }} className="rounded-xl border border-hairline bg-surface-2 p-4">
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
          <ProgressBar percent={job.progress.percent} indeterminate={preparing} />
          {preparing ? (
            <div className="mt-1.5 flex items-center gap-2 text-xs text-muted">
              <Spinner className="size-3.5" />
              {job.state === "queued" ? "Waiting to start…" : "Preparing files…"}
            </div>
          ) : (
            job.state === "running" && (
              <div className="mt-1.5 flex justify-between text-xs text-muted">
                <span>{job.progress.percent}%</span>
                <span>
                  {formatBytes(job.progress.bytes)}
                  {job.progress.speed ? ` · ${job.progress.speed}` : ""}
                </span>
              </div>
            )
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
// Drives
// ---------------------------------------------------------------------------

function DrivesCard({ drives, loading, onChanged }: { drives: Drive[]; loading: boolean; onChanged: () => void }) {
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
        <Note>No external drives detected. Plug in a USB drive or SD card and refresh.</Note>
      ) : (
        <div className="grid gap-2.5">
          {drives.map((drive) => (
            <div key={drive.path} className="flex items-center gap-3 rounded-xl border border-hairline bg-surface-2 px-4 py-3">
              <IconDrive className="size-5 shrink-0 text-muted" />
              <div className="min-w-0 flex-1">
                <p className="truncate font-medium tracking-tight text-fg">{drive.label || drive.name}</p>
                <p className="truncate text-xs text-faint">
                  {[drive.size, drive.fstype || "unknown", drive.mountpoint || "not mounted"].filter(Boolean).join(" · ")}
                </p>
              </div>
              <Button variant={drive.mountpoint ? "ghost" : "secondary"} onClick={() => toggle(drive)} loading={busy === drive.path}>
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
// New backup wizard (modal)
// ---------------------------------------------------------------------------

function NewBackupScreen({
  open,
  mountedDrives,
  server,
  onClose,
  onCreated,
}: {
  open: boolean;
  mountedDrives: Drive[];
  server: RsyncServer | undefined;
  onClose: () => void;
  onCreated: () => void;
}) {
  const toast = useToast();
  const [driveMount, setDriveMount] = useState<string | null>(null);
  const [source, setSource] = useState("");
  const [dest, setDest] = useState("");
  const [name, setName] = useState<string | null>(null); // null = still using the auto name
  const [view, setView] = useState<"form" | "source" | "dest">("form");
  const [starting, setStarting] = useState(false);
  const [confirmLeave, setConfirmLeave] = useState(false);

  // The suggested name, e.g. "Photos → backups". Used until the user edits it.
  const autoName = useMemo(() => {
    if (!source || !dest) return "";
    return `${basename(source)} → ${basename(dest)}`;
  }, [source, dest]);

  // Any progress at all counts as unsaved — closing would throw it away.
  const dirty = !!(driveMount || source || dest || (name && name.trim()));
  const canStart = !!source && !!dest && !starting;

  function reset() {
    setDriveMount(null);
    setSource("");
    setDest("");
    setName(null);
    setView("form");
    setConfirmLeave(false);
  }

  // Back / Cancel / Esc: confirm first if there's unsaved progress, else leave.
  function requestClose() {
    if (dirty) setConfirmLeave(true);
    else {
      reset();
      onClose();
    }
  }
  function leaveWithoutSaving() {
    reset();
    onClose();
  }

  // A full-screen browser refresh/close while mid-setup would lose the work too —
  // warn there as well (the native prompt; SPA navigation is covered by the
  // overlay sitting above the sidebar, so the back button is the only in-app exit).
  useEffect(() => {
    if (!open || !dirty) return;
    const warn = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [open, dirty]);

  async function start() {
    setStarting(true);
    try {
      await api.sync.createJob({ name: (name ?? autoName).trim(), source, dest_path: dest });
      reset();
      onCreated();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Could not start backup");
    } finally {
      setStarting(false);
    }
  }

  // Rendered through a portal on <body> so the fixed overlay covers the whole
  // viewport. Inside the page it'd be clipped to the animated/blurred <Page> box
  // (a transform/filter creates a containing block for fixed children) — which
  // is what caused the odd side/bottom margins.
  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div
          // Fill the content area but leave the sidebar (w-60) visible on desktop,
          // so the create flow still feels like part of the app rather than a
          // full takeover. Portaled to <body> to escape the blurred <Page> box.
          className="fixed inset-y-0 left-0 right-0 z-40 flex flex-col bg-ink md:left-60"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onKeyDown={(e) => e.key === "Escape" && (view === "form" ? requestClose() : setView("form"))}
        >
          {view === "form" ? (
            <>
              <header className="flex items-center gap-3 border-b border-hairline px-4 py-3 sm:px-6">
                <BackButton onClick={requestClose} label="Back to Backup" />
                <div className="min-w-0">
                  <h1 className="truncate text-base font-semibold tracking-tight text-fg">New backup</h1>
                  <p className="truncate text-xs text-muted">Pick a source folder on a drive, then where it lands on the server.</p>
                </div>
              </header>

              <div className="scroll-slim flex-1 overflow-y-auto px-4 py-6 sm:px-6">
                <div className="mx-auto grid max-w-lg gap-5">
                  {mountedDrives.length === 0 ? (
                    <Note>Go back and mount a drive in the Drives list first — then you can choose a source folder here.</Note>
                  ) : (
                    <>
                      <Step n={1} label="Choose a drive">
                        <div className="grid gap-2">
                          {mountedDrives.map((d) => {
                            const selected = driveMount === d.mountpoint;
                            return (
                              <button
                                key={d.path}
                                type="button"
                                onClick={() => {
                                  setDriveMount(d.mountpoint);
                                  setSource("");
                                  setName(null);
                                }}
                                className={cn(
                                  "no-tap-highlight flex items-center gap-3 rounded-xl border px-4 py-3 text-left transition-colors",
                                  selected ? "border-accent bg-accent/10" : "border-hairline bg-surface-2 hover:border-hairline-2",
                                )}
                              >
                                <IconDrive className={cn("size-5 shrink-0", selected ? "text-accent" : "text-muted")} />
                                <span className="min-w-0 flex-1">
                                  <span className="block truncate text-sm font-medium text-fg">{d.label || d.name}</span>
                                  <span className="block truncate text-xs text-faint">{d.mountpoint}</span>
                                </span>
                              </button>
                            );
                          })}
                        </div>
                      </Step>

                      <Step n={2} label="Source folder">
                        <PickerRow
                          value={source}
                          placeholder={driveMount ? "Choose a folder on the drive…" : "Pick a drive first"}
                          disabled={!driveMount}
                          onClick={() => setView("source")}
                        />
                      </Step>

                      <Step n={3} label="Destination folder">
                        <PickerRow
                          value={dest}
                          placeholder={server ? `Choose a folder on ${server.user}@${server.host}…` : "Choose a folder on the server…"}
                          onClick={() => setView("dest")}
                        />
                      </Step>

                      <Step n={4} label="Name">
                        <input
                          value={name ?? autoName}
                          placeholder="Backup name"
                          onFocus={() => {
                            // First click on the auto name clears it so a custom one can be typed.
                            if (name === null) setName("");
                          }}
                          onBlur={() => {
                            // Clicked in but left it empty → fall back to the auto name.
                            if (name !== null && name.trim() === "") setName(null);
                          }}
                          onChange={(e) => setName(e.target.value)}
                          className="h-11 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-sm text-fg placeholder:text-faint focus:border-accent focus:outline-none"
                        />
                      </Step>
                    </>
                  )}
                </div>
              </div>

              <footer className="border-t border-hairline px-4 py-4 sm:px-6">
                <div className="mx-auto flex max-w-lg items-center justify-between gap-3">
                  <Button variant="ghost" onClick={requestClose}>Cancel</Button>
                  <Button disabled={!canStart} loading={starting} onClick={start}>
                    <IconPlay className="size-4" />
                    Start backup
                  </Button>
                </div>
              </footer>
            </>
          ) : view === "source" ? (
            <PathBrowser
              key="source"
              title="Choose source folder"
              subtitle="A folder on the selected drive"
              initialPath={source || driveMount || "/mnt"}
              browse={api.sync.browse}
              onBack={() => setView("form")}
              onUse={(p) => {
                setSource(p);
                setName(null);
                setView("form");
              }}
            />
          ) : (
            <PathBrowser
              key="dest"
              title="Choose destination folder"
              subtitle={server ? `On ${server.user}@${server.host}` : "On the backup server"}
              initialPath={dest || "/"}
              browse={api.sync.browseRemote}
              onMkdir={api.sync.remoteMkdir}
              onBack={() => setView("form")}
              onUse={(p) => {
                setDest(p);
                setName(null);
                setView("form");
              }}
            />
          )}

          <ConfirmDialog
            open={confirmLeave}
            danger
            title="Discard this backup?"
            message="You haven't started it yet — your drive, folders, and name won't be saved."
            confirmLabel="Discard"
            cancelLabel="Keep editing"
            onConfirm={leaveWithoutSaving}
            onCancel={() => setConfirmLeave(false)}
          />
        </motion.div>
      )}
    </AnimatePresence>,
    document.body,
  );
}

// BackButton is the round ← control used in the New backup page headers.
function BackButton({ onClick, label }: { onClick: () => void; label: string }) {
  return (
    <button
      onClick={onClick}
      aria-label={label}
      className="no-tap-highlight grid size-9 shrink-0 place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg"
    >
      <IconArrow className="size-5 rotate-180" />
    </button>
  );
}

// PathBrowser is the inline, full-height folder browser used for both the local
// source and the remote destination. Unlike the old popup it lets you TYPE or
// paste a path (jump straight to /mnt/tank/backups instead of clicking from
// root), shows breadcrumbs, and — for the remote side — creates folders.
function PathBrowser({
  title,
  subtitle,
  initialPath,
  browse,
  onMkdir,
  onUse,
  onBack,
}: {
  title: string;
  subtitle?: string;
  initialPath: string;
  browse: (path: string) => Promise<BrowseListing>;
  onMkdir?: (path: string) => Promise<unknown>;
  onUse: (path: string) => void;
  onBack: () => void;
}) {
  const [path, setPath] = useState(initialPath || "/");
  const [input, setInput] = useState(initialPath || "/");
  const [listing, setListing] = useState<BrowseListing | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");

  const load = useCallback(
    async (target: string) => {
      const p = target || "/";
      setLoading(true);
      setError(null);
      try {
        const l = await browse(p);
        setListing(l);
        setPath(l.path);
        setInput(l.path);
      } catch (e) {
        setError(e instanceof Error ? e.message : "Could not read this folder");
      } finally {
        setLoading(false);
      }
    },
    [browse],
  );

  useEffect(() => {
    void load(initialPath || "/");
    // Only on mount / when the source path changes between opens.
  }, [load, initialPath]);

  const entries = listing?.entries ?? []; // tolerate a null slice from an empty folder
  const dirs = entries.filter((e) => e.is_dir);
  const files = entries.filter((e) => !e.is_dir);
  const crumbs = useMemo(() => buildCrumbs(path), [path]);

  async function createFolder() {
    const nm = newName.trim();
    if (!nm || !onMkdir) return;
    const joined = path.replace(/\/+$/, "") + "/" + nm;
    setLoading(true);
    try {
      await onMkdir(joined);
      setCreating(false);
      setNewName("");
      await load(joined); // step into the new folder
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not create folder");
      setLoading(false);
    }
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex items-center gap-3 border-b border-hairline px-4 py-3 sm:px-6">
        <BackButton onClick={onBack} label="Back" />
        <div className="min-w-0">
          <h1 className="truncate text-base font-semibold tracking-tight text-fg">{title}</h1>
          {subtitle && <p className="truncate text-xs text-muted">{subtitle}</p>}
        </div>
      </header>

      {/* editable path bar + breadcrumbs */}
      <div className="border-b border-hairline px-4 py-3 sm:px-6">
        <div className="mx-auto max-w-2xl">
          <div className="flex items-center gap-2">
            <input
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && load(input)}
              spellCheck={false}
              placeholder="/path/to/folder"
              className="h-10 flex-1 rounded-lg border border-hairline bg-surface-2 px-3 font-mono text-sm text-fg placeholder:text-faint focus:border-accent focus:outline-none"
            />
            <Button variant="secondary" onClick={() => load(input)} loading={loading}>Go</Button>
          </div>
          <div className="mt-2 flex flex-wrap items-center gap-0.5 text-xs text-muted">
            {crumbs.map((c, i) => (
              <span key={c.path} className="flex items-center">
                {i > 0 && <IconChevronRight className="size-3 text-faint" />}
                <button onClick={() => load(c.path)} className="no-tap-highlight rounded px-1 py-0.5 hover:bg-surface-2 hover:text-fg">
                  {c.label}
                </button>
              </span>
            ))}
          </div>
        </div>
      </div>

      {/* listing */}
      <div className="scroll-slim min-h-0 flex-1 overflow-y-auto px-4 py-3 sm:px-6">
        <div className="mx-auto max-w-2xl">
          {onMkdir && (
            <div className="mb-2">
              {creating ? (
                <div className="flex items-center gap-2">
                  <input
                    autoFocus
                    value={newName}
                    onChange={(e) => setNewName(e.target.value)}
                    onKeyDown={(e) => e.key === "Enter" && createFolder()}
                    placeholder="New folder name"
                    className="h-9 flex-1 rounded-lg border border-hairline bg-surface-2 px-3 text-sm text-fg placeholder:text-faint focus:border-accent focus:outline-none"
                  />
                  <Button variant="secondary" onClick={createFolder} disabled={!newName.trim()}>Create</Button>
                  <Button variant="ghost" onClick={() => setCreating(false)}>Cancel</Button>
                </div>
              ) : (
                <button
                  onClick={() => setCreating(true)}
                  className="no-tap-highlight flex items-center gap-1.5 rounded-lg px-1 py-1 text-sm text-accent transition-colors hover:text-fg"
                >
                  <IconPlus className="size-4" /> New folder
                </button>
              )}
            </div>
          )}

          {loading && !listing ? (
            <div className="grid place-items-center py-10 text-muted">
              <Spinner className="size-6" />
            </div>
          ) : error ? (
            <Note tone="bad">{error}</Note>
          ) : (
            <ul className="grid gap-0.5">
              {listing?.parent !== "" && listing?.parent != null && (
                <li>
                  <FolderRow name=".." onClick={() => load(listing.parent)} />
                </li>
              )}
              {dirs.map((e) => (
                <li key={e.path}>
                  <FolderRow name={e.name} onClick={() => load(e.path)} />
                </li>
              ))}
              {files.map((e) => (
                <li key={e.path}>
                  <div className="flex items-center gap-3 rounded-lg px-3 py-2.5 text-sm text-faint">
                    <IconFile className="size-4 shrink-0 opacity-50" />
                    <span className="truncate">{e.name}</span>
                  </div>
                </li>
              ))}
              {dirs.length === 0 && files.length === 0 && (
                <li>
                  <p className="rounded-lg px-3 py-6 text-center text-sm text-faint">This folder is empty.</p>
                </li>
              )}
            </ul>
          )}
        </div>
      </div>

      {/* footer: confirm the current folder */}
      <footer className="border-t border-hairline px-4 py-4 sm:px-6">
        <div className="mx-auto flex max-w-2xl items-center justify-between gap-3">
          <p className="min-w-0 flex-1 truncate text-xs text-muted">
            Selected: <span className="font-mono text-fg">{path}</span>
          </p>
          <Button onClick={() => onUse(path)} disabled={loading || !listing}>Use this folder</Button>
        </div>
      </footer>
    </div>
  );
}

// FolderRow is a navigable directory entry in the PathBrowser list.
function FolderRow({ name, onClick }: { name: string; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className="no-tap-highlight flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm text-fg transition-colors hover:bg-surface-2"
    >
      <IconFolder className="size-4 shrink-0 text-accent" />
      <span className="truncate">{name}</span>
    </button>
  );
}

// buildCrumbs turns "/a/b/c" into clickable segments [/, a, b, c] with their
// absolute paths, so the breadcrumb bar can jump to any ancestor.
function buildCrumbs(path: string): { label: string; path: string }[] {
  const crumbs = [{ label: "/", path: "/" }];
  const parts = path.split("/").filter(Boolean);
  let acc = "";
  for (const part of parts) {
    acc += "/" + part;
    crumbs.push({ label: part, path: acc });
  }
  return crumbs;
}

// Step is a numbered section in the New backup page.
function Step({ n, label, children }: { n: number; label: string; children: ReactNode }) {
  return (
    <div>
      <div className="mb-2 flex items-center gap-2.5">
        <span className="grid size-6 shrink-0 place-items-center rounded-full bg-surface-2 text-xs font-semibold text-accent">{n}</span>
        <span className="text-sm font-medium text-fg">{label}</span>
      </div>
      {children}
    </div>
  );
}

function PickerRow({
  value,
  placeholder,
  disabled,
  onClick,
}: {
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
      <span className={cn("min-w-0 flex-1 truncate text-sm", value ? "font-mono text-fg" : "text-faint")}>{value || placeholder}</span>
      <IconChevronRight className="size-4 shrink-0 text-faint" />
    </button>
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
