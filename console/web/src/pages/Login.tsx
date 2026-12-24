import { Heading, Text } from "@astryxdesign/core/Text";
import { TextInput } from "@astryxdesign/core/TextInput";
import { type FormEvent, type ReactNode, useState } from "react";
import { api, type User } from "../api";
import { KremhubMark } from "../brand";
import { LangToggle, useLang } from "../i18n";
import { ThemeToggle } from "../theme";
import { Button, ErrorLine, errorText } from "../ui";

/**
 * Image layers parked on a taped floor bay: the one picture in the console.
 * Drawn in isometric projection, so every edge runs along one of three axes.
 */
function BayDrawing() {
  // isometric slab: centre x, top y, half width, thickness
  const slab = (y: number, half: number, h: number) => {
    const cx = 320;
    const d = half / 2;
    return {
      top: `M${cx} ${y}l${half} ${d}l${-half} ${d}l${-half} ${-d}z`,
      left: `M${cx - half} ${y + d}l${half} ${d}v${h}l${-half} ${-d}z`,
      right: `M${cx + half} ${y + d}l${-half} ${d}v${h}l${half} ${-d}z`,
    };
  };
  const layers = [
    { ...slab(212, 128, 26), tone: "b" },
    { ...slab(176, 128, 26), tone: "a" },
    { ...slab(140, 128, 26), tone: "b" },
    { ...slab(112, 128, 18), tone: "tape" },
  ];
  return (
    <svg viewBox="0 0 640 440" className="bay" aria-hidden="true" focusable="false">
      <g className="bay-grid">
        {[-2, -1, 0, 1, 2, 3].map((i) => (
          <path key={`a${i}`} d={`M${-80 + i * 160} 440l880 -440`} />
        ))}
        {[-3, -2, -1, 0, 1, 2].map((i) => (
          <path key={`b${i}`} d={`M${i * 160} 0l880 440`} />
        ))}
      </g>
      <path className="bay-tape" d="M320 188l208 104l-208 104l-208 -104z" />
      {layers.map((layer, i) => (
        <g key={i} className={`layer layer-${layer.tone}`}>
          <path className="face-left" d={layer.left} />
          <path className="face-right" d={layer.right} />
          <path className="face-top" d={layer.top} />
        </g>
      ))}
    </svg>
  );
}

/** Frame shared by the sign-in and forced password-change screens. */
export function AuthShell({ children }: { children: ReactNode }) {
  const { t } = useLang();
  return (
    <div className="grid min-h-dvh lg:grid-cols-[minmax(0,1.1fr)_minmax(440px,1fr)]">
      <aside className="auth-field hidden flex-col justify-between p-12 lg:flex">
        <span className="flex items-center gap-3 text-[17px] font-semibold" translate="no">
          <KremhubMark size={28} />
          Kremhub
        </span>
        <BayDrawing />
        <div>
          <p className="text-[32px] leading-tight font-semibold">{t("loginLead")}</p>
          <p className="auth-field-muted mt-3 max-w-[40ch] text-[15px] leading-relaxed">
            {t("loginLeadDesc")}
          </p>
        </div>
      </aside>
      <div className="flex min-h-dvh flex-col px-6 py-5 sm:px-10">
        <div className="flex items-center justify-between gap-3">
          <span className="flex items-center gap-2.5 text-[15px] font-semibold lg:invisible" translate="no">
            <KremhubMark size={24} />
            Kremhub
          </span>
          <span className="flex items-center gap-2">
            <ThemeToggle />
            <LangToggle />
          </span>
        </div>
        <main className="mx-auto flex w-full max-w-[360px] grow flex-col justify-center py-10">
          {children}
        </main>
      </div>
    </div>
  );
}

export function AuthForm({
  title,
  desc,
  error,
  submitLabel,
  isBusy,
  isDisabled,
  onSubmit,
  children,
}: {
  title: string;
  desc: string;
  error: string | null;
  submitLabel: string;
  isBusy: boolean;
  isDisabled: boolean;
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
        <Heading level={1}>{title}</Heading>
        <Text type="body" color="secondary" as="p">
          {desc}
        </Text>
      </div>
      <ErrorLine error={error} />
      {children}
      <Button
        type="submit"
        variant="primary"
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
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const { user } = await api.login(username, password);
      onLogin(user);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <AuthShell>
      <AuthForm
        title={t("loginTitle")}
        desc={t("loginFooter")}
        error={error}
        submitLabel={busy ? t("authenticating") : t("engage")}
        isBusy={busy}
        isDisabled={!username || !password}
        onSubmit={submit}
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
          hasAutoFocus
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
    </AuthShell>
  );
}
