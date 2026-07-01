import { useState } from "react";
import { motion } from "motion/react";
import { SplashLayout } from "../components/SplashLayout";
import { Button } from "../components/ui/Button";
import { PasswordField } from "../components/ui/Field";
import { api } from "../lib/api";

// The sign-in screen shown after setup when there's no valid session.
export function Login({ onSuccess }: { onSuccess: () => void }) {
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    if (!password) return;
    setBusy(true);
    setError(null);
    try {
      await api.auth.login(password);
      onSuccess();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Login failed");
      setBusy(false);
    }
  }

  return (
    <SplashLayout eyebrow="Welcome back" title="Sign in" subtitle="Enter your admin password to manage this router.">
      <motion.form
        onSubmit={submit}
        initial={error ? { x: 0 } : false}
        animate={error ? { x: [0, -8, 8, -5, 5, 0] } : { x: 0 }}
        transition={{ duration: 0.4 }}
        className="rounded-2xl border border-hairline bg-surface/70 p-5 sm:p-6"
      >
        <PasswordField
          label="Admin password"
          placeholder="••••••••"
          autoFocus
          autoComplete="current-password"
          value={password}
          error={error}
          onChange={(e) => {
            setPassword(e.target.value);
            if (error) setError(null);
          }}
        />
        <Button type="submit" full size="lg" loading={busy} className="mt-5" disabled={!password}>
          Sign in
        </Button>
      </motion.form>
    </SplashLayout>
  );
}
