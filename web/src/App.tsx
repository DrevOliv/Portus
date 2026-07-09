import { useCallback, useEffect, useState } from "react";
import {
  BrowserRouter,
  Navigate,
  Route,
  Routes,
  useLocation,
} from "react-router-dom";
import { motion } from "motion/react";
import { api } from "./lib/api";
import type { SetupStatus } from "./lib/types";
import { Logo } from "./components/ui/Logo";
import { ToastProvider } from "./components/ui/Toast";
import { AppShell } from "./components/AppShell";
import { UpdatesProvider } from "./components/UpdatesProvider";
import { Login } from "./pages/Login";
import { SetupWizard } from "./pages/setup/SetupWizard";
import { Overview } from "./pages/Overview";
import { Internet } from "./pages/Internet";
import { Backup } from "./pages/Backup";
import { AccessPoint } from "./pages/AccessPoint";
import { Tailscale } from "./pages/Tailscale";
import { Settings } from "./pages/Settings";

// The app has three top-level phases, decided at boot from two endpoints:
//   setup  → device not configured yet (first boot)
//   login  → configured, but no valid session
//   app    → authenticated: the full dashboard
type Phase =
  | { kind: "loading" }
  | { kind: "setup"; status: SetupStatus }
  | { kind: "login" }
  | { kind: "app" }
  | { kind: "error"; message: string };

export default function App() {
  const [phase, setPhase] = useState<Phase>({ kind: "loading" });

  // bootstrap decides which phase to show. Called on mount, and again after
  // setup/login/logout so the app re-evaluates without a full page reload.
  //
  // The public session endpoint carries both setup + auth state, so we probe it
  // first. Only when setup isn't finished do we fetch the wizard's detailed
  // status — which is exactly when that endpoint is reachable without a session.
  const bootstrap = useCallback(async () => {
    try {
      const { authenticated, setup_complete } = await api.auth.session();
      if (!setup_complete) {
        setPhase({ kind: "setup", status: await api.setup.status() });
        return;
      }
      setPhase({ kind: authenticated ? "app" : "login" });
    } catch (e) {
      setPhase({ kind: "error", message: e instanceof Error ? e.message : "Cannot reach the router" });
    }
  }, []);

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  // A 401 from any API call means the session lapsed — return to login.
  useEffect(() => {
    const onUnauthorized = () => setPhase((p) => (p.kind === "app" ? { kind: "login" } : p));
    window.addEventListener("pr:unauthorized", onUnauthorized);
    return () => window.removeEventListener("pr:unauthorized", onUnauthorized);
  }, []);

  // Keying the motion.div by phase remounts it on a phase change, replaying the
  // fade-in. We deliberately do NOT wrap this in <AnimatePresence mode="wait">:
  // that holds the outgoing phase mounted until its exit finishes, and the big
  // authed tree's nested layout/height animations can deadlock that exit under
  // StrictMode — which left the screen blank (e.g. app→login after a redeploy
  // logs you out) until a hard refresh. Enter-only can't hang.
  return (
    <ToastProvider>
      <motion.div key={phase.kind} initial={{ opacity: 0 }} animate={{ opacity: 1 }} transition={{ duration: 0.25 }}>
        {phase.kind === "loading" && <BootSplash />}
        {phase.kind === "error" && <ErrorSplash message={phase.message} onRetry={bootstrap} />}
        {phase.kind === "setup" && <SetupWizard status={phase.status} onComplete={bootstrap} />}
        {phase.kind === "login" && <Login onSuccess={bootstrap} />}
        {phase.kind === "app" && <AuthedApp onLogout={bootstrap} />}
      </motion.div>
    </ToastProvider>
  );
}

// The authenticated app: router + shell, with animated route transitions.
function AuthedApp({ onLogout }: { onLogout: () => void }) {
  return (
    <BrowserRouter>
      <UpdatesProvider>
        <AppShell>
          <AnimatedRoutes onLogout={onLogout} />
        </AppShell>
      </UpdatesProvider>
    </BrowserRouter>
  );
}

// Keying <Routes> by pathname remounts the matched page on navigation, so each
// page replays its own enter animation (see the Page wrapper). We deliberately
// do NOT wrap this in <AnimatePresence mode="wait">: that pattern can deadlock
// under React StrictMode (the incoming route stays stuck at its initial opacity
// or never mounts because the outgoing page's exit never resolves), which left
// pages showing up blank. Enter-only can't hang.
function AnimatedRoutes({ onLogout }: { onLogout: () => void }) {
  const location = useLocation();
  return (
    <Routes location={location} key={location.pathname}>
      <Route path="/" element={<Overview />} />
      <Route path="/wifi" element={<Internet />} />
      <Route path="/backup" element={<Backup />} />
      <Route path="/hotspot" element={<AccessPoint />} />
      <Route path="/tailscale" element={<Tailscale />} />
      <Route path="/settings" element={<Settings onLogout={onLogout} />} />
      {/* Sync was renamed Backup — redirect any stale links. */}
      <Route path="/sync" element={<Navigate to="/backup" replace />} />
      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}

function BootSplash() {
  return (
    <div className="grid min-h-dvh place-items-center">
      <motion.div
        animate={{ opacity: [0.4, 1, 0.4] }}
        transition={{ duration: 1.6, repeat: Infinity, ease: "easeInOut" }}
        className="text-accent"
      >
        <Logo className="size-10" animate={false} />
      </motion.div>
    </div>
  );
}

function ErrorSplash({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div className="grid min-h-dvh place-items-center px-6 text-center">
      <div>
        <p className="text-lg font-semibold text-fg">Can't reach the router</p>
        <p className="mt-1 text-sm text-muted">{message}</p>
        <button
          onClick={onRetry}
          className="no-tap-highlight mt-5 rounded-full bg-fg px-5 py-2.5 text-sm font-medium text-ink"
        >
          Try again
        </button>
      </div>
    </div>
  );
}
