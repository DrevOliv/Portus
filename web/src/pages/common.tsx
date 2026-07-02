import type { ReactNode } from "react";
import { motion } from "motion/react";
import { pageVariants, stagger } from "../lib/motion";
import { IconRefresh } from "../components/ui/icons";
import { cn } from "../lib/cn";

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

// A friendly empty/error state.
export function Note({ children, tone = "muted" }: { children: ReactNode; tone?: "muted" | "bad" }) {
  return (
    <p className={cn("rounded-xl border border-hairline bg-surface-2/50 px-4 py-3 text-sm", tone === "bad" ? "text-bad" : "text-muted")}>
      {children}
    </p>
  );
}
