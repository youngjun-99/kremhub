import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type User } from "../api";
import { useLang } from "../i18n";
import { Confirm, EmptyState, ErrorLine, Field, Loading, Modal } from "../ui";

function CreateUserModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.createUser({ username, displayName, password });
      onCreated();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={t("addOperatorTitle")} onClose={onClose}>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("operatorId")}>
          <input
            className="field"
            value={username}
            onChange={(e) => setUsername(e.target.value.toLowerCase())}
            autoFocus
            spellCheck={false}
          />
        </Field>
        <Field label={t("displayName")}>
          <input
            className="field"
            value={displayName}
            onChange={(e) => setDisplayName(e.target.value)}
          />
        </Field>
        <Field label={t("passphrase")} hint={t("passphraseHint")}>
          <input
            className="field"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            autoComplete="new-password"
          />
        </Field>
        <button
          className="btn btn-primary mt-2 w-full"
          disabled={busy || !username || password.length < 8}
        >
          {busy ? t("creating") : t("createOperator")}
        </button>
      </form>
    </Modal>
  );
}

/** Change my own login id / display name — usable right after first login. */
function MyAccountPanel({ me, onChanged }: { me: User; onChanged: () => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState(me.username);
  const [displayName, setDisplayName] = useState(me.displayName);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  const dirty = username !== me.username || displayName !== me.displayName;

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setDone(false);
    try {
      await api.updateMe({ username, displayName });
      setDone(true);
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="panel max-w-md p-5">
      <p className="microlabel mb-4 text-amber">{t("myAccount")}</p>
      <ErrorLine error={error} />
      {done && (
        <p className="mb-3 border border-ok/40 bg-ok/5 px-3 py-2 font-mono text-xs text-ok">
          {t("accountUpdatedOk")}
        </p>
      )}
      <Field label={t("operatorId")}>
        <input
          className="field"
          value={username}
          onChange={(e) => setUsername(e.target.value.toLowerCase())}
          spellCheck={false}
        />
      </Field>
      <Field label={t("displayName")}>
        <input
          className="field"
          value={displayName}
          onChange={(e) => setDisplayName(e.target.value)}
        />
      </Field>
      <button className="btn mt-1" disabled={busy || !dirty || !username}>
        {busy ? "…" : t("save")}
      </button>
    </form>
  );
}

function ChangePasswordPanel({ onChanged }: { onChanged: () => void }) {
  const { t } = useLang();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setDone(false);
    try {
      await api.changeMyPassword(current, next);
      setDone(true);
      setCurrent("");
      setNext("");
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="panel max-w-md p-5">
      <p className="microlabel mb-4 text-amber">{t("myPassphrase")}</p>
      <ErrorLine error={error} />
      {done && (
        <p className="mb-3 border border-ok/40 bg-ok/5 px-3 py-2 font-mono text-xs text-ok">
          {t("passwordChangedOk")}
        </p>
      )}
      <Field label={t("current")}>
        <input
          className="field"
          type="password"
          value={current}
          onChange={(e) => setCurrent(e.target.value)}
          autoComplete="current-password"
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
      <button className="btn mt-1" disabled={busy || !current || next.length < 8}>
        {busy ? "…" : t("changePassphrase")}
      </button>
    </form>
  );
}

export function Users({ me, onMeChanged }: { me: User; onMeChanged: () => void }) {
  const { t } = useLang();
  const [users, setUsers] = useState<User[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const load = useCallback(() => {
    api
      .listUsers()
      .then((r) => setUsers(r.users))
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);
  useEffect(load, [load]);

  return (
    <div>
      <div className="mb-5 flex items-center justify-between">
        <div>
          <h2 className="font-mono text-lg text-ink">{t("operatorsTitle")}</h2>
          <p className="mt-0.5 font-sans text-xs text-muted">{t("operatorsDesc")}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setCreating(true)}>
          {t("addOperator")}
        </button>
      </div>

      <ErrorLine error={error} />

      {users === null ? (
        <Loading />
      ) : users.length === 0 ? (
        <EmptyState>{t("operatorsEmpty")}</EmptyState>
      ) : (
        <div className="panel mb-6 overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("operator")}</th>
                <th>{t("displayName")}</th>
                <th>{t("created")}</th>
                <th>{t("passwordChanged")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.id}>
                  <td className="text-amber-hi">
                    {u.username}
                    {u.id === me.id && <span className="badge badge-ok ml-2">{t("you")}</span>}
                    {u.mustChangePassword && (
                      <span className="badge badge-danger ml-2">{t("tempPassword")}</span>
                    )}
                  </td>
                  <td className="font-sans text-muted">{u.displayName || "—"}</td>
                  <td className="text-muted" title={formatDate(u.createdAt)}>
                    {formatWhen(u.createdAt)}
                  </td>
                  <td className="text-muted" title={formatDate(u.passwordChangedAt)}>
                    {formatWhen(u.passwordChangedAt)}
                  </td>
                  <td className="text-right">
                    {u.id !== me.id && (
                      <Confirm
                        message={t("deleteOperatorWarn")}
                        action={t("delete")}
                        danger
                        onConfirm={async () => {
                          try {
                            await api.deleteUser(u.id);
                            load();
                          } catch (e) {
                            setError(e instanceof ApiError ? e.message : String(e));
                          }
                        }}
                      />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <div className="flex flex-wrap gap-4">
        <MyAccountPanel
          key={me.id + me.username + me.displayName}
          me={me}
          onChanged={() => {
            onMeChanged();
            load();
          }}
        />
        <ChangePasswordPanel onChanged={onMeChanged} />
      </div>

      {creating && <CreateUserModal onClose={() => setCreating(false)} onCreated={load} />}
    </div>
  );
}
