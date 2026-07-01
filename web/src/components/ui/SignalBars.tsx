import { motion } from "motion/react";
import { cn } from "../../lib/cn";

// Four bars that fill according to signal strength (0–100). Bars grow in with a
// tiny stagger the first time they mount.
export function SignalBars({ signal, className }: { signal: number; className?: string }) {
  const level = Math.max(0, Math.min(4, Math.round((signal / 100) * 4)));
  const heights = ["h-1.5", "h-2.5", "h-3.5", "h-4.5"];
  return (
    <span className={cn("inline-flex items-end gap-0.5", className)} aria-label={`Signal ${signal}%`}>
      {[0, 1, 2, 3].map((i) => (
        <motion.span
          key={i}
          initial={{ scaleY: 0.2, opacity: 0 }}
          animate={{ scaleY: 1, opacity: 1 }}
          transition={{ delay: i * 0.05, type: "spring", stiffness: 400, damping: 24 }}
          style={{ transformOrigin: "bottom" }}
          className={cn(
            "w-1 rounded-full",
            heights[i],
            i < level ? "bg-accent" : "bg-hairline-2",
          )}
        />
      ))}
    </span>
  );
}
