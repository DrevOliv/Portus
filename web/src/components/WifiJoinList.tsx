import { useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { Button } from "./ui/Button";
import { PasswordField } from "./ui/Field";
import { SignalBars } from "./ui/SignalBars";
import { StatusPill } from "./ui/Status";
import { IconCheck, IconLock } from "./ui/icons";
import type { WifiNetwork } from "../lib/types";

// A tappable list of Wi-Fi networks with inline join. Shared by the control
// panel and the Internet page.
//
// The password lives in the (unmounted-on-collapse) JoinForm, not here, so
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
  onConnect: (ssid: string, password: string, open: boolean) => void;
  onDisconnect?: () => void;
}) {
  const [selected, setSelected] = useState<string | null>(null);

  return (
    <div className="grid gap-2">
      {networks.map((n) => {
        const open = n.security.toLowerCase() === "open";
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
              {!open && !isConnected && <IconLock className="size-4 text-faint" />}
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
                      ssid={n.ssid}
                      open={open}
                      connecting={connectingSSID === n.ssid}
                      onConnect={(password) => onConnect(n.ssid, password, open)}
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

// The expand-to-join form. Its own password state means keystrokes re-render
// only this component; unmounting on collapse clears it automatically.
function JoinForm({
  ssid,
  open,
  connecting,
  onConnect,
}: {
  ssid: string;
  open: boolean;
  connecting: boolean;
  onConnect: (password: string) => void;
}) {
  const [password, setPassword] = useState("");
  return (
    <div className="px-4 py-3">
      {!open && (
        <PasswordField
          placeholder={`Password for ${ssid}`}
          autoFocus
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && password) onConnect(password);
          }}
        />
      )}
      <Button
        className="mt-3"
        full
        loading={connecting}
        disabled={!open && password.length === 0}
        onClick={() => onConnect(password)}
      >
        {connecting ? "Connecting…" : <><IconCheck className="size-4" /> Connect</>}
      </Button>
    </div>
  );
}
