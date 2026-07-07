import type { ReactNode } from "react";
import { AnimatePresence, motion } from "motion/react";
import { pageVariants, stagger } from "../lib/motion";
import { IconRefresh } from "../components/ui/icons";
import type { Tone } from "../components/ui/Status";
import type { Uplink } from "../lib/types";
import { cn } from "../lib/cn";

// uplinkHealth is the tri-state the whole app uses for the internet indicator:
// green once the router has actually reached the public internet, amber when
// it's linked to a network but has no internet (a dead uplink), red when there's
// no uplink at all. Being on a network is not the same as being online.
export function uplinkHealth(up: Uplink | null): { tone: Tone; label: string; online: boolean } {
  if (!up || up.active === "none") return { tone: "bad", label: "Offline", online: false };
  if (up.captive_portal) return { tone: "warn", label: "Sign-in required", online: false };
  if (!up.internet) return { tone: "warn", label: "No internet", online: false };
  return { tone: "good", label: "Online", online: true };
}

// Page wraps a route's content: it runs the shared enter/exit transition and
// acts as the stagger container so cards inside reveal in sequence.
export function Page({ children }: { children: ReactNode }) {
  return (
    <motion.div
      variants={pageVariants}
      initial="initial"
      animate="animate"
      exit="exit"
      className="mx-auto w-full max-w-3xl"
    >
      <motion.div variants={stagger} initial="initial" animate="animate" className="grid gap-5">
        {children}
      </motion.div>
    </motion.div>
  );
}

export function PageHeader({
  title,
  subtitle,
  onRefresh,
  refreshing,
}: {
  title: string;
  subtitle?: string;
  onRefresh?: () => void;
  refreshing?: boolean;
}) {
  return (
    // Right padding on small screens keeps the header action clear of the fixed
    // power button in the top-right corner.
    <div className="flex items-end justify-between gap-4 pr-14 sm:pr-0">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight text-fg sm:text-3xl">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-muted">{subtitle}</p>}
      </div>
      {onRefresh && (
        <button
          onClick={onRefresh}
          className="no-tap-highlight grid size-10 shrink-0 place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg"
          aria-label="Refresh"
        >
          <IconRefresh className={cn("size-5", refreshing && "animate-spin")} />
        </button>
      )}
    </div>
  );
}

// A labelled value row used inside cards.
export function DataRow({ label, value, mono }: { label: string; value: ReactNode; mono?: boolean }) {
  return (
    <div className="flex items-center justify-between gap-4 py-2.5">
      <span className="text-sm text-muted">{label}</span>
      <span className={cn("text-sm font-medium text-fg", mono && "font-mono text-[13px]")}>{value}</span>
    </div>
  );
}

// UnsavedBadge is the shared "you have edits that aren't saved yet" hint. Pair
// it with a Save button (disabled when not dirty) so the state of every settings
// form reads the same way across the app.
export function UnsavedBadge({ show }: { show: boolean }) {
  return (
    <AnimatePresence>
      {show && (
        <motion.span
          initial={{ opacity: 0, x: -4 }}
          animate={{ opacity: 1, x: 0 }}
          exit={{ opacity: 0, x: -4 }}
          className="inline-flex items-center gap-1.5 text-xs font-medium text-warn"
        >
          <span className="size-1.5 rounded-full bg-warn" />
          Unsaved changes
        </motion.span>
      )}
    </AnimatePresence>
  );
}

// CaptivePortalNote explains a "sign-in page" network and how to get past it.
// The router has no browser, but because it NATs everything behind one uplink,
// a client on its hotspot that completes the portal authorizes the whole router.
// The link points at a plain-HTTP site so the portal reliably intercepts it
// (HTTPS pages can't be redirected, so they'd just fail instead of showing it).
export function CaptivePortalNote() {
  return (
    <div className="rounded-xl border border-warn/30 bg-warn/5 px-4 py-3 text-sm">
      <p className="font-medium text-fg">This network needs you to sign in</p>
      <p className="mt-0.5 text-muted">
        It's a captive-portal network (an accept-terms or login page). Open the sign-in page from a device connected to
        this router's hotspot and complete it — that authorizes the router, and every connected device gets online.
      </p>
      <a
        href="http://neverssl.com"
        target="_blank"
        rel="noopener noreferrer"
        className="no-tap-highlight mt-3 inline-flex h-10 items-center gap-1.5 rounded-full bg-fg px-4 text-sm font-medium text-ink transition-colors hover:bg-white"
      >
        Open sign-in page ↗
      </a>
    </div>
  );
}

// A friendly empty/error state.
export function Note({ children, tone = "muted" }: { children: ReactNode; tone?: "muted" | "bad" }) {
  return (
    <p className={cn("rounded-xl border border-hairline bg-surface-2/50 px-4 py-3 text-sm", tone === "bad" ? "text-bad" : "text-muted")}>
      {children}
    </p>
  );
}
