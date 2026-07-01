// Shared motion presets so animation feels consistent across the app. Springs
// are soft and quick — the Starlink-ish "calm but alive" feel.
import type { Transition, Variants } from "motion/react";

export const spring: Transition = { type: "spring", stiffness: 380, damping: 32 };
export const softSpring: Transition = { type: "spring", stiffness: 220, damping: 30 };

// Whole-page enter/exit for route transitions.
export const pageVariants: Variants = {
  initial: { opacity: 0, y: 12, filter: "blur(6px)" },
  animate: { opacity: 1, y: 0, filter: "blur(0px)", transition: { duration: 0.4, ease: [0.22, 1, 0.36, 1] } },
  exit: { opacity: 0, y: -8, filter: "blur(6px)", transition: { duration: 0.2 } },
};

// A container that reveals its children one after another.
export const stagger: Variants = {
  animate: { transition: { staggerChildren: 0.06, delayChildren: 0.04 } },
};

// A single item that rises and fades in — pair with `stagger` on the parent.
export const rise: Variants = {
  initial: { opacity: 0, y: 14 },
  animate: { opacity: 1, y: 0, transition: { duration: 0.45, ease: [0.22, 1, 0.36, 1] } },
};
