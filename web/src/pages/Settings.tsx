import { useState } from "react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { StatusPill } from "../components/ui/Status";
import { Wordmark } from "../components/ui/Logo";
import { IconLogout, IconSettings } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { api } from "../lib/api";
import { usePolling } from "../hooks/usePolling";
import { DataRow, Page, PageHeader } from "./common";

// The Settings page: device summary + session controls. Room to grow (change
// password, reboot, etc.) as the backend gains endpoints.
export function Settings({ onLogout }: { onLogout: () => void }) {
  const toast = useToast();
  const { data: sys } = usePolling(api.status, 0);
  const [busy, setBusy] = useState(false);

  async function logout() {
    setBusy(true);
    try {
      await api.auth.logout();
      toast.success("Signed out");
      onLogout();
    } catch {
      // Even if the call fails, drop the user to the login screen.
      onLogout();
    }
  }

  return (
    <Page>
      <PageHeader title="Settings" subtitle="Device and account." />

      <Card>
        <CardHeader icon={<IconSettings />} title="Device" subtitle="This portable router." action={<StatusPill tone="good" pulse>Set up</StatusPill>} />
        <div className="divide-y divide-hairline">
          <DataRow label="Hotspot" value={sys?.ap.ssid || "…"} />
          <DataRow label="AP interface" value={sys?.ap.iface || "…"} mono />
          <DataRow label="Uplink" value={sys ? (sys.upstream.mode === "wifi" ? `Wi-Fi (${sys.upstream.iface})` : "Ethernet") : "…"} />
          <DataRow label="Country" value={sys?.ap.country || "…"} />
        </div>
      </Card>

      <Card>
        <CardHeader title="Session" subtitle="You're signed in as the admin." />
        <Button variant="danger" onClick={logout} loading={busy}>
          <IconLogout className="size-4" />
          Sign out
        </Button>
      </Card>

      <div className="flex items-center justify-center gap-2 pt-2 text-faint">
        <Wordmark />
      </div>
    </Page>
  );
}
