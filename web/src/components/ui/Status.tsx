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
export function StatusDot({ tone, pulse }: { tone: Tone; pulse?: boolean }) {
  return (
    <span className="relative grid size-2.5 place-items-center">
      {pulse && (
        <motion.span
          className={cn("absolute inline-flex size-2.5 rounded-full", dot[tone])}
          animate={{ scale: [1, 2.4], opacity: [0.5, 0] }}
          transition={{ duration: 1.8, repeat: Infinity, ease: "easeOut" }}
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
