import { RadioList, RadioListItem } from "@astryxdesign/core/RadioList";
import { TextInput } from "@astryxdesign/core/TextInput";
import { Token } from "@astryxdesign/core/Token";
import { Banner } from "@astryxdesign/core/Banner";
import { Text } from "@astryxdesign/core/Text";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import { api, type PushScope, type Secret } from "../api";
import { useLang } from "../i18n";
import { useRegistryHost } from "../registry";
import {
  Actions,
  Button,
  DataTable,
  DateTimeField,
  EmptyState,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  Loading,
  Muted,
  Page,
  PageHeader,
  RevealDialog,
  Snippet,
  Status,
  When,
} from "../ui";

function normalizeRepositories(values: string[]): string[] {
  return [
    ...new Set(
      values
        .flatMap((value) => value.split(","))
        .map((value) => value.trim().toLowerCase())
        .filter(Boolean),
    ),
  ];
}

function toLocalInput(iso: string | null): string {
  if (!iso) return "";
  const date = new Date(iso);
  const shifted = new Date(date.getTime() - date.getTimezoneOffset() * 60_000);
  return shifted.toISOString().slice(0, 16);
}

function expiryISO(value: string): string | undefined {
  return value ? new Date(value).toISOString() : undefined;
}

function isFutureExpiry(value: string): boolean {
  return !value || new Date(value).getTime() > Date.now();
}

function ExpiryField({
  value,
  onChange,
  description,
}: {
  value: string;
  onChange: (value: string) => void;
  description?: string;
}) {
  const { t } = useLang();
  return (
    <DateTimeField
      label={t("expiresAt")}
      description={description ?? t("expiryHint")}
      value={value}
      min={toLocalInput(new Date(Date.now() + 60_000).toISOString())}
      onChange={onChange}
    />
  );
}

function ExpiryState({ secret }: { secret: Secret }) {
  const { t } = useLang();
  if (!secret.expiresAt) return <Muted>{t("neverExpires")}</Muted>;
  const left = new Date(secret.expiresAt).getTime() - Date.now();
  const expired = left <= 0;
  const soon = !expired && left < 7 * 86400_000;
  return (
    <span className="inline-flex flex-wrap items-center gap-x-2">
      <Status tone={expired ? "error" : soon ? "warning" : "success"}>
        {expired ? t("expired") : soon ? t("expiresSoon") : t("active")}
      </Status>
      <When at={secret.expiresAt} />
    </span>
  );
}

/** Where a secret may push, as the forms edit it. */
function usePushAccess(scope0: PushScope, repositories0: string[]) {
  const [scope, setScope] = useState<PushScope>(scope0);
  const [repositories, setRepositories] = useState<string[]>(repositories0);
  const [draft, setDraft] = useState("");
  const [invalid, setInvalid] = useState(false);
  return {
    scope,
    repositories,
    draft,
    invalid,
    setScope: (next: PushScope) => {
      setScope(next);
      setInvalid(false);
    },
    setDraft: (next: string) => {
      setDraft(next);
      setInvalid(false);
    },
    addDraft: () => {
      setRepositories(normalizeRepositories([...repositories, draft]));
      setDraft("");
      setInvalid(false);
    },
    remove: (repository: string) =>
      setRepositories(repositories.filter((item) => item !== repository)),
    /** The value to send, or null (and the field marked) when nothing is selected. */
    read: () => {
      const pushRepositories =
        scope === "selected" ? normalizeRepositories([...repositories, draft]) : [];
      if (scope === "selected" && pushRepositories.length === 0) {
        setInvalid(true);
        return null;
      }
      return { pushScope: scope, pushRepositories };
    },
  };
}

