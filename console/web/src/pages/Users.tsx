import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type Role, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import { Icon } from "../icons";
import { Confirm, EmptyState, ErrorLine, Field, Loading, Modal, PageHeader } from "../ui";

function CreateUserModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Role>("developer");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.createUser({ username, displayName, password, role });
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
            autoCapitalize="none"
            autoComplete="off"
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
        <Field label={t("role")}>
          <select className="field" value={role} onChange={(e) => setRole(e.target.value as Role)}>
            <option value="developer">Developer</option><option value="admin">Admin</option>
          </select>
        </Field>
        <button
          className="btn btn-primary mt-2 w-full"
          disabled={busy || !username || !validConsolePassword(password)}
        >
          {busy ? t("creating") : t("createOperator")}
        </button>
      </form>
    </Modal>
  );
}

export function Users({ me }: { me: User }) {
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
      <PageHeader
        level={2}
        title={t("operatorsTitle")}
        desc={t("operatorsDesc")}
        actions={
          <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
            <Icon name="plus" />
            {t("addOperator")}
          </button>
        }
      />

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
                <th>{t("role")}</th>
                <th>{t("created")}</th>
                <th>{t("passwordChanged")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {users.map((u) => (
                <tr key={u.id}>
                  <td>
                    <span className="inline-flex flex-wrap items-center gap-2">
                      <span className="ident">{u.username}</span>
                      {u.id === me.id && <span className="badge badge-accent">{t("you")}</span>}
                      {u.mustChangePassword && (
                        <span className="badge badge-warn">{t("tempPassword")}</span>
                      )}
                    </span>
                  </td>
                  <td className="text-muted">{u.displayName || "—"}</td>
                  <td>
                    <select
                      className="field field-sm w-auto min-w-32"
                      value={u.role}
                      aria-label={`${t("role")}: ${u.username}`}
                      onChange={async (e) => {
                      try { await api.updateUser(u.id, { role: e.target.value as Role }); load(); }
                      catch (err) { setError(err instanceof ApiError ? err.message : String(err)); }
                    }}>
                      <option value="developer">Developer</option><option value="admin">Admin</option>
                    </select>
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(u.createdAt)}>
                    {formatWhen(u.createdAt)}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(u.passwordChangedAt)}>
                    {formatWhen(u.passwordChangedAt)}
                  </td>
                  <td className="cell-actions">
                    {u.id !== me.id && (
                      <Confirm
                        message={t("deleteOperatorWarn")}
                        action={t("delete")}
                        target={u.username}
                        danger
                        small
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

      {creating && <CreateUserModal onClose={() => setCreating(false)} onCreated={load} />}
    </div>
  );
}
