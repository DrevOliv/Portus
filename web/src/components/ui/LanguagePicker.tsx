import { motion } from "motion/react";
import { LANGUAGES, type Lang } from "../../lib/i18n";
import { cn } from "../../lib/cn";
import { spring } from "../../lib/motion";

// An Apple-style language list: a single grouped card of rows, each a language
// in its own name, with a check mark on the selected one. No flags, no sliding
// highlight — just a clean, tappable list like iOS's first-run language screen.
export function LanguagePicker({ value, onChange }: { value: Lang; onChange: (l: Lang) => void }) {
  return (
    <div className="overflow-hidden rounded-xl border border-hairline bg-surface-2 divide-y divide-hairline">
      {LANGUAGES.map((l) => {
        const selected = value === l.code;
        return (
          <button
            key={l.code}
            type="button"
            onClick={() => onChange(l.code)}
            aria-pressed={selected}
            className={cn(
              "no-tap-highlight flex w-full items-center justify-between px-4 py-3 text-left transition-colors",
              selected ? "bg-accent/10" : "hover:bg-hairline/40",
            )}
          >
            <span className={cn("text-sm font-medium", selected ? "text-fg" : "text-muted")}>{l.label}</span>
            {selected && (
              <motion.span
                initial={{ scale: 0, opacity: 0 }}
                animate={{ scale: 1, opacity: 1 }}
                transition={spring}
                className="text-accent"
              >
                <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.4" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M20 6 9 17l-5-5" />
                </svg>
              </motion.span>
            )}
          </button>
        );
      })}
    </div>
  );
}
