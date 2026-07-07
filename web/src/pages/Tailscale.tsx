import { useState } from "react";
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

// The Tailscale page: connect/sign in, bring the tunnel up/down, pick an exit
// node, and accept subnet routes.
export function Tailscale() {
  const toast = useToast();
  const { data: ts, refresh, refreshing } = usePolling(api.tailscale.status, 6000);
  const [busy, setBusy] = useState<string | null>(null);
  const [authUrl, setAuthUrl] = useState<string | null>(null);

  const needsLogin = ts?.backend_state === "NeedsLogin";
  const running = ts?.backend_state === "Running";
  const tone: Tone = running ? "good" : needsLogin ? "warn" : "muted";
  const exiting = busy?.startsWith("exit:") ?? false; // an exit-node change is in flight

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

  // Fetch the login URL and render it as a link the user clicks — a window.open()
  // popup gets blocked by the browser; a clicked <a> doesn't.
  async function fetchLoginLink() {
    setBusy("login");
    try {
      const { auth_url } = await api.tailscale.login();
      if (auth_url) setAuthUrl(auth_url);
      else {
        toast.success("Already logged in.");
        await refresh();
      }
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
          action={<StatusPill tone={tone} pulse={running}>{ts ? (running ? "Connected" : ts.backend_state) : "…"}</StatusPill>}
        />

        {needsLogin ? (
          <>
            <Note>
              Signing in opens the Tailscale website in a new tab. The router must have internet access for this to work —
              connect it to a network first (see Overview).
            </Note>
            <div className="mt-4">
              {authUrl ? (
                <a
                  href={authUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="no-tap-highlight inline-flex h-11 items-center gap-2 rounded-full bg-fg px-5 text-sm font-medium text-ink transition-colors hover:bg-white"
                >
                  Open Tailscale login ↗
                </a>
              ) : (
                <Button onClick={fetchLoginLink} loading={busy === "login"}>
                  Connect Tailscale
                </Button>
              )}
            </div>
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
                loading={busy === "running"}
                onChange={(v) => run("running", () => (v ? api.tailscale.up() : api.tailscale.down()), v ? "Tailscale up" : "Tailscale down")}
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
              loading={busy === "exit:none"}
              disabled={exiting && busy !== "exit:none"}
              onSelect={() => run("exit:none", () => api.tailscale.setExitNode(""), "Exit node cleared")}
              title="No exit node"
              desc="Use this router's own internet connection."
            />
            {ts.exit_nodes.length === 0 ? (
              <Note>No exit nodes are available on your tailnet.</Note>
            ) : (
              ts.exit_nodes.map((node) => (
                <OptionCard
                  key={node.ip}
                  selected={node.active}
                  loading={busy === `exit:${node.ip}`}
                  disabled={!node.online || (exiting && busy !== `exit:${node.ip}`)}
                  onSelect={() => run(`exit:${node.ip}`, () => api.tailscale.setExitNode(node.ip), `Routing via ${node.host_name}`)}
                  title={node.host_name}
                  desc={`${node.ip}${node.online ? "" : " · offline"}`}
                />
              ))
            )}
          </div>
        </Card>
      )}

      {ts && !needsLogin && (
        <Card>
          <CardHeader title="Subnet routes" subtitle="Accept routes advertised by other nodes on the tailnet." />
          <div className="flex items-center justify-between rounded-xl border border-hairline bg-surface-2 px-4 py-3">
            <p className="text-sm font-medium text-fg">Accept subnet routes</p>
            <Toggle
              checked={ts.accept_routes}
              loading={busy === "routes"}
              onChange={(v) => run("routes", () => api.tailscale.setAcceptRoutes(v), v ? "Accepting routes" : "Ignoring routes")}
            />
          </div>
        </Card>
      )}
    </Page>
  );
}
