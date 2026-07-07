import { motion } from "motion/react";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";
import { Spinner } from "./Spinner";

// A spring-animated switch. The knob slides via layout animation so it feels
// physical; the track color crossfades between off and accent-on.
//
// While `loading`, the knob shows a spinner and the switch stays in its current
// position — it only moves once the caller flips `checked` after the server
// confirms, so a toggle never lies about state mid-request.
export function Toggle({
  checked,
  onChange,
  disabled,
  loading,
  label,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  loading?: boolean;
  label?: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-busy={loading}
      aria-label={label}
      disabled={disabled || loading}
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
          "absolute grid size-5 place-items-center rounded-full bg-white shadow-sm",
          checked ? "right-1" : "left-1",
        )}
      >
        {loading && <Spinner className="size-3 text-ink" />}
      </motion.span>
    </button>
  );
}
