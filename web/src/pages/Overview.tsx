import { useCallback } from "react";
import { Link } from "react-router-dom";
import { motion } from "motion/react";
import { Card } from "../components/ui/Card";
import { StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { IconArrow, IconBroadcast, IconGlobe, IconShield, IconWifi } from "../components/ui/icons";
import { rise } from "../lib/motion";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { Page, PageHeader } from "./common";

// The overview aggregates the two status endpoints into a hero + a grid of
// quick-status cards that deep-link into each section.
export function Overview() {
  const fetchAll = useCallback(
    () => Promise.all([api.status(), api.tailscale.status().catch(() => null)]),
    [],
  );
  const { data, refresh, refreshing } = usePolling(fetchAll, 8000);
  const [sys, ts] = data ?? [null, null];

  const online = sys?.upstream != null; // configured; liveness is best-effort
  const upstreamLabel = sys
    ? sys.upstream.mode === "ethernet"
      ? "Ethernet"
      : `Wi-Fi · ${sys.upstream.iface || "—"}`
    : "…";

  const tsTone: Tone = ts?.online ? "good" : ts?.backend_state === "NeedsLogin" ? "warn" : "muted";
  const tsLabel = ts ? (ts.online ? "Connected" : ts.backend_state) : "Unknown";

  return (
    <Page>
      <PageHeader title="Overview" subtitle="Everything at a glance." onRefresh={refresh} refreshing={refreshing} />

      {/* Hero */}
      <motion.div
        variants={rise}
        className="relative overflow-hidden rounded-2xl border border-hairline bg-surface/80 p-6 sm:p-8"
      >
        <div className="pointer-events-none absolute -right-16 -top-16 size-56 rounded-full bg-accent/10 blur-3xl" />
        <div className="relative flex items-center gap-2">
          <StatusPill tone={online ? "good" : "warn"} pulse={online}>
            {online ? "Router online" : "Setting up"}
          </StatusPill>
        </div>
        <p className="relative mt-4 text-3xl font-semibold tracking-tight text-fg sm:text-4xl">
          {sys?.ap.ssid || "Portable Router"}
        </p>
        <p className="relative mt-1 text-sm text-muted">
          Broadcasting on {sys?.ap.iface || "—"} · Internet via {upstreamLabel}
        </p>
      </motion.div>

      {/* Quick cards */}
      <div className="grid gap-5 sm:grid-cols-2">
        <QuickCard
          to="/wifi"
          icon={<IconGlobe />}
          title="Internet"
          value={upstreamLabel}
          pill={<StatusPill tone={online ? "good" : "muted"}>{online ? "Up" : "—"}</StatusPill>}
        />
        <QuickCard
          to="/hotspot"
          icon={<IconBroadcast />}
          title="Hotspot"
          value={sys?.ap.ssid || "—"}
          pill={
            <StatusPill tone={sys?.ap.running ? "good" : "muted"} pulse={sys?.ap.running}>
              {sys ? (sys.ap.running ? "Broadcasting" : "Stopped") : "…"}
            </StatusPill>
          }
        />
        <QuickCard
          to="/tailscale"
          icon={<IconShield />}
          title="Tailscale"
          value={ts?.self || "Not connected"}
          pill={<StatusPill tone={tsTone} pulse={ts?.online}>{tsLabel}</StatusPill>}
        />
        <QuickCard
          to="/wifi"
          icon={<IconWifi />}
          title="Nearby networks"
          value="Scan & connect"
          pill={<StatusPill tone="muted">Manage</StatusPill>}
        />
      </div>
    </Page>
  );
}

function QuickCard({
  to,
  icon,
  title,
  value,
  pill,
}: {
  to: string;
  icon: React.ReactNode;
  title: string;
  value: string;
  pill: React.ReactNode;
}) {
  return (
    <motion.div variants={rise}>
      <Link to={to} className="no-tap-highlight group block">
        <Card interactive className="h-full">
          <div className="flex items-start justify-between">
            <span className="grid size-10 place-items-center rounded-xl border border-hairline bg-surface-2 text-accent">
              {icon}
            </span>
            {pill}
          </div>
          <p className="mt-4 text-sm text-muted">{title}</p>
          <div className="mt-0.5 flex items-center justify-between gap-2">
            <span className="truncate text-lg font-medium tracking-tight text-fg">{value}</span>
            <IconArrow className="size-5 shrink-0 text-faint transition-transform group-hover:translate-x-0.5 group-hover:text-fg" />
          </div>
        </Card>
      </Link>
    </motion.div>
  );
}
