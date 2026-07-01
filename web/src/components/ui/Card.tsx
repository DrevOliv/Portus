import type { ReactNode } from "react";
import { motion } from "motion/react";
import { cn } from "../../lib/cn";
import { rise } from "../../lib/motion";

// A raised panel. It participates in stagger reveals via the `rise` variant, so
// dropping several <Card>s inside a `stagger` container animates them in turn.
export function Card({
  children,
  className,
  interactive,
}: {
  children: ReactNode;
  className?: string;
  interactive?: boolean;
}) {
  return (
    <motion.section
      variants={rise}
      className={cn(
        "rounded-2xl border border-hairline bg-surface/80 p-5 sm:p-6",
        interactive && "transition-colors hover:border-hairline-2",
        className,
      )}
    >
      {children}
    </motion.section>
  );
}

export function CardHeader({
  title,
  subtitle,
  icon,
  action,
}: {
  title: ReactNode;
  subtitle?: ReactNode;
  icon?: ReactNode;
  action?: ReactNode;
}) {
  return (
    <header className="mb-4 flex items-start justify-between gap-3">
      <div className="flex items-start gap-3">
        {icon && (
          <span className="mt-0.5 grid size-9 shrink-0 place-items-center rounded-xl border border-hairline bg-surface-2 text-accent">
            {icon}
          </span>
        )}
        <div>
          <h2 className="text-base font-semibold tracking-tight text-fg">{title}</h2>
          {subtitle && <p className="mt-0.5 text-sm text-muted">{subtitle}</p>}
        </div>
      </div>
      {action}
    </header>
  );
}
