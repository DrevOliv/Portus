import { useMemo, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { SplashLayout } from "../../components/SplashLayout";
import { Button } from "../../components/ui/Button";
import { Field, PasswordField } from "../../components/ui/Field";
import { OptionCard } from "../../components/ui/OptionCard";
import { IconArrow, IconBroadcast, IconCheck, IconGlobe, IconLock, IconWifi } from "../../components/ui/icons";
import { useToast } from "../../components/ui/Toast";
import { api } from "../../lib/api";
import type { SetupStatus } from "../../lib/types";

interface Draft {
  adminPassword: string;
  confirm: string;
  apSSID: string;
  apPassword: string;
  apIface: string;
  country: string;
  upstreamMode: "ethernet" | "wifi";
  upstreamIface: string;
  upstreamSSID: string;
  upstreamPassword: string;
}

const steps = ["Admin", "Access point", "Internet", "Review"] as const;

// First-boot wizard. Collects everything POST /api/setup needs, one calm step
// at a time, then submits and hands control back to the root (→ login).
export function SetupWizard({ status, onComplete }: { status: SetupStatus; onComplete: () => void }) {
  const toast = useToast();
  const apChoices = useMemo(
    () => (status.interfaces.length ? status.interfaces : [{ name: "wlan0", ap_capable: true }]),
    [status.interfaces],
  );

  const [draft, setDraft] = useState<Draft>({
    adminPassword: "",
    confirm: "",
    apSSID: "Portus",
    apPassword: "",
    apIface: status.defaults.ap_iface || apChoices[0].name,
    country: "",
    upstreamMode: status.defaults.upstream_iface ? "wifi" : "ethernet",
    upstreamIface: status.defaults.upstream_iface,
    upstreamSSID: "",
    upstreamPassword: "",
  });
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const [step, setStep] = useState(0);
  const [dir, setDir] = useState(1);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const wifiIfaces = apChoices.filter((i) => i.name !== draft.apIface);

  // Per-step gate: returns a message if the step isn't ready, else "".
  function validate(s: number): string {
    switch (s) {
      case 0:
        if (draft.adminPassword.length < 8) return "Password must be at least 8 characters.";
        if (draft.adminPassword !== draft.confirm) return "Passwords don't match.";
        return "";
      case 1:
        if (!draft.apSSID) return "Network name is required.";
        if (draft.apPassword.length < 8) return "Wi-Fi password must be at least 8 characters.";
        if (draft.country.trim().length !== 2) return "Country must be a 2-letter code (e.g. US).";
        if (!draft.apIface) return "Pick an interface to broadcast on.";
        return "";
      case 2:
        if (draft.upstreamMode === "wifi" && !draft.upstreamIface) return "Pick the Wi-Fi interface for internet.";
        return "";
      default:
        return "";
    }
  }

  function next() {
    const msg = validate(step);
    if (msg) return setError(msg);
    setError(null);
    setDir(1);
    setStep((s) => Math.min(s + 1, steps.length - 1));
  }
  function back() {
    setError(null);
    setDir(-1);
    setStep((s) => Math.max(s - 1, 0));
  }

  async function submit() {
    setBusy(true);
    setError(null);
    try {
      const useWifi = draft.upstreamMode === "wifi";
      await api.setup.submit({
        admin_password: draft.adminPassword,
        ap_ssid: draft.apSSID,
        ap_password: draft.apPassword,
        ap_iface: draft.apIface,
        upstream_iface: useWifi ? draft.upstreamIface : "",
        country: draft.country.trim().toUpperCase(),
        upstream_ssid: useWifi ? draft.upstreamSSID : "",
        upstream_password: useWifi ? draft.upstreamPassword : "",
      });
      toast.success("Router configured — please sign in.");
      onComplete();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Setup failed");
      setBusy(false);
    }
  }

  return (
    <SplashLayout
      eyebrow="First-time setup"
      title="Let's get you online"
      subtitle="A few quick steps to configure your Portus."
    >
      <div className="rounded-2xl border border-hairline bg-surface/70 p-5 sm:p-6">
        <Stepper step={step} />

        <div className="relative mt-6 min-h-[19rem]">
          {/* popLayout, not "wait": the next step mounts immediately (keeping the
              slide) so a hung exit can't leave the wizard blank (see App.tsx). */}
          <AnimatePresence mode="popLayout" custom={dir} initial={false}>
            <motion.div
              key={step}
              custom={dir}
              variants={{
                enter: (d: number) => ({ opacity: 0, x: d * 40 }),
                center: { opacity: 1, x: 0 },
                exit: (d: number) => ({ opacity: 0, x: d * -40 }),
              }}
              initial="enter"
              animate="center"
              exit="exit"
              transition={{ duration: 0.28, ease: [0.22, 1, 0.36, 1] }}
            >
              {step === 0 && (
                <StepShell icon={<IconLock />} title="Create an admin password" hint="You'll use this to sign in and manage the router.">
                  <PasswordField
                    label="Admin password"
                    placeholder="At least 8 characters"
                    autoFocus
                    value={draft.adminPassword}
                    onChange={(e) => set("adminPassword", e.target.value)}
                  />
                  <PasswordField
                    label="Confirm password"
                    placeholder="Repeat it"
                    value={draft.confirm}
                    onChange={(e) => set("confirm", e.target.value)}
                  />
                </StepShell>
              )}

              {step === 1 && (
                <StepShell icon={<IconBroadcast />} title="Your Wi-Fi hotspot" hint="The network your devices will connect to.">
                  <Field
                    label="Network name (SSID)"
                    autoFocus
                    value={draft.apSSID}
                    onChange={(e) => set("apSSID", e.target.value)}
                  />
                  <PasswordField
                    label="Wi-Fi password"
                    placeholder="At least 8 characters"
                    value={draft.apPassword}
                    onChange={(e) => set("apPassword", e.target.value)}
                  />
                  <div className="grid grid-cols-2 gap-3">
                    <Field
                      label="Country code"
                      placeholder="US"
                      maxLength={2}
                      value={draft.country}
                      onChange={(e) => set("country", e.target.value.toUpperCase())}
                    />
                    {apChoices.length > 1 && (
                      <div>
                        <span className="mb-1.5 block text-sm font-medium text-muted">Broadcast on</span>
                        <select
                          value={draft.apIface}
                          onChange={(e) => set("apIface", e.target.value)}
                          className="h-12 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
                        >
                          {apChoices.map((i) => (
                            <option key={i.name} value={i.name}>
                              {i.name}
                              {i.ap_capable ? "" : " (no AP)"}
                            </option>
                          ))}
                        </select>
                      </div>
                    )}
                  </div>
                </StepShell>
              )}

              {step === 2 && (
                <StepShell icon={<IconGlobe />} title="How does it reach the internet?" hint="Wired is plug-and-play; Wi-Fi lets the Pi join an existing network.">
                  <div className="grid gap-3">
                    <OptionCard
                      selected={draft.upstreamMode === "ethernet"}
                      onSelect={() => set("upstreamMode", "ethernet")}
                      icon={<IconArrow />}
                      title="Ethernet"
                      desc="Upstream comes from the wired port. Nothing else to configure."
                    />
                    <OptionCard
                      selected={draft.upstreamMode === "wifi"}
                      onSelect={() => set("upstreamMode", "wifi")}
                      icon={<IconWifi />}
                      title="Wi-Fi"
                      desc="Join an existing Wi-Fi network as the uplink."
                      disabled={wifiIfaces.length === 0}
                    />
                  </div>

                  <AnimatePresence initial={false}>
                    {draft.upstreamMode === "wifi" && (
                      <motion.div
                        initial={{ opacity: 0, height: 0 }}
                        animate={{ opacity: 1, height: "auto" }}
                        exit={{ opacity: 0, height: 0 }}
                        className="grid gap-3 overflow-hidden pt-1"
                      >
                        {wifiIfaces.length > 1 && (
                          <div>
                            <span className="mb-1.5 block text-sm font-medium text-muted">Wi-Fi interface</span>
                            <select
                              value={draft.upstreamIface}
                              onChange={(e) => set("upstreamIface", e.target.value)}
                              className="h-12 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
                            >
                              <option value="">Select…</option>
                              {wifiIfaces.map((i) => (
                                <option key={i.name} value={i.name}>
                                  {i.name}
                                </option>
                              ))}
                            </select>
                          </div>
                        )}
                        <Field
                          label="Upstream network name (optional)"
                          placeholder="Join now, or later from the dashboard"
                          value={draft.upstreamSSID}
                          onChange={(e) => set("upstreamSSID", e.target.value)}
                        />
                        {draft.upstreamSSID && (
                          <PasswordField
                            label="Upstream Wi-Fi password"
                            value={draft.upstreamPassword}
                            onChange={(e) => set("upstreamPassword", e.target.value)}
                          />
                        )}
                      </motion.div>
                    )}
                  </AnimatePresence>
                </StepShell>
              )}

              {step === 3 && (
                <StepShell icon={<IconCheck />} title="Review & finish" hint="Confirm the details, then we'll bring everything up.">
                  <dl className="divide-y divide-hairline overflow-hidden rounded-xl border border-hairline">
                    <Row label="Hotspot" value={draft.apSSID} />
                    <Row label="Broadcast on" value={draft.apIface} />
                    <Row label="Country" value={draft.country.toUpperCase() || "—"} />
                    <Row
                      label="Internet"
                      value={
                        draft.upstreamMode === "ethernet"
                          ? "Ethernet"
                          : `Wi-Fi via ${draft.upstreamIface || "?"}${draft.upstreamSSID ? ` → ${draft.upstreamSSID}` : ""}`
                      }
                    />
                  </dl>
                </StepShell>
              )}
            </motion.div>
          </AnimatePresence>
        </div>

        <AnimatePresence initial={false}>
          {error && (
            <motion.p
              initial={{ opacity: 0, y: -4 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0 }}
              className="mt-2 text-sm text-bad"
            >
              {error}
            </motion.p>
          )}
        </AnimatePresence>

        <div className="mt-6 flex items-center gap-3">
          {step > 0 && (
            <Button variant="ghost" onClick={back} disabled={busy}>
              Back
            </Button>
          )}
          <div className="flex-1" />
          {step < steps.length - 1 ? (
            <Button onClick={next}>Continue</Button>
          ) : (
            <Button onClick={submit} loading={busy}>
              Finish setup
            </Button>
          )}
        </div>
      </div>
    </SplashLayout>
  );
}

function Stepper({ step }: { step: number }) {
  return (
    <div className="flex items-center gap-2">
      {steps.map((label, i) => (
        <div key={label} className="flex flex-1 flex-col gap-1.5">
          <div className="h-1 overflow-hidden rounded-full bg-surface-2">
            <motion.div
              className="h-full rounded-full bg-accent"
              initial={false}
              animate={{ width: i <= step ? "100%" : "0%" }}
              transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
            />
          </div>
          <span className={`text-[11px] tracking-tight ${i <= step ? "text-fg" : "text-faint"}`}>{label}</span>
        </div>
      ))}
    </div>
  );
}

function StepShell({
  icon,
  title,
  hint,
  children,
}: {
  icon: React.ReactNode;
  title: string;
  hint: string;
  children: React.ReactNode;
}) {
  return (
    <div className="grid gap-4">
      <div className="flex items-center gap-3">
        <span className="grid size-9 place-items-center rounded-xl border border-hairline bg-surface-2 text-accent">
          {icon}
        </span>
        <div>
          <h3 className="font-semibold tracking-tight text-fg">{title}</h3>
          <p className="text-sm text-muted">{hint}</p>
        </div>
      </div>
      {children}
    </div>
  );
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-4 bg-surface-2/40 px-4 py-3">
      <dt className="text-sm text-muted">{label}</dt>
      <dd className="truncate text-sm font-medium text-fg">{value}</dd>
    </div>
  );
}
