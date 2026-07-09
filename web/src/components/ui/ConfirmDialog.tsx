import type { ReactNode } from "react";
import { createPortal } from "react-dom";
import { AnimatePresence, motion } from "motion/react";
import { Button } from "./Button";
import { spring } from "../../lib/motion";

// A centered modal that asks the user to confirm a consequential action. Blurs
// and dims the app behind it; Esc / backdrop click cancels.
export function ConfirmDialog({
  open,
  title,
  message,
  confirmLabel = "Confirm",
  cancelLabel = "Cancel",
  danger,
  loading,
  icon,
  onConfirm,
  onCancel,
}: {
  open: boolean;
  title: string;
  message: ReactNode;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
  loading?: boolean;
  icon?: ReactNode;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  // Rendered through a portal to <body>: the dialog is position:fixed, and any
  // ancestor with a transform or filter (e.g. the page-transition wrapper, which
  // animates translateY + blur) would otherwise become its containing block and
  // break the full-viewport overlay.
  return createPortal(
    <AnimatePresence>
      {open && (
        <motion.div
          className="fixed inset-0 z-50 grid place-items-center p-5"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0 }}
          onKeyDown={(e) => e.key === "Escape" && !loading && onCancel()}
        >
          {/* backdrop */}
          <motion.div
            className="absolute inset-0 bg-ink/70 backdrop-blur-sm"
            onClick={() => !loading && onCancel()}
          />
          <motion.div
            role="dialog"
            aria-modal="true"
            initial={{ opacity: 0, scale: 0.94, y: 12 }}
            animate={{ opacity: 1, scale: 1, y: 0 }}
            exit={{ opacity: 0, scale: 0.96, y: 8 }}
            transition={spring}
            className="relative w-full max-w-sm rounded-2xl border border-hairline bg-surface p-6 shadow-glow"
          >
            {icon && (
              <div
                className={
                  "mb-4 grid size-12 place-items-center rounded-2xl border " +
                  (danger ? "border-bad/30 bg-bad/10 text-bad" : "border-hairline bg-surface-2 text-accent")
                }
              >
                {icon}
              </div>
            )}
            <h2 className="text-lg font-semibold tracking-tight text-fg">{title}</h2>
            <p className="mt-1.5 text-sm text-muted">{message}</p>

            <div className="mt-6 flex justify-end gap-3">
              <Button variant="ghost" onClick={onCancel} disabled={loading}>
                {cancelLabel}
              </Button>
              <Button variant={danger ? "danger" : "primary"} onClick={onConfirm} loading={loading} autoFocus>
                {confirmLabel}
              </Button>
            </div>
          </motion.div>
        </motion.div>
      )}
    </AnimatePresence>,
    document.body,
  );
}