function PushAccessEditor({ access }: { access: ReturnType<typeof usePushAccess> }) {
  const { t } = useLang();
  return (
    <div className="flex flex-col gap-4">
      <RadioList
        label={t("pushScopeLabel")}
        description={t("accessHint")}
        value={access.scope}
        onChange={(value) => access.setScope(value as PushScope)}
      >
        <RadioListItem value="none" label={t("pushScopeNone")} description={t("pushScopeNoneHint")} />
        <RadioListItem value="all" label={t("pushScopeAll")} description={t("pushScopeAllHint")} />
        <RadioListItem
          value="selected"
          label={t("pushScopeSelected")}
          description={t("pushScopeSelectedHint")}
        />
      </RadioList>
      {access.scope === "selected" && (
        <div className="flex flex-col gap-3">
          <IdentInput
            label={t("allowedRepositories")}
            description={t("repositoryNameHint")}
            placeholder={t("repositoryNamePlaceholder")}
            value={access.draft}
            onChange={access.setDraft}
            onKeyDown={(event) => {
              if (event.nativeEvent.isComposing) return;
              if ((event.key === "Enter" && access.draft.trim()) || event.key === ",") {
                event.preventDefault();
                access.addDraft();
              }
            }}
            status={
              access.invalid
                ? { type: "error", message: t("selectedRepositoriesRequired") }
                : undefined
            }
          />
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              label={t("addRepository")}
              icon={<Plus {...ICON} />}
              isDisabled={!access.draft.trim()}
              onClick={access.addDraft}
            />
            {access.repositories.map((repository) => (
              <Token
                key={repository}
                label={repository}
                onRemove={() => access.remove(repository)}
              />
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function AccessSummary({ secret }: { secret: Secret }) {
  const { t } = useLang();
  const scope = secret.pushScope ?? (secret.canPush ? "all" : "none");
  const repositories = secret.pushRepositories ?? [];
  const shown = repositories.slice(0, 3);
  const hidden = repositories.slice(3);
  return (
    <div className="flex max-w-96 flex-col gap-1">
      <span className="flex flex-wrap items-center gap-x-3">
        <span>
          pull, {scope === "none" ? t("pushNone") : scope === "all" ? t("pushAll") : t("pushSelected")}
        </span>
        {secret.disabled && <Status tone="error">{t("disabled")}</Status>}
      </span>
      {scope === "selected" && (
        <span className="ident text-secondary" title={repositories.join("\n")}>
          {shown.join(", ")}
          {hidden.length > 0 && ` +${hidden.length}`}
        </span>
      )}
    </div>
  );
}

/** One-time reveal of a freshly generated secret, with ready-to-paste snippets. */
function SecretReveal({
  username,
  plaintext,
  onDone,
}: {
  username: string;
  plaintext: string;
  onDone: () => void;
}) {
  const { t } = useLang();
  const registry = useRegistryHost() ?? "<registry-host>";
  const ghaSnippet = [
    `# repo secrets: REGISTRY_HOST=${registry}, REGISTRY_USER=${username}, REGISTRY_PASS=<secret below>`,
    `- name: docker login`,
    `  run: echo "\${{ secrets.REGISTRY_PASS }}" | \\`,
    `    docker login "\${{ secrets.REGISTRY_HOST }}" -u "\${{ secrets.REGISTRY_USER }}" --password-stdin`,
  ].join("\n");
  return (
    <RevealDialog
      title={t("secretIssued")}
      subtitle={username}
      warning={t("shownOnce")}
      onDone={onDone}
    >
      <Snippet label={t("passphrase")} code={plaintext} />
      <Snippet
        label={t("dockerLogin")}
        code={`docker login ${registry} -u ${username} -p '${plaintext}'`}
      />
      <Snippet label={t("githubActions")} code={ghaSnippet} />
    </RevealDialog>
  );
}

interface Issued {
  username: string;
  plaintext: string;
}

function CreateDialog({
  onClose,
  onIssued,
}: {
  onClose: () => void;
  onIssued: (issued: Issued) => void;
}) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [description, setDescription] = useState("");
  const [expiresAt, setExpiresAt] = useState("");
  const access = usePushAccess("none", []);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    const push = access.read();
    if (!push) return;
    setBusy(true);
    setError(null);
    try {
      const response = await api.createSecret({
        username,
        description,
        expiresAt: expiryISO(expiresAt),
        ...push,
      });
      onIssued({ username: response.secret.username, plaintext: response.plaintext });
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      wide
      title={t("issueModalTitle")}
      submitLabel={busy ? t("generating") : t("generateSecret")}
      isBusy={busy}
      isDisabled={!username || !isFutureExpiry(expiresAt)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("accountId")}
        description={t("accountIdHint")}
        placeholder="github-action"
        value={username}
        onChange={(value) => setUsername(value.toLowerCase())}
        hasAutoFocus
      />
      <TextInput
        label={t("description")}
        placeholder={t("descriptionPlaceholder")}
        value={description}
        onChange={setDescription}
      />
      <PushAccessEditor access={access} />
      <ExpiryField value={expiresAt} onChange={setExpiresAt} />
    </FormDialog>
  );
}

function EditAccessDialog({
  secret,
  onClose,
  onSaved,
}: {
  secret: Secret;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLang();
  const access = usePushAccess(
    secret.pushScope ?? (secret.canPush ? "all" : "none"),
    secret.pushRepositories ?? [],
  );
  const [expiresAt, setExpiresAt] = useState(toLocalInput(secret.expiresAt));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async () => {
    const push = access.read();
    if (!push) return;
    setBusy(true);
    setError(null);
    try {
      await api.updateSecret(secret.id, {
        ...push,
        ...(expiresAt ? { expiresAt: expiryISO(expiresAt) } : { clearExpiresAt: true }),
      });
      onSaved();
      onClose();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      wide
      title={t("editAccessTitle")}
      subtitle={secret.username}
      submitLabel={busy ? t("saving") : t("saveAccess")}
      isBusy={busy}
      isDisabled={!isFutureExpiry(expiresAt)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <PushAccessEditor access={access} />
      <ExpiryField value={expiresAt} onChange={setExpiresAt} />
    </FormDialog>
  );
}

function RotateDialog({
  secret,
  onClose,
  onIssued,
}: {
  secret: Secret;
  onClose: () => void;
  onIssued: (issued: Issued) => void;
}) {
  const { t } = useLang();
  const [expiresAt, setExpiresAt] = useState(toLocalInput(secret.expiresAt));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const response = await api.rotateSecret(secret.id, expiryISO(expiresAt));
      onIssued({ username: secret.username, plaintext: response.plaintext });
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={t("rotate")}
      subtitle={secret.username}
      submitLabel={busy ? t("generating") : t("rotate")}
      isBusy={busy}
      isDisabled={!isFutureExpiry(expiresAt) || (!!secret.expiresAt && !expiresAt)}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <Banner status="warning" title={t("rotateWarn")} />
      <ExpiryField value={expiresAt} onChange={setExpiresAt} description={t("rotateExpiryHint")} />
    </FormDialog>
  );
}

export function Secrets() {
  const { t } = useLang();
  const [secrets, setSecrets] = useState<Secret[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Secret | null>(null);
  const [rotating, setRotating] = useState<Secret | null>(null);
  const [issued, setIssued] = useState<Issued | null>(null);

  const load = useCallback(() => {
    api
      .listSecrets()
      .then((response) => {
        setSecrets(response.secrets);
        setError(null);
      })
      .catch((err) => setError(errorText(err)));
  }, []);
  useEffect(load, [load]);

  const remove = async (secret: Secret) => {
    try {
      await api.deleteSecret(secret.id);
      load();
    } catch (err) {
      setError(errorText(err));
    }
  };

  const reveal = (next: Issued) => {
    setCreating(false);
    setRotating(null);
    setIssued(next);
  };

  const create = (
    <Button
      variant="primary"
      label={t("issueSecret")}
      icon={<Plus {...ICON} />}
      onClick={() => setCreating(true)}
    />
  );

  return (
    <Page>
      <PageHeader title={t("secretsTitle")} desc={t("secretsDesc")} actions={create} />
      <ErrorLine error={error} />
      {secrets === null ? (
        !error && <Loading />
      ) : secrets.length === 0 ? (
        <EmptyState title={t("secretsEmpty")} />
      ) : (
        <DataTable
          label={t("secretsTitle")}
          rows={secrets}
          rowKey={(secret) => secret.id}
          columns={[
            {
              key: "account",
              header: t("account"),
              cell: (secret) => (
                <span className="flex max-w-64 flex-col">
                  <span className="ident">{secret.username}</span>
                  {secret.description && <Text type="supporting">{secret.description}</Text>}
                </span>
              ),
            },
            { key: "access", header: t("access"), cell: (secret) => <AccessSummary secret={secret} /> },
            { key: "expiry", header: t("expiry"), cell: (secret) => <ExpiryState secret={secret} /> },
            { key: "used", header: t("lastUsed"), cell: (secret) => <When at={secret.lastUsedAt} /> },
            { key: "created", header: t("created"), cell: (secret) => <When at={secret.createdAt} /> },
          ]}
          actions={(secret) => (
            <Actions
              target={secret.username}
              primary={[
                { label: t("editAccess"), run: () => setEditing(secret) },
                { label: t("rotate"), run: () => setRotating(secret) },
              ]}
              more={[
                {
                  label: t("delete"),
                  confirm: t("deleteSecretWarn"),
                  danger: true,
                  run: () => remove(secret),
                },
              ]}
            />
          )}
        />
      )}
      {creating && <CreateDialog onClose={() => setCreating(false)} onIssued={reveal} />}
      {editing && (
        <EditAccessDialog secret={editing} onClose={() => setEditing(null)} onSaved={load} />
      )}
      {rotating && (
        <RotateDialog secret={rotating} onClose={() => setRotating(null)} onIssued={reveal} />
      )}
      {issued && (
        <SecretReveal
          {...issued}
          onDone={() => {
            setIssued(null);
            load();
          }}
        />
      )}
    </Page>
  );
}
