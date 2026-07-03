import { useCallback, useEffect, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { spring } from "../lib/motion";
import { cn } from "../lib/cn";
import type { BrowseListing } from "../lib/types";
import { Button } from "./ui/Button";
import { Spinner } from "./ui/Spinner";
import { IconArrow, IconFolder, IconPlus, IconX } from "./ui/icons";

// FolderPicker is a modal directory browser used for both sides of a backup:
// the local source (browse) and the remote destination (browse + create). It's
// transport-agnostic — the caller supplies `browse` (and optionally `onMkdir`),
// so the same UI serves the filesystem and the SSH server.
export function FolderPicker({
  open,
  title,
  subtitle,
  initialPath,
  browse,
  onMkdir,
  onPick,
  onClose,
}: {
  open: boolean;
  title: string;
  subtitle?: string;
  initialPath: string;
  browse: (path: string) => Promise<BrowseListing>;
  onMkdir?: (path: string) => Promise<unknown>;
  onPick: (path: string) => void;
  onClose: () => void;
}) {
  const [listing, setListing] = useState<BrowseListing | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [newName, setNewName] = useState("");

  const load = useCallback(
    async (path: string) => {
      setLoading(true);
      setError(null);
      try {
        setListing(await browse(path));
      } catch (e) {
        setError(e instanceof Error ? e.message : "Could not read this folder");
      } finally {
        setLoading(false);
      }
    },
    [browse],
  );

  // (Re)load whenever the picker opens.
  useEffect(() => {
    if (open) {
      setCreating(false);
      setNewName("");
      void load(initialPath || "/");
    }
  }, [open, initialPath, load]);

  const current = listing?.path ?? initialPath;

  async function createFolder() {
    const name = newName.trim();
    if (!name || !onMkdir) return;
    const joined = current.replace(/\/$/, "") + "/" + name;
    setLoading(true);
    try {
      await onMkdir(joined);
      setCreating(false);
      setNewName("");
      await load(joined); // step into the folder we just made
    } catch (e) {
      setError(e instanceof Error ? e.message : "Could not create folder");
      setLoading(false);
    }
  }

  return (
    <AnimatePresence>
      {open && (
        <motion.div
          className="fixed inset-0 z-50 grid place-items-center p-4"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onKeyDown={(e) => e.key === "Escape" && onClose()}
        >
          <motion.div className="absolute inset-0 bg-ink/70 backdrop-blur-sm" onClick={onClose} />
          <motion.div
            role="dialog"
            aria-modal="true"
            initial={{ opacity: 0, scale: 0.96, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.97, y: 8 }}
            transition={spring}
            className="relative flex h-[70vh] max-h-[560px] w-full max-w-md flex-col overflow-hidden rounded-2xl border border-hairline bg-surface shadow-glow"
          >
            {/* header */}
            <div className="flex items-start justify-between gap-3 border-b border-hairline p-5">
              <div className="min-w-0">
                <h2 className="text-base font-semibold tracking-tight text-fg">{title}</h2>
                {subtitle && <p className="mt-0.5 text-sm text-muted">{subtitle}</p>}
                <p className="mt-1 truncate font-mono text-xs text-faint" title={current}>
                  {current}
                </p>
              </div>
              <button
                onClick={onClose}
                aria-label="Close"
                className="no-tap-highlight grid size-8 shrink-0 place-items-center rounded-full text-faint transition-colors hover:text-fg"
              >
                <IconX className="size-4" />
              </button>
            </div>

            {/* toolbar: up + new folder */}
            <div className="flex items-center gap-2 border-b border-hairline px-3 py-2">
              <button
                onClick={() => listing?.parent && load(listing.parent)}
                disabled={!listing?.parent || loading}
                className="no-tap-highlight flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm text-muted transition-colors hover:text-fg disabled:opacity-40"
              >
                <IconArrow className="size-4 rotate-180" />
                Up
              </button>
              <div className="flex-1" />
              {onMkdir && (
                <button
                  onClick={() => setCreating((v) => !v)}
                  className="no-tap-highlight flex items-center gap-1.5 rounded-lg px-2.5 py-1.5 text-sm text-accent transition-colors hover:text-fg"
                >
                  <IconPlus className="size-4" />
                  New folder
                </button>
              )}
            </div>

            {/* inline new-folder input */}
            <AnimatePresence initial={false}>
              {creating && onMkdir && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  className="border-b border-hairline"
                >
                  <div className="flex items-center gap-2 p-3">
                    <input
                      autoFocus
                      value={newName}
                      onChange={(e) => setNewName(e.target.value)}
                      onKeyDown={(e) => e.key === "Enter" && createFolder()}
                      placeholder="Folder name"
                      className="h-10 flex-1 rounded-lg border border-hairline bg-surface-2 px-3 text-sm text-fg placeholder:text-faint focus:border-accent focus:outline-none"
                    />
                    <Button size="md" onClick={createFolder} disabled={!newName.trim()}>
                      Create
                    </Button>
                  </div>
                </motion.div>
              )}
            </AnimatePresence>

            {/* listing */}
            <div className="scroll-slim min-h-0 flex-1 overflow-y-auto p-2">
              {loading && !listing ? (
                <div className="grid h-full place-items-center text-muted">
                  <Spinner className="size-6" />
                </div>
              ) : error ? (
                <p className="m-3 rounded-xl border border-hairline bg-surface-2/50 px-4 py-3 text-sm text-bad">
                  {error}
                </p>
              ) : listing && listing.entries.length === 0 ? (
                <p className="m-3 rounded-xl border border-hairline bg-surface-2/50 px-4 py-3 text-sm text-muted">
                  This folder is empty.
                </p>
              ) : (
                <ul className="grid gap-0.5">
                  {listing?.entries.map((entry) => (
                    <li key={entry.path}>
                      <button
                        onClick={() => entry.is_dir && load(entry.path)}
                        disabled={!entry.is_dir}
                        className={cn(
                          "no-tap-highlight flex w-full items-center gap-3 rounded-lg px-3 py-2.5 text-left text-sm transition-colors",
                          entry.is_dir ? "text-fg hover:bg-surface-2" : "text-faint",
                        )}
                      >
                        <IconFolder
                          className={cn("size-4 shrink-0", entry.is_dir ? "text-accent" : "opacity-30")}
                        />
                        <span className="truncate">{entry.name}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>

            {/* footer: pick current folder */}
            <div className="flex items-center justify-between gap-3 border-t border-hairline p-4">
              <Button variant="ghost" onClick={onClose}>
                Cancel
              </Button>
              <Button onClick={() => onPick(current)} disabled={loading || !listing}>
                Select this folder
              </Button>
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>
  );
}
