import { useState } from "react";
import { api, ApiError, type User } from "../api";
import { LangToggle, useLang } from "../i18n";
import { ErrorLine, Field } from "../ui";

export function Login({ onLogin }: { onLogin: (u: User) => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const { user } = await api.login(username, password);
      onLogin(user);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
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
            <div className="leading-tight">
              <p className="text-[15px] font-semibold">dotgan</p>
              <p className="text-xs text-muted">{t("loginSubtitle")}</p>
            </div>
          </div>
          <LangToggle />
        </div>

        <form onSubmit={submit} className="panel reveal p-6" style={{ animationDelay: "80ms" }}>
          <ErrorLine error={error} />
          <Field label={t("operatorId")}>
            <input
              className="field"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              autoComplete="username"
              autoFocus
              spellCheck={false}
            />
          </Field>
          <Field label={t("passphrase")}>
            <input
              className="field"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
            />
          </Field>
          <button className="btn btn-primary mt-2 w-full" disabled={busy || !username || !password}>
            {busy ? t("authenticating") : t("engage")}
          </button>
        </form>

        <p
          className="reveal mt-4 text-center text-xs text-faint"
          style={{ animationDelay: "160ms" }}
        >
          {t("loginFooter")}
        </p>
      </div>
    </div>
  );
}
