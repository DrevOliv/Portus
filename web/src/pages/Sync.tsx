import { motion } from "motion/react";
import { Card } from "../components/ui/Card";
import { IconSync } from "../components/ui/icons";
import { rise } from "../lib/motion";
import { Page, PageHeader } from "./common";

// Placeholder for the upcoming rsync / file-sync feature. Built as its own page
// now so the nav slot and route already exist — wiring the backend later is a
// drop-in, no restructuring.
export function Sync() {
  return (
    <Page>
      <PageHeader title="Sync" subtitle="Back up and mirror data to and from the Pi." />
      <Card>
        <div className="flex flex-col items-center py-10 text-center">
          <motion.span
            variants={rise}
            className="grid size-16 place-items-center rounded-2xl border border-hairline bg-surface-2 text-accent"
          >
            <motion.span
              animate={{ rotate: 360 }}
              transition={{ duration: 8, repeat: Infinity, ease: "linear" }}
            >
              <IconSync className="size-7" />
            </motion.span>
          </motion.span>
          <h2 className="mt-5 text-lg font-semibold tracking-tight text-fg">rsync is on the way</h2>
          <p className="mt-1 max-w-sm text-sm text-muted">
            Soon you'll be able to schedule rsync jobs — mirror folders to a NAS, pull backups onto
            the Pi, and watch transfers here in real time.
          </p>
          <span className="mt-5 rounded-full border border-hairline bg-surface-2 px-3 py-1 text-xs font-medium text-faint">
            Coming soon
          </span>
        </div>
      </Card>
    </Page>
  );
}
