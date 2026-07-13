import { forwardRef, useId, useState } from "react";
import type { InputHTMLAttributes, ReactNode } from "react";
import { AnimatePresence, motion } from "motion/react";
import { cn } from "../../lib/cn";

const inputBase =
  "h-12 w-full rounded-xl border border-hairline bg-surface-2 px-4 text-fg placeholder:text-faint transition-colors focus:border-accent focus:outline-none";

interface FieldProps extends InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  hint?: string;
  error?: string | null;
  right?: ReactNode;
  // When set, drives the border colour via inline style (any CSS color). Inline
  // styles beat the focus/hairline classes, so this wins in every state — used
  // for the live validity animation (red → green → blue) on the AP password.
  borderColor?: string;
}

// A labelled text input with hint + animated error line. Used everywhere so
// forms stay visually consistent.
export const Field = forwardRef<HTMLInputElement, FieldProps>(function Field(
  { label, hint, error, right, className, id, borderColor, style, ...rest },
  ref,
) {
  const autoId = useId();
  const inputId = id ?? autoId;
  return (
    <div className="w-full">
      {label && (
        <label htmlFor={inputId} className="mb-1.5 block text-sm font-medium text-muted">
          {label}
        </label>
      )}
      <div className="relative">
        <input
          id={inputId}
          ref={ref}
          className={cn(inputBase, right ? "pr-12" : "", error && !borderColor && "border-bad focus:border-bad", className)}
          style={borderColor ? { ...style, borderColor } : style}
          {...rest}
        />
        {right && <div className="absolute inset-y-0 right-1.5 flex items-center">{right}</div>}
      </div>
      {/* popLayout, not "wait": the incoming hint/error renders immediately so a
          stuck exit animation can never blank the slot (see App.tsx). */}
      <AnimatePresence initial={false} mode="popLayout">
        {error ? (
          <motion.p
            key="err"
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: "auto" }}
            exit={{ opacity: 0, height: 0 }}
            className="mt-1.5 text-sm text-bad"
          >
            {error}
          </motion.p>
        ) : hint ? (
          <p key="hint" className="mt-1.5 text-sm text-faint">
            {hint}
          </p>
        ) : null}
      </AnimatePresence>
    </div>
  );
});

// Password field with a show/hide toggle built in.
export const PasswordField = forwardRef<HTMLInputElement, FieldProps>(function PasswordField(
  props,
  ref,
) {
  const [show, setShow] = useState(false);
  return (
    <Field
      ref={ref}
      type={show ? "text" : "password"}
      right={
        <button
          type="button"
          onClick={() => setShow((v) => !v)}
          className="no-tap-highlight grid size-9 place-items-center rounded-lg text-faint transition-colors hover:text-fg"
          aria-label={show ? "Hide password" : "Show password"}
          tabIndex={-1}
        >
          {show ? <EyeOff /> : <Eye />}
        </button>
      }
      {...props}
    />
  );
});

function Eye() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
      <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="12" cy="12" r="3" />
    </svg>
  );
}
function EyeOff() {
  return (
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
      <path d="M3 3l18 18M10.6 10.7a2 2 0 002.8 2.8M9.9 4.2A10.9 10.9 0 0112 4c6.5 0 10 7 10 7a17.6 17.6 0 01-3.4 4.2M6.1 6.2A17.6 17.6 0 002 12s3.5 7 10 7a10.9 10.9 0 004.1-.8" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}
