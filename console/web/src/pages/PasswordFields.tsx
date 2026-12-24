import { TextInput } from "@astryxdesign/core/TextInput";
import { useState } from "react";
import { useLang } from "../i18n";

export function usePasswordDraft() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  return {
    current,
    next,
    confirm,
    setCurrent,
    setNext,
    setConfirm,
    reset: () => {
      setCurrent("");
      setNext("");
      setConfirm("");
    },
  };
}

/** Current, new and repeated password, with the mismatch said as it happens. */
export function PasswordFields({
  draft,
  username,
  size = "md",
}: {
  draft: ReturnType<typeof usePasswordDraft>;
  username: string;
  size?: "md" | "lg";
}) {
  const { t } = useLang();
  // Say so as soon as the confirmation is as long as the new password.
  const mismatch =
    draft.confirm !== "" &&
    draft.confirm.length >= draft.next.length &&
    draft.confirm !== draft.next;
  return (
    <>
      <input type="hidden" name="username" autoComplete="username" defaultValue={username} />
      <TextInput
        type="password"
        size={size}
        label={t("currentPassword")}
        value={draft.current}
        onChange={draft.setCurrent}
        autoComplete="current-password"
        hasAutoFocus
      />
      <TextInput
        type="password"
        size={size}
        label={t("newPassword")}
        description={t("minChars")}
        value={draft.next}
        onChange={draft.setNext}
        autoComplete="new-password"
      />
      <TextInput
        type="password"
        size={size}
        label={t("confirmPassword")}
        value={draft.confirm}
        onChange={draft.setConfirm}
        autoComplete="new-password"
        status={mismatch ? { type: "error", message: t("passwordMismatch") } : undefined}
      />
    </>
  );
}
