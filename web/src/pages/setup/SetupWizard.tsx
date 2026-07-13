import { useMemo, useState } from "react";
import { AnimatePresence, motion } from "motion/react";
import { SplashLayout } from "../../components/SplashLayout";
import { Button } from "../../components/ui/Button";
import { Field, PasswordField } from "../../components/ui/Field";
import { OptionCard } from "../../components/ui/OptionCard";
import { LanguagePicker } from "../../components/ui/LanguagePicker";
import { Spinner } from "../../components/ui/Spinner";
import { WifiJoinList } from "../../components/WifiJoinList";
import {
  IconArrow,
  IconBroadcast,
  IconCheck,
  IconChevronRight,
  IconGlobe,
  IconLock,
  IconRefresh,
  IconWifi,
} from "../../components/ui/icons";
import { useToast } from "../../components/ui/Toast";
import { usePolling } from "../../hooks/usePolling";
import { api } from "../../lib/api";
import { cn } from "../../lib/cn";
import { LANGUAGES, REGIONS, useLocale } from "../../lib/i18n";
import type { WifiCredentials } from "../../lib/types";
import type { SetupStatus } from "../../lib/types";

interface Draft {
  country: string; // set by the Region step; overridable in the hotspot Advanced section
  adminPassword: string;
  confirm: string;
  apSSID: string;
  apPassword: string;
  apIface: string;
  upstreamMode: "ethernet" | "wifi";
  upstreamIface: string;
}

// The wizard's steps, in order. Labels come from i18n at render time.
const STEP_KEYS = ["language", "admin", "hotspot", "internet", "review"] as const;

