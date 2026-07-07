import type { ReactNode } from "react";
import { motion } from "motion/react";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";
import { Spinner } from "./Spinner";

// A large, tappable choice card with an animated selection ring + check. Used
// for either/or decisions (Ethernet vs Wi-Fi, exit nodes, ...). While `loading`
// the trailing circle shows a spinner, so a card that kicks off a request gives
// immediate feedback instead of looking inert.
export function OptionCard({
  selected,
  onSelect,
  icon,
  title,
  desc,
  disabled,
  loading,
}: {
  selected: boolean;
  onSelect: () => void;
  icon?: ReactNode;
  title: string;
  desc?: string;
  disabled?: boolean;
  loading?: boolean;
}) {
  return (
    <motion.button
      type="button"
      onClick={onSelect}
      disabled={disabled || loading}
      whileTap={disabled || loading ? undefined : { scale: 0.98 }}
      transition={spring}
      className={cn(
        "no-tap-highlight relative flex w-full items-start gap-3 rounded-xl border p-4 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-40",
        selected ? "border-accent bg-accent/10" : "border-hairline bg-surface-2 hover:border-hairline-2",
      )}
    >
      {icon && (
        <span className={cn("mt-0.5 grid size-9 shrink-0 place-items-center rounded-lg", selected ? "text-accent" : "text-muted")}>
          {icon}
        </span>
      )}
      <span className="flex-1">
        <span className="block font-medium tracking-tight text-fg">{title}</span>
        {desc && <span className="mt-0.5 block text-sm text-muted">{desc}</span>}
      </span>
      <span
        className={cn(
          "mt-1 grid size-5 shrink-0 place-items-center rounded-full border transition-colors",
          selected && !loading ? "border-accent bg-accent text-ink" : "border-hairline-2",
        )}
      >
        {loading && <Spinner className="size-3 text-muted" />}
        {!loading && selected && (
          <motion.svg
            width="12"
            height="12"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="3.5"
            strokeLinecap="round"
            strokeLinejoin="round"
            initial={{ scale: 0 }}
            animate={{ scale: 1 }}
            transition={spring}
          >
            <path d="M20 6 9 17l-5-5" />
          </motion.svg>
        )}
      </span>
    </motion.button>
  );
}
