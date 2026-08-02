import { useState } from "react";
import { api, ApiError, type User } from "../api";
import { LangToggle, useLang } from "../i18n";
import { ErrorLine, Field } from "../ui";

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
    <div className="flex min-h-screen items-center justify-center px-4">
      <div className="w-full max-w-sm">
        <div className="reveal mb-6 flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <span className="flex h-9 w-9 items-center justify-center rounded-lg bg-primary-600 font-semibold text-white">
              돗
            </span>
            <div>
              <p className="text-sm font-semibold">dotgan</p>
              <p className="text-xs text-muted">{user.username}</p>
            </div>
          </div>
          <LangToggle />
        </div>

        <form onSubmit={submit} className="panel reveal p-6" style={{ animationDelay: "80ms" }}>
          <h1 className="mb-1 text-lg font-semibold">{t("forceTitle")}</h1>
          <p className="mb-5 text-sm text-muted">{t("forceDesc")}</p>
          <ErrorLine error={error} />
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
            />
          </Field>
          <button
            className="btn btn-primary mt-2 w-full"
            disabled={busy || !current || next.length < 8 || !confirm}
          >
            {busy ? "…" : t("setPasswordContinue")}
          </button>
        </form>
      </div>
    </div>
  );
}
