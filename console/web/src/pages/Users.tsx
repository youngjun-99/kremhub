import { Selector } from "@astryxdesign/core/Selector";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { api, type Role, type User } from "../api";
import { useLang } from "../i18n";
import { validConsolePassword } from "../password";
import {
  Actions,
  Badge,
  Button,
  DataTable,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  Loading,
  Muted,
  Page,
  PageHeader,
  Status,
  When,
} from "../ui";

const ROLES = [
  { value: "developer", label: "Developer" },
  { value: "admin", label: "Admin" },
];

function CreateDialog({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [role, setRole] = useState<Role>("developer");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.createUser({ username, displayName, password, role });
      onCreated();
      onClose();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={t("addOperatorTitle")}
      submitLabel={busy ? t("creating") : t("createOperator")}
      isBusy={busy}
      isDisabled={!username || !validConsolePassword(password)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("operatorId")}
        value={username}
        onChange={(value) => setUsername(value.toLowerCase())}
        hasAutoFocus
      />
      <TextInput label={t("displayName")} value={displayName} onChange={setDisplayName} />
      <TextInput
        type="password"
        label={t("passphrase")}
        description={t("passphraseHint")}
        value={password}
        onChange={setPassword}
        autoComplete="new-password"
      />
      <Selector
        label={t("role")}
        options={ROLES}
        value={role}
        onChange={(value) => setRole(value as Role)}
      />
    </FormDialog>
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
      .then((r) => {
        setUsers(r.users);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);

  const attempt = async (work: () => Promise<unknown>) => {
    try {
      await work();
      load();
    } catch (e) {
      setError(errorText(e));
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("operatorsTitle")}
        desc={t("operatorsDesc")}
        actions={
          <Button
            variant="primary"
            label={t("addOperator")}
            icon={<Plus {...ICON} />}
            onClick={() => setCreating(true)}
          />
        }
      />
      <ErrorLine error={error} />
      {users === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("operatorsTitle")}
          rows={users}
          rowKey={(user) => user.id}
          empty={t("operatorsEmpty")}
          columns={[
            {
              key: "operator",
              header: t("operator"),
              cell: (user) => (
                <span className="inline-flex flex-wrap items-center gap-2">
                  <span className="ident">{user.username}</span>
                  {user.id === me.id && <Badge label={t("you")} />}
                  {user.sso && <Badge label={t("ssoTab")} />}
                  {user.mustChangePassword && <Status tone="warning">{t("tempPassword")}</Status>}
                </span>
              ),
            },
            {
              key: "display",
              header: t("displayName"),
              cell: (user) => <Muted>{user.displayName || "—"}</Muted>,
            },
            {
              key: "role",
              header: t("role"),
              cell: (user) => !user.hasPassword ? (
                <span title={t("ssoRoleHint")}>
                  {ROLES.find((role) => role.value === user.role)?.label}
                </span>
              ) : (
                <Selector
                  size="sm"
                  width={132}
                  label={`${t("role")}: ${user.username}`}
                  isLabelHidden
                  options={ROLES}
                  value={user.role}
                  onChange={(value) =>
                    void attempt(() => api.updateUser(user.id, { role: value as Role }))
                  }
                />
              ),
            },
            { key: "created", header: t("created"), cell: (user) => <When at={user.createdAt} /> },
            {
              key: "password",
              header: t("passwordChanged"),
              cell: (user) => user.hasPassword ? <When at={user.passwordChangedAt} /> : <Muted>—</Muted>,
            },
          ]}
          actions={(user) =>
            user.id !== me.id && (
              <Actions
                target={user.username}
                more={[
                  {
                    label: t("delete"),
                    confirm: t("deleteOperatorWarn"),
                    danger: true,
                    run: () => attempt(() => api.deleteUser(user.id)),
                  },
                ]}
              />
            )
          }
        />
      )}
      {creating && <CreateDialog onClose={() => setCreating(false)} onCreated={load} />}
    </Page>
  );
}
