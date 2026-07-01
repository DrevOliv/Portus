import { motion } from "motion/react";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";

// A spring-animated switch. The knob slides via layout animation so it feels
// physical; the track color crossfades between off and accent-on.
export function Toggle({
  checked,
  onChange,
  disabled,
  label,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  label?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        "no-tap-highlight relative inline-flex h-7 w-12 shrink-0 items-center rounded-full border transition-colors disabled:opacity-50",
        checked ? "border-accent bg-accent" : "border-hairline-2 bg-surface-2",
      )}
    >
      <motion.span
        layout
        transition={spring}
        className={cn(
          "absolute size-5 rounded-full bg-white shadow-sm",
          checked ? "right-1" : "left-1",
        )}
      />
    </button>
  );
}
