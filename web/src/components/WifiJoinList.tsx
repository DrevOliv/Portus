import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Button } from "./ui/Button";
import { Field, PasswordField } from "./ui/Field";
import { SignalBars } from "./ui/SignalBars";
import { StatusPill } from "./ui/Status";
import { IconCheck, IconChevronRight, IconLock } from "./ui/icons";
import { cn } from "../lib/cn";
import type { WifiCredentials, WifiNetwork } from "../lib/types";

// A tappable list of Wi-Fi networks with inline join. Shared by the control
// panel and the Internet page. Handles open, WPA-PSK (shared password), and
// WPA-Enterprise (802.1X — username + password) networks.
//
// The credentials live in the (unmounted-on-collapse) JoinForm, not here, so
// typing only re-renders that one form — not the whole animated list, which was
// the source of the laggy input.
export function WifiJoinList({
  networks,
  connectedSSID,
  connectingSSID,
  disconnecting,
  onConnect,
  onDisconnect,
}: {
  networks: WifiNetwork[];
  connectedSSID: string;
  connectingSSID: string | null;
  disconnecting?: boolean;
  onConnect: (ssid: string, creds: WifiCredentials) => void;
  onDisconnect?: () => void;
}) {
  const [selected, setSelected] = useState<string | null>(null);

  return (
    <div className="grid gap-2">
      {networks.map((n) => {
        const isConnected = connectedSSID === n.ssid;
        const isSel = selected === n.ssid;
        return (
          <div key={n.ssid} className="overflow-hidden rounded-xl border border-hairline bg-surface-2">
            <button
              onClick={() => setSelected((s) => (s === n.ssid ? null : n.ssid))}
              className="no-tap-highlight flex w-full items-center gap-3 px-4 py-3 text-left transition-colors hover:bg-hairline/40"
            >
              <SignalBars signal={n.signal} />
              <span className="flex-1 truncate font-medium text-fg">{n.ssid}</span>
              {isConnected && <StatusPill tone="good">Connected</StatusPill>}
              {n.security.toLowerCase() !== "open" && !isConnected && <IconLock className="size-4 text-faint" />}
              {!isConnected && <span className="text-xs text-faint">{n.security}</span>}
            </button>

            <AnimatePresence initial={false}>
              {isSel && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  transition={{ duration: 0.18, ease: "easeOut" }}
                  className="overflow-hidden border-t border-hairline"
                >
                  {isConnected ? (
                    <div className="px-4 py-3">
                      <Button
                        variant="danger"
                        full
                        loading={disconnecting}
                        disabled={!onDisconnect}
                        onClick={() => onDisconnect?.()}
                      >
                        Disconnect
                      </Button>
                    </div>
                  ) : (
                    <JoinForm
                      network={n}
                      connecting={connectingSSID === n.ssid}
                      onConnect={(creds) => onConnect(n.ssid, creds)}
                    />
                  )}
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        );
      })}
    </div>
  );
}

// The expand-to-join form. Its own field state means keystrokes re-render only
// this component; unmounting on collapse clears it automatically.
function JoinForm({
  network,
  connecting,
  onConnect,
}: {
  network: WifiNetwork;
  connecting: boolean;
  onConnect: (creds: WifiCredentials) => void;
}) {
  const open = network.security.toLowerCase() === "open";
  const enterprise = network.enterprise;

  const [password, setPassword] = useState("");
  const [identity, setIdentity] = useState("");
  const [anon, setAnon] = useState("");
  const [eap, setEap] = useState("peap");
  const [advanced, setAdvanced] = useState(false);

  const canConnect = enterprise ? identity.length > 0 && password.length > 0 : open || password.length > 0;

  function submit() {
    if (!canConnect) return;
    if (enterprise) {
      onConnect({ identity, password, eap, anonymous_identity: anon.trim() || undefined });
    } else if (open) {
      onConnect({});
    } else {
      onConnect({ password });
    }
  }

  return (
    <div className="grid gap-3 px-4 py-3">
      {enterprise ? (
        <>
          <Field
            label="Username"
            placeholder="you@organization"
            autoFocus
            autoComplete="username"
            value={identity}
            onChange={(e) => setIdentity(e.target.value)}
          />
          <PasswordField
            label="Password"
            autoComplete="current-password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && submit()}
          />
          <div>
            <button
              type="button"
              onClick={() => setAdvanced((v) => !v)}
              className="no-tap-highlight flex items-center gap-1.5 text-sm text-muted transition-colors hover:text-fg"
            >
              <IconChevronRight className={cn("size-4 transition-transform", advanced && "rotate-90")} />
              Advanced
            </button>
            <AnimatePresence initial={false}>
              {advanced && (
                <motion.div
                  initial={{ height: 0, opacity: 0 }}
                  animate={{ height: "auto", opacity: 1 }}
                  exit={{ height: 0, opacity: 0 }}
                  className="grid gap-3 overflow-hidden pt-3"
                >
                  <div>
                    <span className="mb-1.5 block text-sm font-medium text-muted">EAP method</span>
                    <select
                      value={eap}
                      onChange={(e) => setEap(e.target.value)}
                      className="h-11 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
                    >
                      <option value="peap">PEAP (most common)</option>
                      <option value="ttls">TTLS</option>
                    </select>
                  </div>
                  <Field
                    label="Anonymous identity (optional)"
                    placeholder="anonymous@organization"
                    value={anon}
                    onChange={(e) => setAnon(e.target.value)}
                  />
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        </>
      ) : (
        !open && (
          <PasswordField
            placeholder={`Password for ${network.ssid}`}
            autoFocus
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && submit()}
          />
        )
      )}
      <Button full loading={connecting} disabled={!canConnect} onClick={submit}>
        {connecting ? "Connecting…" : <><IconCheck className="size-4" /> Connect</>}
      </Button>
    </div>
  );
}
