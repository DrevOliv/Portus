import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { Toggle } from "../components/ui/Toggle";
import { OptionCard } from "../components/ui/OptionCard";
import { StatusPill } from "../components/ui/Status";
import type { Tone } from "../components/ui/Status";
import { IconGlobe, IconShield } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { Note, Page, PageHeader } from "./common";

// The Tailscale page: mirrors the backend's LocalAPI surface — connect/login,
// bring up/down, pick an exit node, accept subnet routes.
export function Tailscale() {
  const toast = useToast();
  const { data: ts, refresh, refreshing } = usePolling(api.tailscale.status, 6000);
  const [busy, setBusy] = useState<string | null>(null);
  // The backend doesn't echo accept-routes in status, so track it locally; the
  // set call is idempotent, so an out-of-sync default is harmless.
  const [acceptRoutes, setAcceptRoutes] = useState(false);

  const needsLogin = ts?.backend_state === "NeedsLogin" || (!ts?.online && !ts?.self);
  const running = ts?.backend_state === "Running";
  const tone: Tone = ts?.online ? "good" : needsLogin ? "warn" : "muted";

  async function run(name: string, fn: () => Promise<unknown>, ok?: string) {
    setBusy(name);
    try {
      await fn();
      if (ok) toast.success(ok);
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Action failed");
    } finally {
      setBusy(null);
    }
  }

  async function login() {
    setBusy("login");
    try {
      const { auth_url } = await api.tailscale.login();
      if (auth_url) {
        window.open(auth_url, "_blank", "noopener");
        toast.show("Opened Tailscale login in a new tab.");
      } else {
        toast.success("Already logged in.");
      }
      await refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Login failed");
    } finally {
      setBusy(null);
    }
  }

  return (
    <Page>
      <PageHeader title="Tailscale" subtitle="Reach this router from anywhere on your tailnet." onRefresh={refresh} refreshing={refreshing} />

      <Card>
        <CardHeader
          icon={<IconShield />}
          title="Connection"
          subtitle={ts?.self ? `This node: ${ts.self}` : "Not yet connected to a tailnet."}
          action={<StatusPill tone={tone} pulse={ts?.online}>{ts ? (ts.online ? "Online" : ts.backend_state) : "…"}</StatusPill>}
        />

        {needsLogin ? (
          <>
            <Note>Sign in with Tailscale to add this router to your private network.</Note>
            <Button className="mt-4" onClick={login} loading={busy === "login"}>
              Connect Tailscale
            </Button>
          </>
        ) : (
          <>
            <div className="flex items-center justify-between rounded-xl border border-hairline bg-surface-2 px-4 py-3">
              <div>
                <p className="text-sm font-medium text-fg">Tailscale is {running ? "up" : "down"}</p>
                <p className="text-sm text-muted">Toggle the tunnel without signing out.</p>
              </div>
              <Toggle
                checked={running}
                disabled={busy === "running"}
                onChange={(v) =>
                  run("running", () => (v ? api.tailscale.up() : api.tailscale.down()), v ? "Tailscale up" : "Tailscale down")
                }
              />
            </div>
            <div className="mt-4 flex justify-end">
              <Button variant="ghost" onClick={() => run("logout", api.tailscale.logout, "Logged out of Tailscale")} loading={busy === "logout"}>
                Log out
              </Button>
            </div>
          </>
        )}
      </Card>

      {ts && !needsLogin && (
        <Card>
          <CardHeader icon={<IconGlobe />} title="Exit node" subtitle="Route all internet traffic through a peer." />
          <div className="grid gap-2.5">
            <OptionCard
              selected={!ts.exit_node}
              onSelect={() => run("exit", () => api.tailscale.setExitNode(""), "Exit node cleared")}
              title="No exit node"
              desc="Use this router's own internet connection."
            />
            <AnimatePresence initial={false}>
              {ts.exit_nodes.length === 0 ? (
                <motion.div initial={{ opacity: 0 }} animate={{ opacity: 1 }}>
                  <Note>No exit nodes are available on your tailnet.</Note>
                </motion.div>
              ) : (
                ts.exit_nodes.map((node) => (
                  <OptionCard
                    key={node.ip}
                    selected={node.active}
                    disabled={!node.online || busy === "exit"}
                    onSelect={() => run("exit", () => api.tailscale.setExitNode(node.ip), `Routing via ${node.host_name}`)}
                    title={node.host_name}
                    desc={`${node.ip}${node.online ? "" : " · offline"}`}
                  />
                ))
              )}
            </AnimatePresence>
          </div>
        </Card>
      )}

      {ts && !needsLogin && (
        <Card>
          <CardHeader title="Subnet routes" subtitle="Accept routes advertised by other nodes on the tailnet." />
          <div className="flex items-center justify-between rounded-xl border border-hairline bg-surface-2 px-4 py-3">
            <p className="text-sm font-medium text-fg">Accept subnet routes</p>
            <Toggle
              checked={acceptRoutes}
              disabled={busy === "routes"}
              onChange={(v) => {
                setAcceptRoutes(v);
                void run("routes", () => api.tailscale.setAcceptRoutes(v), v ? "Accepting routes" : "Ignoring routes");
              }}
            />
          </div>
        </Card>
      )}
    </Page>
  );
}
