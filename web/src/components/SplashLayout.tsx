import type { ReactNode } from "react";
import { motion } from "motion/react";
import { Logo } from "./ui/Logo";

// Centered, full-height frame used by the pre-app screens (login + setup). A
// subtle animated aurora sits behind a glass card.
export function SplashLayout({
  children,
  eyebrow,
  title,
  subtitle,
}: {
  children: ReactNode;
  eyebrow?: string;
  title: string;
  subtitle?: string;
}) {
  return (
    <div className="relative flex min-h-dvh flex-col items-center justify-center overflow-hidden px-5 py-10">
      <AuroraOrb />
      <motion.div
        initial={{ opacity: 0, y: 20, filter: "blur(8px)" }}
        animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
        transition={{ duration: 0.6, ease: [0.22, 1, 0.36, 1] }}
        className="relative z-10 w-full max-w-md"
      >
        <div className="mb-8 flex flex-col items-center text-center">
          <div className="mb-5 grid size-16 place-items-center rounded-2xl border border-hairline bg-surface/70 text-accent shadow-glow">
            <Logo className="size-8" />
          </div>
          {eyebrow && (
            <span className="mb-2 text-xs font-medium uppercase tracking-[0.2em] text-faint">
              {eyebrow}
            </span>
          )}
          <h1 className="text-2xl font-semibold tracking-tight text-fg">{title}</h1>
          {subtitle && <p className="mt-2 max-w-sm text-sm text-muted">{subtitle}</p>}
        </div>
        {children}
      </motion.div>
    </div>
  );
}

// A slow-drifting glow blob — pure ambience.
function AuroraOrb() {
  return (
    <motion.div
      aria-hidden
      className="pointer-events-none absolute -top-1/4 size-[42rem] rounded-full opacity-40 blur-[120px]"
      style={{
        background:
          "radial-gradient(circle at center, rgba(77,163,255,0.5), rgba(124,196,255,0.15) 45%, transparent 70%)",
      }}
      animate={{ x: [-40, 40, -40], y: [-20, 30, -20], scale: [1, 1.1, 1] }}
      transition={{ duration: 18, repeat: Infinity, ease: "easeInOut" }}
    />
  );
}
