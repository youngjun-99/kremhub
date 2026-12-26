import { useState } from "react";
import { api, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import { errorText } from "../ui";
import { AuthForm, AuthShell } from "./Login";
import { PasswordFields, usePasswordDraft } from "./PasswordFields";

/**
 * Full-screen gate shown right after login while must_change_password is set
 * (e.g. the bootstrap admin/admin account). Nothing else is reachable until
 * a new password is chosen.
 */
export function ForcePasswordChange({ user, onDone }: { user: User; onDone: () => void }) {
  const { t } = useLang();
  const draft = usePasswordDraft();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.changeMyPassword(draft.current, draft.next);
      onDone();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <AuthShell>
      <AuthForm
        title={t("forceTitle")}
        desc={t("forceDesc")}
        error={error}
        submitLabel={busy ? t("saving") : t("setPasswordContinue")}
        isBusy={busy}
        isDisabled={!draft.current || !validConsolePassword(draft.next) || draft.confirm !== draft.next}
        onSubmit={submit}
      >
        <PasswordFields draft={draft} username={user.username} size="lg" />
      </AuthForm>
    </AuthShell>
  );
}
