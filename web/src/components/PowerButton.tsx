import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { ConfirmDialog } from "./ui/ConfirmDialog";
import { IconPower } from "./ui/icons";
import { useToast } from "./ui/Toast";
import { api, ApiError } from "../lib/api";

// A red power button pinned top-right. Tapping it asks for confirmation, then
// powers off the Pi and shows a terminal "powering off" screen (the daemon dies
// with the machine, so there's nothing to return to).
export function PowerButton() {
  const toast = useToast();
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [off, setOff] = useState(false);

  async function shutdown() {
    setBusy(true);
    try {
      await api.system.shutdown();
      setOff(true);
    } catch (e) {
      // A dropped connection as the Pi powers off isn't a real failure — only a
      // server-side error (the request was answered with an error) is.
      if (e instanceof ApiError) {
        toast.error(e.message);
        setBusy(false);
        return;
      }
      setOff(true);
    }
  }

  return (
    <>
      <motion.button
        onClick={() => setAsking(true)}
        whileTap={{ scale: 0.92 }}
        aria-label="Shut down"
        title="Shut down the Raspberry Pi"
        className="no-tap-highlight fixed right-4 top-[calc(1rem+env(safe-area-inset-top))] z-40 grid size-11 place-items-center rounded-full border border-bad/30 bg-bad/15 text-bad shadow-glow backdrop-blur transition-colors hover:bg-bad/25"
      >
        <IconPower className="size-5" />
      </motion.button>

      <ConfirmDialog
        open={asking}
        danger
        icon={<IconPower className="size-6" />}
        title="Turn off the Raspberry Pi?"
        message="The router will power down and go offline. You'll need to unplug and replug it (or press its power button) to turn it back on."
        confirmLabel="Turn off"
        loading={busy}
        onConfirm={shutdown}
        onCancel={() => setAsking(false)}
      />

      <AnimatePresence>
        {off && (
          <motion.div
            className="fixed inset-0 z-[60] grid place-items-center bg-ink px-6 text-center"
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
          >
            <div className="flex flex-col items-center">
              <motion.div
                animate={{ opacity: [1, 0.3, 1] }}
                transition={{ duration: 1.6, repeat: Infinity, ease: "easeInOut" }}
                className="grid size-16 place-items-center rounded-2xl border border-bad/30 bg-bad/10 text-bad"
              >
                <IconPower className="size-8" />
              </motion.div>
              <h2 className="mt-5 text-xl font-semibold tracking-tight text-fg">Powering off…</h2>
              <p className="mt-1.5 max-w-xs text-sm text-muted">
                It's safe to unplug the Pi once its on-board LED stops blinking.
              </p>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </>
  );
}
