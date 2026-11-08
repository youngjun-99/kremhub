import { type ReactNode, useState } from "react";
import { api, ApiError, type User } from "../api";
import { LangToggle, useLang } from "../i18n";
import { ThemeToggle } from "../theme";
import { ErrorLine, Field } from "../ui";

/** Frame shared by the sign-in and forced password-change screens. */
export function AuthShell({
  subtitle,
  children,
  footer,
}: {
  subtitle: string;
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <div className="flex min-h-dvh items-center justify-center px-4 py-10">
      <main className="enter w-full max-w-sm">
        <div className="mb-6 flex items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <span className="brand-mark brand-mark-lg">
              <img src="/logo.png" alt="" width={32} height={32} className="h-8 w-8" />
            </span>
            <div className="leading-tight">
              <p className="text-base font-semibold tracking-[-0.01em]" translate="no">
                Dotgan
              </p>
              <p className="text-xs text-muted">{subtitle}</p>
            </div>
          </div>
          <div className="flex items-center gap-1">
            <ThemeToggle />
            <LangToggle />
          </div>
        </div>
        {children}
        {footer && <p className="mt-4 text-center text-xs text-muted">{footer}</p>}
      </main>
    </div>
  );
}

export function Login({ onLogin }: { onLogin: (u: User) => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy || !username || !password) return;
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
    <AuthShell subtitle={t("loginSubtitle")} footer={t("loginFooter")}>
      <form onSubmit={submit} className="panel p-6" noValidate>
        <h1 className="mb-5 text-[17px] font-semibold text-ink">{t("loginTitle")}</h1>
        <ErrorLine error={error} />
        <Field label={t("operatorId")}>
          <input
            className="field"
            name="username"
            value={username}
            onChange={(e) => setUsername(e.target.value)}
            autoComplete="username"
            autoCapitalize="none"
            autoFocus
            spellCheck={false}
            required
          />
        </Field>
        <Field label={t("passphrase")}>
          <input
            className="field"
            name="password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="current-password"
            required
          />
        </Field>
        <button
          className="btn btn-primary mt-1 w-full"
          disabled={busy || !username || !password}
          aria-busy={busy}
        >
          {busy ? t("authenticating") : t("engage")}
        </button>
      </form>
    </AuthShell>
  );
}
