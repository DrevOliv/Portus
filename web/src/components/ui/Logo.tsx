import { motion } from "motion/react";
import { cn } from "../../lib/cn";

// A small "signal arc" mark — three broadcasting arcs over a dot. Arcs draw
// themselves in on mount for a bit of life on the login/setup splash.
export function Logo({ className, animate = true }: { className?: string; animate?: boolean }) {
  const draw = animate
    ? {
        initial: { pathLength: 0, opacity: 0 },
        animate: { pathLength: 1, opacity: 1 },
      }
    : {};
  return (
    <svg viewBox="0 0 32 32" fill="none" className={cn("size-8", className)} aria-hidden>
      <motion.path
        d="M6 18a14 14 0 0 1 20 0"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
        {...draw}
        transition={{ duration: 0.6, delay: 0.05 }}
      />
      <motion.path
        d="M10 22a9 9 0 0 1 12 0"
        stroke="currentColor"
        strokeWidth="2.2"
        strokeLinecap="round"
        {...draw}
        transition={{ duration: 0.6, delay: 0.15 }}
      />
      <motion.circle
        cx="16"
        cy="26"
        r="2.2"
        fill="currentColor"
        initial={animate ? { scale: 0, opacity: 0 } : false}
        animate={animate ? { scale: 1, opacity: 1 } : undefined}
        transition={{ type: "spring", stiffness: 500, damping: 20, delay: 0.3 }}
      />
    </svg>
  );
}

// Full wordmark used in nav + splash headers.
export function Wordmark({ className }: { className?: string }) {
  return (
    <span className={cn("inline-flex items-center gap-2.5", className)}>
      <Logo className="size-6 text-accent" animate={false} />
      <span className="text-sm font-semibold tracking-tight text-fg">
        Portable<span className="text-muted"> Router</span>
      </span>
    </span>
  );
}
