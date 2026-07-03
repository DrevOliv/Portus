import { forwardRef } from "react";
import type { ButtonHTMLAttributes, ReactNode } from "react";
import { motion } from "motion/react";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";
import { Spinner } from "./Spinner";

type Variant = "primary" | "secondary" | "ghost" | "danger";
type Size = "md" | "lg";

interface ButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "children"> {
  variant?: Variant;
  size?: Size;
  loading?: boolean;
  full?: boolean;
  children: ReactNode;
}

const base =
  "no-tap-highlight relative inline-flex select-none items-center justify-center gap-2 rounded-full font-medium tracking-tight transition-colors disabled:cursor-not-allowed disabled:opacity-50";

const variants: Record<Variant, string> = {
  // The signature Starlink white pill.
  primary: "bg-fg text-ink hover:bg-white",
  secondary: "bg-surface-2 text-fg hover:bg-hairline-2 border border-hairline",
  ghost: "text-muted hover:text-fg hover:bg-surface-2",
  danger: "bg-bad/15 text-bad hover:bg-bad/25 border border-bad/30",
};

const sizes: Record<Size, string> = {
  md: "h-11 px-5 text-sm",
  lg: "h-13 px-7 text-base",
};

// A pill button with a tactile press (scale) and an inline loading state.
export const Button = forwardRef<HTMLButtonElement, ButtonProps>(function Button(
  { variant = "primary", size = "md", loading, full, className, children, disabled, ...rest },
  ref,
) {
  return (
    <motion.button
      ref={ref}
      whileTap={{ scale: 0.96 }}
      transition={spring}
      disabled={disabled || loading}
      className={cn(base, variants[variant], sizes[size], full && "w-full", className)}
      {...(rest as object)}
    >
      {loading && <Spinner className="size-4" />}
      {/* inline-flex (not a plain inline span) keeps an icon + label on one
          centered row instead of letting the icon wrap above the text. */}
      <span className={cn("inline-flex items-center gap-2", loading && "opacity-80")}>{children}</span>
    </motion.button>
  );
});
