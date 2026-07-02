import { motion } from "motion/react";
import { cn } from "../../lib/cn";

export type Tone = "good" | "warn" | "bad" | "muted";

const dot: Record<Tone, string> = {
  good: "bg-good",
  warn: "bg-warn",
  bad: "bg-bad",
  muted: "bg-faint",
};

// A status dot with a soft pulsing halo when "live" (e.g. connected/online).
// The halo's opacity starts and ends at 0, so when the loop repeats there's no
// visible pop at the seam (the earlier [0.5 → 0] version snapped back to 0.5).
export function StatusDot({ tone, pulse }: { tone: Tone; pulse?: boolean }) {
  return (
    <span className="relative grid size-2.5 place-items-center">
      {pulse && (
        <motion.span
          className={cn("absolute inline-flex size-2.5 rounded-full", dot[tone])}
          initial={{ scale: 1, opacity: 0 }}
          animate={{ scale: [1, 1.6, 2.6], opacity: [0, 0.45, 0] }}
          transition={{ duration: 2, repeat: Infinity, ease: "easeOut", repeatDelay: 0.2 }}
        />
      )}
      <span className={cn("inline-flex size-2.5 rounded-full", dot[tone])} />
    </span>
  );
}

const pill: Record<Tone, string> = {
  good: "text-good bg-good/10 border-good/20",
  warn: "text-warn bg-warn/10 border-warn/20",
  bad: "text-bad bg-bad/10 border-bad/20",
  muted: "text-muted bg-surface-2 border-hairline",
};

export function StatusPill({
  tone,
  children,
  pulse,
}: {
  tone: Tone;
  children: React.ReactNode;
  pulse?: boolean;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium tracking-tight",
        pill[tone],
      )}
    >
      <StatusDot tone={tone} pulse={pulse} />
      {children}
    </span>
  );
}
