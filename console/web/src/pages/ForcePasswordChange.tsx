import { useState } from "react";
import { api, ApiError, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import { ErrorLine, Field } from "../ui";
import { AuthShell } from "./Login";

/**
 * Full-screen gate shown right after login while must_change_password is set
 * (e.g. the bootstrap admin/admin account). Nothing else is reachable until
 * a new password is chosen.
 */
export function ForcePasswordChange({ user, onDone }: { user: User; onDone: () => void }) {
  const { t } = useLang();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  // Say so as soon as the confirmation is as long as the new password.
  const mismatch = confirm.length >= next.length && confirm !== "" && confirm !== next;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (next !== confirm) {
      setError(t("passwordMismatch"));
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.changeMyPassword(current, next);
      onDone();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <AuthShell subtitle={user.username}>
      <form onSubmit={submit} className="panel p-6">
        <h1 className="mb-1 text-[17px] font-semibold text-ink">{t("forceTitle")}</h1>
        <p className="mb-5 text-[13px] leading-relaxed text-muted">{t("forceDesc")}</p>
        <ErrorLine error={error} />
        <input type="hidden" name="username" autoComplete="username" defaultValue={user.username} />
        <Field label={t("currentPassword")}>
          <input
            className="field"
            type="password"
            value={current}
            onChange={(e) => setCurrent(e.target.value)}
            autoComplete="current-password"
            autoFocus
          />
        </Field>
        <Field label={t("newPassword")} hint={t("minChars")}>
          <input
            className="field"
            type="password"
            value={next}
            onChange={(e) => setNext(e.target.value)}
            autoComplete="new-password"
          />
        </Field>
        <Field label={t("confirmPassword")}>
          <input
            className="field"
            type="password"
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="new-password"
            aria-invalid={mismatch}
          />
          {mismatch && (
            <span className="mt-1.5 block text-xs text-danger" role="alert">
              {t("passwordMismatch")}
            </span>
          )}
        </Field>
        <button
          className="btn btn-primary mt-1 w-full"
          disabled={busy || !current || !validConsolePassword(next) || !confirm}
        >
          {busy ? t("saving") : t("setPasswordContinue")}
        </button>
      </form>
    </AuthShell>
  );
}
