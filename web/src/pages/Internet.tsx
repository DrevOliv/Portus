import { useCallback, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Card, CardHeader } from "../components/ui/Card";
import { Button } from "../components/ui/Button";
import { PasswordField } from "../components/ui/Field";
import { SignalBars } from "../components/ui/SignalBars";
import { StatusPill } from "../components/ui/Status";
import { Spinner } from "../components/ui/Spinner";
import { IconGlobe, IconLock, IconRefresh, IconWifi } from "../components/ui/icons";
import { useToast } from "../components/ui/Toast";
import { spring } from "../lib/motion";
import { api, ApiError } from "../lib/api";
import type { WifiNetwork } from "../lib/types";
import { usePolling } from "../hooks/usePolling";
import { DataRow, Note, Page, PageHeader } from "./common";

// The Internet page: shows the current uplink and, when a Wi-Fi interface is
// the uplink, lets you scan for and join a network.
export function Internet() {
  const toast = useToast();
  const { data: sys, refresh: refreshStatus } = usePolling(api.status, 10000);
  const wifiUplink = sys?.upstream.mode === "wifi";

  const [scanning, setScanning] = useState(false);
  const [networks, setNetworks] = useState<WifiNetwork[] | null>(null);
  const [scanError, setScanError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);
  const [password, setPassword] = useState("");
  const [connecting, setConnecting] = useState(false);

  const scan = useCallback(async () => {
    setScanning(true);
    setScanError(null);
    try {
      setNetworks(await api.wifi.scan());
    } catch (e) {
      setScanError(e instanceof ApiError ? e.message : "Scan failed");
    } finally {
      setScanning(false);
    }
  }, []);

  async function connect(ssid: string, open: boolean) {
    setConnecting(true);
    try {
      await api.wifi.connect(ssid, open ? "" : password);
      toast.success(`Connected to ${ssid}`);
      setSelected(null);
      setPassword("");
      refreshStatus();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Connect failed");
    } finally {
      setConnecting(false);
    }
  }

  return (
    <Page>
      <PageHeader title="Internet" subtitle="Your router's connection to the wider world." />

      <Card>
        <CardHeader
          icon={<IconGlobe />}
          title="Current uplink"
          subtitle="Where this router gets its internet."
          action={<StatusPill tone="good" pulse>Active</StatusPill>}
        />
        <div className="divide-y divide-hairline">
          <DataRow label="Mode" value={sys ? (sys.upstream.mode === "wifi" ? "Wi-Fi" : "Ethernet") : "…"} />
          {sys?.upstream.mode === "wifi" && <DataRow label="Interface" value={sys.upstream.iface} mono />}
        </div>
      </Card>

      {wifiUplink ? (
        <Card>
          <CardHeader
            icon={<IconWifi />}
            title="Nearby networks"
            subtitle="Scan and join a Wi-Fi network as your uplink."
            action={
              <Button variant="secondary" onClick={scan} loading={scanning}>
                {!scanning && <IconRefresh className="size-4" />}
                Scan
              </Button>
            }
          />

          {scanError && <Note tone="bad">{scanError}</Note>}

          {networks === null && !scanning && !scanError && (
            <Note>Tap “Scan” to look for networks in range.</Note>
          )}

          {scanning && networks === null && (
            <div className="flex items-center gap-3 py-6 text-muted">
              <Spinner className="size-5" /> Scanning the airwaves…
            </div>
          )}

          <div className="grid gap-2">
            <AnimatePresence initial={false}>
              {networks?.map((n) => {
                const open = n.security.toLowerCase() === "open";
                const isSel = selected === n.ssid;
                return (
                  <motion.div
                    key={n.ssid}
                    layout
                    initial={{ opacity: 0, y: 8 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0 }}
                    transition={spring}
                    className="overflow-hidden rounded-xl border border-hairline bg-surface-2"
                  >
                    <button
                      onClick={() => {
                        setPassword("");
                        setSelected(isSel ? null : n.ssid);
                      }}
                      className="no-tap-highlight flex w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-hairline/40"
                    >
                      <SignalBars signal={n.signal} />
                      <span className="flex-1 truncate font-medium text-fg">{n.ssid}</span>
                      {!open && <IconLock className="size-4 text-faint" />}
                      <span className="text-xs text-faint">{n.security}</span>
                    </button>

                    <AnimatePresence initial={false}>
                      {isSel && (
                        <motion.div
                          initial={{ opacity: 0, height: 0 }}
                          animate={{ opacity: 1, height: "auto" }}
                          exit={{ opacity: 0, height: 0 }}
                          className="overflow-hidden border-t border-hairline px-4 py-3"
                        >
                          {!open && (
                            <PasswordField
                              placeholder={`Password for ${n.ssid}`}
                              autoFocus
                              value={password}
                              onChange={(e) => setPassword(e.target.value)}
                            />
                          )}
                          <Button
                            className="mt-3"
                            full
                            loading={connecting}
                            disabled={!open && password.length === 0}
                            onClick={() => connect(n.ssid, open)}
                          >
                            Connect
                          </Button>
                        </motion.div>
                      )}
                    </AnimatePresence>
                  </motion.div>
                );
              })}
            </AnimatePresence>
          </div>
        </Card>
      ) : (
        <Card>
          <CardHeader icon={<IconWifi />} title="Wi-Fi uplink not configured" subtitle="This router currently uses Ethernet for internet." />
          <Note>
            To join a Wi-Fi network as the uplink, assign a Wi-Fi interface to the “upstream” role on the Hotspot page.
          </Note>
        </Card>
      )}
    </Page>
  );
}
