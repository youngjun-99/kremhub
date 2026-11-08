import { useState } from "react";
import { api, ApiError, formatDate, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import { ErrorLine, Field, Modal, Notice } from "../ui";

/**
 * My-account modal, nginx-proxy-guard style: opened from the username in the
 * header, with info / password tabs. The info tab shows detail cards with
 * inline edit forms; the password tab is current/new/confirm.
 */
export function AccountModal({
  me,
  onClose,
  onChanged,
  onLogout,
}: {
  me: User;
  onClose: () => void;
  onChanged: () => void;
  onLogout: () => void;
}) {
  const { t } = useLang();
  const [tab, setTab] = useState<"info" | "password">("info");
  const [error, setError] = useState<string | null>(null);
  const [success, setSuccess] = useState<string | null>(null);
  const accountTabs: Array<"info" | "password"> = ["info", "password"];

  // wraps a mutation: clears banners, reports success/error, refreshes /me
  const run = async (fn: () => Promise<void>, okMsg: string) => {
    setError(null);
    setSuccess(null);
    try {
      await fn();
      setSuccess(okMsg);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      throw err;
    }
  };

  return (
    <Modal title={t("accountTitle")} subtitle={me.username} onClose={onClose} wide>
      <div className="subnav mb-5" role="tablist" aria-label={t("accountTitle")}>
        {accountTabs.map((id) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            onClick={() => {
              setTab(id);
              setError(null);
              setSuccess(null);
            }}
            className="subtab"
          >
            {id === "info" ? t("accountInfoTab") : t("accountPasswordTab")}
          </button>
        ))}
      </div>

      <ErrorLine error={error} />
      {success && <Notice>{success}</Notice>}

      {tab === "info" ? (
        <div className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <EditableCard
              label={t("operatorId")} value={me.username} normalize={(v) => v.toLowerCase()}
              onSave={(v) => run(() => api.updateMe({ username: v }).then(() => {}), t("accountUpdatedOk"))}
            />
            <EditableCard
              label={t("displayName")} value={me.displayName}
              onSave={(v) => run(() => api.updateMe({ displayName: v }).then(() => {}), t("accountUpdatedOk"))}
            />
            <InfoCard label={t("role")} value={me.role} />
            <InfoCard label={t("created")} value={formatDate(me.createdAt)} />
            <InfoCard label={t("passwordChanged")} value={formatDate(me.passwordChangedAt)} />
          </div>

          <div className="border-t border-line pt-4">
            <button type="button" className="btn btn-danger" onClick={onLogout}>
              {t("signOut")}
            </button>
          </div>
        </div>
      ) : (
        <PasswordForm
          onSubmit={(current, next) =>
            run(() => api.changeMyPassword(current, next).then(() => {}), t("passwordChangedOk"))
          }
        />
      )}
    </Modal>
  );
}

function InfoCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg bg-raised/60 p-4">
      <p className="text-xs text-muted">{label}</p>
      <p className="tabular mt-0.5 truncate text-sm font-medium">{value || "—"}</p>
    </div>
  );
}

/** Value card with an inline edit form behind an "edit" link, NPG-style. */
function EditableCard({
  label,
  value,
  normalize,
  onSave,
}: {
  label: string;
  value: string;
  normalize?: (v: string) => string;
  onSave: (value: string) => Promise<void>;
}) {
  const { t } = useLang();
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(value);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      await onSave(draft);
      setEditing(false);
    } catch {
      // error surfaced by the modal banner
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-lg bg-raised/60 p-4">
      <p className="text-xs text-muted">{label}</p>
      {!editing ? (
        <div className="mt-0.5 flex items-center justify-between gap-2">
          <p className="truncate text-sm font-medium">{value || "—"}</p>
          <button
            type="button"
            className="btn btn-ghost btn-sm -my-1 -mr-2 text-accent"
            aria-label={`${t("edit")}: ${label}`}
            onClick={() => {
              setDraft(value);
              setEditing(true);
            }}
          >
            {t("edit")}
          </button>
        </div>
      ) : (
        <form onSubmit={submit} className="mt-2 space-y-2">
          <input
            className="field"
            value={draft}
            onChange={(e) => setDraft(normalize ? normalize(e.target.value) : e.target.value)}
            aria-label={label}
            autoFocus
            autoComplete="off"
            spellCheck={false}
          />
          <div className="flex gap-2">
            <button className="btn btn-primary btn-sm" disabled={busy || !draft}>
              {busy ? t("saving") : t("save")}
            </button>
            <button type="button" className="btn btn-sm" onClick={() => setEditing(false)}>
              {t("cancel")}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}

function PasswordForm({
  onSubmit,
}: {
  onSubmit: (current: string, next: string) => Promise<void>;
}) {
  const { t } = useLang();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [mismatch, setMismatch] = useState(false);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (next !== confirm) {
      setMismatch(true);
      return;
    }
    setMismatch(false);
    setBusy(true);
    try {
      await onSubmit(current, next);
      setCurrent("");
      setNext("");
      setConfirm("");
    } catch {
      // error surfaced by the modal banner
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="max-w-sm">
      {mismatch && <ErrorLine error={t("passwordMismatch")} />}
      <Field label={t("currentPassword")}>
        <input
          className="field"
          type="password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          autoComplete="current-password"
          required
        />
      </Field>
      <Field label={t("newPassword")} hint={t("minChars")}>
        <input
          className="field"
          type="password"
          value={next}
          onChange={(e) => setNext(e.target.value)}
          autoComplete="new-password"
          minLength={8}
          required
        />
      </Field>
      <Field label={t("confirmPassword")}>
        <input
          className="field"
          type="password"
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          autoComplete="new-password"
          required
        />
      </Field>
      <button className="btn btn-primary" disabled={busy || !current || !validConsolePassword(next) || !confirm}>
        {busy ? t("saving") : t("changePassphrase")}
      </button>
    </form>
  );
}
