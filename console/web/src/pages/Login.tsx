import { Divider } from "@astryxdesign/core/Divider";
import { Heading, Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { type FormEvent, type ReactNode, useEffect, useState } from "react";
import { api, type User } from "../api";
import { Wordmark } from "../brand";
import { LangToggle, useLang } from "../i18n";
import { ssoResult } from "../sso";
import { ThemeToggle } from "../theme";
import { Button, ErrorLine, errorText } from "../ui";

/** Frame shared by the sign-in and forced password-change screens. */
export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className="auth">
      <main className="auth-card">
        <Wordmark size={36} />
        {children}
      </main>
      <div className="flex items-center gap-2">
        <ThemeToggle />
        <LangToggle />
      </div>
    </div>
  );
}

export function AuthForm({
  title,
  desc,
  error,
  submitLabel,
  submitVariant = "primary",
  before,
  isBusy,
  isDisabled,
  onSubmit,
  children,
}: {
  title: string;
  desc?: string;
  error: string | null;
  submitLabel: string;
  /** secondary when another way in comes first */
  submitVariant?: "primary" | "secondary";
  /** shown above the fields */
  before?: ReactNode;
  isBusy: boolean;
  isDisabled?: boolean;
  onSubmit: () => unknown;
  children: ReactNode;
}) {
  return (
    <form
      noValidate
      className="flex flex-col gap-5"
      onSubmit={(event: FormEvent) => {
        event.preventDefault();
        if (!isBusy && !isDisabled) void onSubmit();
      }}
    >
      <div className="flex flex-col gap-1">
        <Heading level={1} className="auth-title">{title}</Heading>
        {desc && (
          <Text type="body" color="secondary" as="p">
            {desc}
          </Text>
        )}
      </div>
      <ErrorLine error={error} />
      {before}
      {children}
      <Button
        type="submit"
        variant={submitVariant}
        size="lg"
        width="100%"
        label={submitLabel}
        isLoading={isBusy}
        isDisabled={isDisabled}
      />
    </form>
  );
}

export function Login({ onLogin }: { onLogin: (u: User) => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(() => {
    const result = ssoResult(window.location.search);
    return result && !result.ok ? t(result.message) : null;
  });
  const [busy, setBusy] = useState(false);
  const [leaving, setLeaving] = useState(false);
  // null until the server says which ways in there are, so nothing jumps
  const [sso, setSso] = useState<string | null>(null);

  useEffect(() => {
    api
      .authMethods()
      .then((r) => setSso(r.sso))
      .catch(() => setSso(""));
    // a reload should not repeat an old result
    if (window.location.search) window.history.replaceState(null, "", window.location.pathname);
    // coming back with the browser's Back button restores this page as it was
    const restore = () => setLeaving(false);
    window.addEventListener("pageshow", restore);
    return () => window.removeEventListener("pageshow", restore);
  }, []);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const { user } = await api.login(username, password);
      onLogin(user);
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <AuthShell>
      {sso !== null && (
        <AuthForm
          title={t("loginTitle")}
          error={error}
          submitLabel={busy ? t("authenticating") : t("engage")}
          submitVariant={sso ? "secondary" : "primary"}
          isBusy={busy}
          isDisabled={!username || !password}
          onSubmit={submit}
          before={
            sso && (
              <>
                <Button
                  variant="primary"
                  size="lg"
                  width="100%"
                  label={t("ssoSignIn").replace("{name}", sso)}
                  isLoading={leaving}
                  onClick={() => {
                    setLeaving(true);
                    window.location.assign("/api/auth/oidc/login");
                  }}
                />
                <Divider label={t("ssoOr")} />
              </>
            )
          }
        >
          <TextInput
            size="lg"
            label={t("operatorId")}
            htmlName="username"
            value={username}
            onChange={setUsername}
            autoComplete="username"
            autoCapitalize="none"
            hasSpellCheck={false}
            hasAutoFocus={!sso}
          />
          <TextInput
            size="lg"
            type="password"
            label={t("passphrase")}
            htmlName="password"
            value={password}
            onChange={setPassword}
            autoComplete="current-password"
          />
        </AuthForm>
      )}
    </AuthShell>
  );
}