// First-boot wizard. Now opens with language + region (which sets the Wi-Fi
// country), then admin password, the hotspot, internet, and a review — one calm
// step at a time, then submits and hands control back to the root (→ login).
export function SetupWizard({ status, onComplete }: { status: SetupStatus; onComplete: () => void }) {
  const { lang, setLang, t } = useLocale();
  const toast = useToast();

  const apChoices = useMemo(
    () => (status.interfaces.length ? status.interfaces : [{ name: "wlan0", ap_capable: true }]),
    [status.interfaces],
  );
  const apIface0 = status.defaults.ap_iface || apChoices[0].name;

  const [draft, setDraft] = useState<Draft>({
    country: status.defaults.country || "",
    adminPassword: "",
    confirm: "",
    apSSID: "Portus",
    apPassword: "",
    apIface: apIface0,
    upstreamMode: status.defaults.upstream_iface ? "wifi" : "ethernet",
    upstreamIface: status.defaults.upstream_iface || apChoices.find((i) => i.name !== apIface0)?.name || "",
  });
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setDraft((d) => ({ ...d, [k]: v }));

  const [step, setStep] = useState(0);
  const [dir, setDir] = useState(1);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [connectedSSID, setConnectedSSID] = useState("");

  const wifiIfaces = apChoices.filter((i) => i.name !== draft.apIface);

  // Per-step gate: returns a message if the step isn't ready, else "".
  function validate(s: number): string {
    switch (STEP_KEYS[s]) {
      case "language":
        if (draft.country.trim().length !== 2) return t("hotspot.errCountry");
        return "";
      case "admin":
        if (draft.adminPassword.length < 8) return t("admin.errShort");
        if (draft.adminPassword !== draft.confirm) return t("admin.errMatch");
        return "";
      case "hotspot":
        if (!draft.apSSID) return t("hotspot.errSSID");
        if (draft.apPassword.length < 8) return t("hotspot.errPassword");
        if (draft.country.trim().length !== 2) return t("hotspot.errCountry");
        if (!draft.apIface) return t("hotspot.errIface");
        return "";
      case "internet":
        if (draft.upstreamMode === "wifi" && !draft.upstreamIface) return t("internet.errIface");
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
    setStep((s) => Math.min(s + 1, STEP_KEYS.length - 1));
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
      });
      toast.success(t("wizard.done"));
      onComplete();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Setup failed");
      setBusy(false);
    }
  }

  return (
    <SplashLayout eyebrow={t("wizard.eyebrow")} title={t("wizard.title")} subtitle={t("wizard.subtitle")}>
      <div className="rounded-2xl border border-hairline bg-surface/70 p-5 sm:p-6">
        <Stepper step={step} label={(k) => t(`wizard.steps.${k}`)} />

        <div className="relative mt-6 min-h-[21rem]">
          {/* popLayout, not "wait": the next step mounts immediately (keeping the
              slide) so a hung exit can't leave the wizard blank (see App.tsx). */}
          <AnimatePresence mode="popLayout" custom={dir} initial={false}>
            <motion.div
              key={step}
              custom={dir}
              variants={{
                enter: (d: number) => ({ opacity: 0, x: d * 40 }),
                center: { opacity: 1, x: 0, pointerEvents: "auto" as const },
                // A step exiting under popLayout stays absolutely positioned and
                // clickable for the length of its exit; without this a click could
                // land on the outgoing step (e.g. a language button) overlapping
                // the incoming one. Killing pointer events makes the exiting step
                // inert the instant it leaves.
                exit: (d: number) => ({ opacity: 0, x: d * -40, pointerEvents: "none" as const }),
              }}
              initial="enter"
              animate="center"
              exit="exit"
              transition={{ duration: 0.28, ease: [0.22, 1, 0.36, 1] }}
            >
              {STEP_KEYS[step] === "language" && (
                <StepShell icon={<IconGlobe />} title={t("language.title")} hint={t("language.hint")}>
                  <div>
                    <span className="mb-2 block text-sm font-medium text-muted">{t("language.choose")}</span>
                    <LanguagePicker value={lang} onChange={setLang} />
                  </div>
                  <div>
                    <label className="mb-1.5 block text-sm font-medium text-muted" htmlFor="region">
                      {t("language.region")}
                    </label>
                    <div className="relative">
                      <select
                        id="region"
                        value={draft.country}
                        onChange={(e) => set("country", e.target.value)}
                        className="h-12 w-full appearance-none rounded-xl border border-hairline bg-surface-2 pl-4 pr-10 text-fg focus:border-accent focus:outline-none"
                      >
                        <option value="">{t("language.regionPlaceholder")}</option>
                        {REGIONS.map((r) => (
                          <option key={r.code} value={r.code}>
                            {r.name}
                          </option>
                        ))}
                      </select>
                      <IconChevronRight className="pointer-events-none absolute right-3 top-1/2 size-4 -translate-y-1/2 rotate-90 text-faint" />
                    </div>
                    <p className="mt-1.5 text-sm text-faint">{t("language.regionHint")}</p>
                  </div>
                </StepShell>
              )}

              {STEP_KEYS[step] === "admin" && (
                <StepShell icon={<IconLock />} title={t("admin.title")} hint={t("admin.hint")}>
                  <ValidatedPasswordField
                    label={t("admin.password")}
                    placeholder={t("admin.passwordPlaceholder")}
                    value={draft.adminPassword}
                    onChange={(e) => set("adminPassword", e.target.value)}
                    valid={draft.adminPassword.length >= 8}
                  />
                  <ValidatedPasswordField
                    label={t("admin.confirm")}
                    placeholder={t("admin.confirmPlaceholder")}
                    value={draft.confirm}
                    onChange={(e) => set("confirm", e.target.value)}
                    valid={draft.confirm.length > 0 && draft.confirm === draft.adminPassword}
                  />
                  <InfoNote icon={<IconShieldMini />}>{t("admin.note")}</InfoNote>
                </StepShell>
              )}

              {STEP_KEYS[step] === "hotspot" && (
                <StepShell icon={<IconBroadcast />} title={t("hotspot.title")} hint={t("hotspot.hint")}>
                  <Field
                    label={t("hotspot.ssid")}
                    autoFocus
                    value={draft.apSSID}
                    onChange={(e) => set("apSSID", e.target.value)}
                  />
                  <ValidatedPasswordField
                    label={t("hotspot.password")}
                    placeholder={t("hotspot.passwordPlaceholder")}
                    value={draft.apPassword}
                    onChange={(e) => set("apPassword", e.target.value)}
                    valid={draft.apPassword.length >= 8}
                  />
                  <InfoNote icon={<IconWifi className="size-4" />}>{t("hotspot.note")}</InfoNote>

                  <Advanced label={t("hotspot.advanced")}>
                    <p className="text-sm text-faint">{t("hotspot.advancedHint")}</p>
                    <div className="grid grid-cols-2 gap-3">
                      <Field
                        label={t("hotspot.country")}
                        placeholder="US"
                        maxLength={2}
                        value={draft.country}
                        onChange={(e) => set("country", e.target.value.toUpperCase())}
                      />
                      <div>
                        <span className="mb-1.5 block text-sm font-medium text-muted">{t("hotspot.broadcastOn")}</span>
                        <select
                          value={draft.apIface}
                          onChange={(e) => set("apIface", e.target.value)}
                          className="h-12 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
                        >
                          {apChoices.map((i) => (
                            <option key={i.name} value={i.name}>
                              {i.name}
                              {i.ap_capable ? "" : ` (${t("hotspot.noAp")})`}
                            </option>
                          ))}
                        </select>
                      </div>
                    </div>
                  </Advanced>
                </StepShell>
              )}

              {STEP_KEYS[step] === "internet" && (
                <StepShell icon={<IconGlobe />} title={t("internet.title")} hint={t("internet.hint")}>
                  <div className="grid gap-3">
                    <OptionCard
                      selected={draft.upstreamMode === "ethernet"}
                      onSelect={() => set("upstreamMode", "ethernet")}
                      icon={<IconArrow />}
                      title={t("internet.ethernet")}
                      desc={t("internet.ethernetDesc")}
                    />
                    <OptionCard
                      selected={draft.upstreamMode === "wifi"}
                      onSelect={() => set("upstreamMode", "wifi")}
                      icon={<IconWifi />}
                      title={t("internet.wifi")}
                      desc={t("internet.wifiDesc")}
                      disabled={wifiIfaces.length === 0}
                    />
                  </div>

                  <AnimatePresence initial={false}>
                    {draft.upstreamMode === "wifi" && (
                      <motion.div
                        initial={{ opacity: 0, y: -4 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={{ opacity: 0 }}
                        transition={{ duration: 0.18, ease: "easeOut" }}
                        className="grid gap-3 pt-1"
                      >
                        {wifiIfaces.length > 1 && (
                          <div>
                            <span className="mb-1.5 block text-sm font-medium text-muted">{t("internet.ifaceLabel")}</span>
                            <select
                              value={draft.upstreamIface}
                              onChange={(e) => set("upstreamIface", e.target.value)}
                              className="h-12 w-full rounded-xl border border-hairline bg-surface-2 px-3 text-fg focus:border-accent focus:outline-none"
                            >
                              <option value="">{t("internet.ifacePlaceholder")}</option>
                              {wifiIfaces.map((i) => (
                                <option key={i.name} value={i.name}>
                                  {i.name}
                                </option>
                              ))}
                            </select>
                          </div>
                        )}
                        {draft.upstreamIface && (
                          <NearbyNetworks
                            key={draft.upstreamIface}
                            iface={draft.upstreamIface}
                            connectedSSID={connectedSSID}
                            onConnected={setConnectedSSID}
                          />
                        )}
                      </motion.div>
                    )}
                  </AnimatePresence>
                </StepShell>
              )}

              {STEP_KEYS[step] === "review" && (
                <StepShell icon={<IconCheck />} title={t("review.title")} hint={t("review.hint")}>
                  <dl className="divide-y divide-hairline overflow-hidden rounded-xl border border-hairline">
                    <Row label={t("review.language")} value={langLabel(lang)} />
                    <Row label={t("review.region")} value={regionLabel(draft.country)} />
                    <Row label={t("review.hotspot")} value={draft.apSSID} />
                    <Row label={t("review.broadcastOn")} value={draft.apIface} />
                    <Row label={t("review.country")} value={draft.country.toUpperCase() || "—"} />
                    <Row
                      label={t("review.internet")}
                      value={
                        draft.upstreamMode === "ethernet"
                          ? t("internet.ethernet")
                          : `${t("review.viaWifi", { iface: draft.upstreamIface || "?" })}${
                              connectedSSID ? ` → ${connectedSSID}` : ""
                            }`
                      }
                    />
                  </dl>
                  <InfoNote icon={<IconRefresh className="size-4" />}>{t("review.note")}</InfoNote>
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
              {t("wizard.back")}
            </Button>
          )}
          <div className="flex-1" />
          {step < STEP_KEYS.length - 1 ? (
            <Button onClick={next}>{t("wizard.continue")}</Button>
          ) : (
            <Button onClick={submit} loading={busy}>
              {t("wizard.finish")}
            </Button>
          )}
        </div>
      </div>
    </SplashLayout>
  );
}

function langLabel(code: string): string {
  return LANGUAGES.find((l) => l.code === code)?.label ?? code;
}
function regionLabel(code: string): string {
  const r = REGIONS.find((x) => x.code === code);
  return r ? r.name : code.toUpperCase() || "—";
}

// Password field with the live-validity border: red while focused and invalid,
// green once `valid`, and the accent blue once you tab away — so the rule is
// felt, not just read. Shared by the admin password/confirm and the AP password.
function ValidatedPasswordField({
  label,
  placeholder,
  value,
  onChange,
  valid,
}: {
  label: string;
  placeholder?: string;
  value: string;
  onChange: (e: React.ChangeEvent<HTMLInputElement>) => void;
  valid: boolean;
}) {
  const [focused, setFocused] = useState(false);
  const borderColor = focused
    ? valid
      ? "var(--color-good)"
      : "var(--color-bad)"
    : value
      ? "var(--color-accent)"
      : undefined;
  return (
    <PasswordField
      label={label}
      placeholder={placeholder}
      value={value}
      onChange={onChange}
      borderColor={borderColor}
      onFocus={() => setFocused(true)}
      onBlur={() => setFocused(false)}
    />
  );
}

// A collapsible "Advanced" disclosure with a little rotating chevron, matching
// the pattern used in the Wi-Fi join form.
function Advanced({ label, children }: { label: string; children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <div>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className="no-tap-highlight flex items-center gap-1.5 text-sm text-muted transition-colors hover:text-fg"
      >
        <IconChevronRight className={cn("size-4 transition-transform", open && "rotate-90")} />
        {label}
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            className="grid gap-3 overflow-hidden pt-3"
          >
            {children}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

// NearbyNetworks scans on the chosen upstream interface and lets the user join a
// network right in the wizard — the same list + requests as the Internet page.
// Keyed by iface, so switching interfaces remounts it with a fresh scan.
function NearbyNetworks({
  iface,
  connectedSSID,
  onConnected,
}: {
  iface: string;
  connectedSSID: string;
  onConnected: (ssid: string) => void;
}) {
  const { t } = useLocale();
  const toast = useToast();
  const { data: networks, refresh, refreshing, loading } = usePolling(() => api.wifi.scan(iface), 15000);
  const [connectingSSID, setConnectingSSID] = useState<string | null>(null);

  async function connect(ssid: string, creds: WifiCredentials) {
    setConnectingSSID(ssid);
    try {
      await api.wifi.connect({ ssid, iface, ...creds });
      toast.success(t("internet.connected", { ssid }));
      onConnected(ssid);
      void refresh();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Connect failed");
    } finally {
      setConnectingSSID(null);
    }
  }

  return (
    <div className="rounded-xl border border-hairline bg-surface-2/40 p-3">
      <div className="mb-2 flex items-center justify-between">
        <div>
          <p className="text-sm font-medium text-fg">{t("internet.scanTitle")}</p>
          <p className="text-xs text-faint">{t("internet.scanHint")}</p>
        </div>
        <button
          type="button"
          onClick={refresh}
          aria-label="Rescan"
          className="no-tap-highlight grid size-8 place-items-center rounded-full border border-hairline bg-surface text-muted transition-colors hover:text-fg"
        >
          <IconRefresh className={cn("size-4", refreshing && "animate-spin")} />
        </button>
      </div>

      {loading && networks === null ? (
        <div className="flex items-center gap-3 py-4 text-sm text-muted">
          <Spinner className="size-4" /> {t("internet.scanning")}
        </div>
      ) : networks && networks.length === 0 ? (
        <p className="py-3 text-sm text-faint">{t("internet.none")}</p>
      ) : (
        <WifiJoinList
          networks={networks ?? []}
          connectedSSID={connectedSSID}
          connectingSSID={connectingSSID}
          onConnect={(ssid, creds) => connect(ssid, creds)}
        />
      )}
    </div>
  );
}

function Stepper({ step, label }: { step: number; label: (k: string) => string }) {
  return (
    <div className="flex items-center gap-2">
      {STEP_KEYS.map((key, i) => (
        <div key={key} className="flex flex-1 flex-col gap-1.5">
          <div className="h-1 overflow-hidden rounded-full bg-surface-2">
            <motion.div
              className="h-full rounded-full bg-accent"
              initial={false}
              animate={{ width: i <= step ? "100%" : "0%" }}
              transition={{ duration: 0.4, ease: [0.22, 1, 0.36, 1] }}
            />
          </div>
          <span className={`text-[11px] tracking-tight ${i <= step ? "text-fg" : "text-faint"}`}>{label(key)}</span>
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

// A soft informational callout used for the admin/hotspot notes and the
// AP-restart heads-up on the review step.
function InfoNote({ icon, children }: { icon: React.ReactNode; children: React.ReactNode }) {
  return (
    <div className="flex gap-2.5 rounded-xl border border-hairline bg-surface-2/50 px-3.5 py-3 text-sm text-muted">
      <span className="mt-0.5 shrink-0 text-accent">{icon}</span>
      <p>{children}</p>
    </div>
  );
}

function IconShieldMini() {
  return (
    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8">
      <path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6l7-3Z" strokeLinejoin="round" />
    </svg>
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
