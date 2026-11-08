import { useCallback, useEffect, useState } from "react";
import {
  api,
  ApiError,
  formatDate,
  formatWhen,
  type PushScope,
  type Secret,
} from "../api";
import { useLang } from "../i18n";
import { Icon } from "../icons";
import { useRegistryHost } from "../registry";
import {
  Callout,
  Confirm,
  CopyButton,
  EmptyState,
  ErrorLine,
  Field,
  Loading,
  Modal,
  PageHeader,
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

function accessInput(scope: PushScope, repositories: string[], draft: string) {
  return {
    pushScope: scope,
    pushRepositories:
      scope === "selected"
        ? normalizeRepositories([...repositories, draft])
        : [],
  };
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
}: {
  value: string;
  onChange: (value: string) => void;
}) {
  const { t } = useLang();
  return (
    <Field label={t("expiresAt")} hint={t("expiryHint")}>
      <input
        className="field"
        type="datetime-local"
        value={value}
        min={toLocalInput(new Date(Date.now() + 60_000).toISOString())}
        onChange={(e) => onChange(e.target.value)}
      />
    </Field>
  );
}

function ExpiryState({ secret }: { secret: Secret }) {
  const { t } = useLang();
  if (!secret.expiresAt)
    return <span className="badge">{t("neverExpires")}</span>;
  const expired = new Date(secret.expiresAt).getTime() <= Date.now();
  const soon =
    !expired &&
    new Date(secret.expiresAt).getTime() - Date.now() < 7 * 86400_000;
  return (
    <div>
      <span
        className={`badge ${expired ? "badge-danger" : soon ? "badge-warn" : "badge-ok"}`}
      >
        {expired ? t("expired") : soon ? t("expiresSoon") : t("active")}
      </span>
      <p
        className="mt-1 whitespace-nowrap text-xs text-muted"
        title={formatDate(secret.expiresAt)}
      >
        {formatWhen(secret.expiresAt)}
      </p>
    </div>
  );
}

function PushAccessEditor({
  idPrefix,
  scope,
  onScopeChange,
  repositories,
  onRepositoriesChange,
  draft,
  onDraftChange,
  invalid,
}: {
  idPrefix: string;
  scope: PushScope;
  onScopeChange: (scope: PushScope) => void;
  repositories: string[];
  onRepositoriesChange: (repositories: string[]) => void;
  draft: string;
  onDraftChange: (draft: string) => void;
  invalid: boolean;
}) {
  const { t } = useLang();
  const options: Array<{ value: PushScope; label: string; hint: string }> = [
    { value: "none", label: t("pushScopeNone"), hint: t("pushScopeNoneHint") },
    { value: "all", label: t("pushScopeAll"), hint: t("pushScopeAllHint") },
    {
      value: "selected",
      label: t("pushScopeSelected"),
      hint: t("pushScopeSelectedHint"),
    },
  ];

  const addDraft = () => {
    onRepositoriesChange(normalizeRepositories([...repositories, draft]));
    onDraftChange("");
  };

  return (
    <fieldset className="mb-4">
      <legend className="microlabel mb-1.5">{t("pushScopeLabel")}</legend>
      <p className="mb-2 font-sans text-xs text-muted">{t("accessHint")}</p>
      <div className="grid gap-2 sm:grid-cols-3">
        {options.map((option) => {
          const selected = scope === option.value;
          return (
            <label
              key={option.value}
              className={`cursor-pointer rounded-lg border px-3 py-2.5 transition-colors ${
                selected
                  ? "border-accent bg-accent/5"
                  : "border-line hover:border-line-hi"
              }`}
            >
              <span className="flex items-center gap-2 text-[13px] font-medium text-ink">
                <input
                  type="radio"
                  name={`${idPrefix}-push-scope`}
                  value={option.value}
                  checked={selected}
                  onChange={() => onScopeChange(option.value)}
                  className="accent-primary-600"
                />
                {option.label}
              </span>
              <span className="mt-1 block pl-5 font-sans text-[11px] leading-4 text-muted">
                {option.hint}
              </span>
            </label>
          );
        })}
      </div>

      {scope === "selected" && (
        <div className="mt-3 rounded-lg border border-line bg-raised/40 p-3">
          <label
            className="microlabel mb-1.5 block"
            htmlFor={`${idPrefix}-repository`}
          >
            {t("allowedRepositories")}
          </label>
          <div className="flex gap-2">
            <input
              id={`${idPrefix}-repository`}
              className="field min-w-0 grow"
              value={draft}
              onChange={(event) => onDraftChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === ",") {
                  event.preventDefault();
                  addDraft();
                }
              }}
              placeholder={t("repositoryNamePlaceholder")}
              spellCheck={false}
              autoCapitalize="none"
              aria-invalid={invalid}
              aria-describedby={`${idPrefix}-repository-hint${
                invalid ? ` ${idPrefix}-repository-error` : ""
              }`}
            />
            <button
              type="button"
              className="btn"
              onClick={addDraft}
              disabled={!draft.trim()}
            >
              {t("addRepository")}
            </button>
          </div>
          <p
            id={`${idPrefix}-repository-hint`}
            className="mt-1 font-sans text-xs text-muted"
          >
            {t("repositoryNameHint")}
          </p>
          {invalid && (
            <p
              id={`${idPrefix}-repository-error`}
              className="mt-1 text-xs text-danger"
              role="alert"
            >
              {t("selectedRepositoriesRequired")}
            </p>
          )}
          {repositories.length > 0 && (
            <ul
              className="mt-3 flex flex-wrap gap-1.5"
              aria-label={t("allowedRepositories")}
            >
              {repositories.map((repository) => (
                <li
                  key={repository}
                  className="badge inline-flex max-w-full items-center gap-1.5"
                >
                  <span className="max-w-64 truncate" title={repository}>
                    {repository}
                  </span>
                  <button
                    type="button"
                    className="-mr-1 rounded px-1 text-muted hover:text-danger"
                    onClick={() =>
                      onRepositoriesChange(
                        repositories.filter((item) => item !== repository),
                      )
                    }
                    aria-label={`${t("removeRepository")}: ${repository}`}
                  >
                    ×
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </fieldset>
  );
}

function AccessSummary({ secret }: { secret: Secret }) {
  const { t } = useLang();
  const scope = secret.pushScope ?? (secret.canPush ? "all" : "none");
  const repositories = secret.pushRepositories ?? [];

  const shown = repositories.slice(0, 3);
  const hidden = repositories.slice(3);
  return (
    <div className="flex max-w-96 flex-wrap items-center gap-1.5">
      <span className="badge">pull</span>
      <span className={`badge ${scope === "none" ? "" : "badge-accent"}`}>
        {scope === "none"
          ? t("pushNone")
          : scope === "all"
            ? t("pushAll")
            : t("pushSelected")}
      </span>
      {scope === "selected" &&
        shown.map((repository) => (
          <span
            key={repository}
            className="badge max-w-48 truncate font-mono font-medium"
            title={repository}
          >
            {repository}
          </span>
        ))}
      {hidden.length > 0 && (
        <span className="badge" title={hidden.join("\n")}>
          +{hidden.length} {t("moreRepositories")}
        </span>
      )}
      {secret.disabled && (
        <span className="badge badge-danger">{t("disabled")}</span>
      )}
    </div>
  );
}

/** One-time reveal of a freshly generated secret, with ready-to-paste snippets. */
function RevealPanel({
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
    <Modal title={t("secretIssued")} subtitle={username} wide>
      <Callout tone="warn" className="mb-4">
        {t("shownOnce")}
      </Callout>
      <div className="mb-5 flex items-center gap-2">
        <code className="snippet min-w-0 grow select-all">{plaintext}</code>
        <CopyButton text={plaintext} />
      </div>
      <Field label={t("dockerLogin")}>
        <div className="flex items-center gap-2">
          <code className="snippet min-w-0 grow">{`docker login ${registry} -u ${username} -p '${plaintext}'`}</code>
          <CopyButton
            text={`docker login ${registry} -u ${username} -p '${plaintext}'`}
          />
        </div>
      </Field>
      <Field label={t("githubActions")}>
        <div className="flex items-center gap-2">
          <code className="snippet min-w-0 grow">{ghaSnippet}</code>
          <CopyButton text={ghaSnippet} />
        </div>
      </Field>
      <button className="btn btn-primary mt-2 w-full" onClick={onDone}>
        {t("storedItClose")}
      </button>
    </Modal>
  );
}

function CreateModal({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: () => void;
}) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [description, setDescription] = useState("");
  const [expiresAt, setExpiresAt] = useState("");
  const [scope, setScope] = useState<PushScope>("none");
  const [repositories, setRepositories] = useState<string[]>([]);
  const [draft, setDraft] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [scopeInvalid, setScopeInvalid] = useState(false);
  const [busy, setBusy] = useState(false);
  const [issued, setIssued] = useState<{
    username: string;
    plaintext: string;
  } | null>(null);

  if (issued) {
    return (
      <RevealPanel
        username={issued.username}
        plaintext={issued.plaintext}
        onDone={() => {
          onCreated();
          onClose();
        }}
      />
    );
  }

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    const access = accessInput(scope, repositories, draft);
    if (scope === "selected" && access.pushRepositories.length === 0) {
      setScopeInvalid(true);
      return;
    }
    setScopeInvalid(false);
    setBusy(true);
    setError(null);
    try {
      const response = await api.createSecret({
        username,
        description,
        expiresAt: expiryISO(expiresAt),
        ...access,
      });
      setIssued({
        username: response.secret.username,
        plaintext: response.plaintext,
      });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={t("issueModalTitle")} onClose={onClose} wide>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("accountId")} hint={t("accountIdHint")}>
          <input
            className="field"
            value={username}
            onChange={(event) => setUsername(event.target.value.toLowerCase())}
            placeholder="github-action"
            autoFocus
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
          />
        </Field>
        <Field label={t("description")}>
          <input
            className="field"
            value={description}
            onChange={(event) => setDescription(event.target.value)}
            placeholder={t("descriptionPlaceholder")}
          />
        </Field>
        <ExpiryField value={expiresAt} onChange={setExpiresAt} />
        <PushAccessEditor
          idPrefix="create-secret"
          scope={scope}
          onScopeChange={(next) => {
            setScope(next);
            setScopeInvalid(false);
          }}
          repositories={repositories}
          onRepositoriesChange={(next) => {
            setRepositories(next);
            setScopeInvalid(false);
          }}
          draft={draft}
          onDraftChange={(next) => {
            setDraft(next);
            setScopeInvalid(false);
          }}
          invalid={scopeInvalid}
        />
        <button
          className="btn btn-primary mt-2 w-full"
          disabled={busy || !username || !isFutureExpiry(expiresAt)}
        >
          {busy ? t("generating") : t("generateSecret")}
        </button>
      </form>
    </Modal>
  );
}

function EditAccessModal({
  secret,
  onClose,
  onSaved,
}: {
  secret: Secret;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLang();
  const [scope, setScope] = useState<PushScope>(
    secret.pushScope ?? (secret.canPush ? "all" : "none"),
  );
  const [repositories, setRepositories] = useState<string[]>(
    secret.pushRepositories ?? [],
  );
  const [draft, setDraft] = useState("");
  const [expiresAt, setExpiresAt] = useState(toLocalInput(secret.expiresAt));
  const [error, setError] = useState<string | null>(null);
  const [scopeInvalid, setScopeInvalid] = useState(false);
  const [busy, setBusy] = useState(false);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    const access = accessInput(scope, repositories, draft);
    if (scope === "selected" && access.pushRepositories.length === 0) {
      setScopeInvalid(true);
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api.updateSecret(secret.id, {
        ...access,
        ...(expiresAt
          ? { expiresAt: expiryISO(expiresAt) }
          : { clearExpiresAt: true }),
      });
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal
      title={t("editAccessTitle")}
      subtitle={secret.username}
      onClose={onClose}
      wide
    >
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <div className="mb-4 flex items-center gap-2">
          <span className="badge">pull</span>
          <span className="text-xs text-muted">{t("accessHint")}</span>
        </div>
        <PushAccessEditor
          idPrefix={`edit-secret-${secret.id}`}
          scope={scope}
          onScopeChange={(next) => {
            setScope(next);
            setScopeInvalid(false);
          }}
          repositories={repositories}
          onRepositoriesChange={(next) => {
            setRepositories(next);
            setScopeInvalid(false);
          }}
          draft={draft}
          onDraftChange={(next) => {
            setDraft(next);
            setScopeInvalid(false);
          }}
          invalid={scopeInvalid}
        />
        <ExpiryField value={expiresAt} onChange={setExpiresAt} />
        <button
          className="btn btn-primary w-full"
          disabled={busy || !isFutureExpiry(expiresAt)}
        >
          {busy ? t("saving") : t("saveAccess")}
        </button>
      </form>
    </Modal>
  );
}

function RotateModal({
  secret,
  onClose,
  onRotated,
}: {
  secret: Secret;
  onClose: () => void;
  onRotated: (plaintext: string) => void;
}) {
  const { t } = useLang();
  const [expiresAt, setExpiresAt] = useState(toLocalInput(secret.expiresAt));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  return (
    <Modal title={t("rotate")} subtitle={secret.username} onClose={onClose}>
      <Callout tone="warn" className="mb-4">
        {t("rotateWarn")}
      </Callout>
      <ExpiryField value={expiresAt} onChange={setExpiresAt} />
      <p className="-mt-2 mb-4 text-xs leading-relaxed text-muted">{t("rotateExpiryHint")}</p>
      <ErrorLine error={error} />
      <button
        className="btn btn-primary w-full"
        disabled={
          busy ||
          !isFutureExpiry(expiresAt) ||
          (!!secret.expiresAt && !expiresAt)
        }
        onClick={async () => {
          setBusy(true);
          setError(null);
          try {
            const response = await api.rotateSecret(
              secret.id,
              expiryISO(expiresAt),
            );
            onRotated(response.plaintext);
            onClose();
          } catch (err) {
            setError(err instanceof ApiError ? err.message : String(err));
            setBusy(false);
          }
        }}
      >
        {busy ? t("generating") : t("rotate")}
      </button>
    </Modal>
  );
}

export function Secrets() {
  const { t } = useLang();
  const [secrets, setSecrets] = useState<Secret[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<Secret | null>(null);
  const [rotating, setRotating] = useState<Secret | null>(null);
  const [rotated, setRotated] = useState<{
    username: string;
    plaintext: string;
  } | null>(null);

  const load = useCallback(() => {
    api
      .listSecrets()
      .then((response) => {
        setSecrets(response.secrets);
        setError(null);
      })
      .catch((err) =>
        setError(String(err instanceof ApiError ? err.message : err)),
      );
  }, []);
  useEffect(load, [load]);

  const remove = async (secret: Secret) => {
    try {
      await api.deleteSecret(secret.id);
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    }
  };

  const actions = (secret: Secret, mobile = false) => (
    <div
      className={
        mobile
          ? "grid grid-cols-3 gap-2 [&>button]:w-full"
          : "inline-flex justify-end gap-1.5"
      }
    >
      <button type="button" className="btn btn-sm" onClick={() => setEditing(secret)}>
        {t("editAccess")}
      </button>
      <button type="button" className="btn btn-sm" onClick={() => setRotating(secret)}>
        {t("rotate")}
      </button>
      <Confirm
        message={t("deleteSecretWarn")}
        action={t("delete")}
        target={secret.username}
        danger
        small
        onConfirm={() => remove(secret)}
      />
    </div>
  );

  return (
    <div>
      <PageHeader
        title={t("secretsTitle")}
        desc={t("secretsDesc")}
        actions={
          <button
            type="button"
            className="btn btn-primary w-full sm:w-auto"
            onClick={() => setCreating(true)}
          >
            <Icon name="plus" />
            {t("issueSecret")}
          </button>
        }
      />

      <ErrorLine error={error} />

      {secrets === null ? (
        <Loading />
      ) : secrets.length === 0 ? (
        <EmptyState
          action={
            <button type="button" className="btn" onClick={() => setCreating(true)}>
              <Icon name="plus" />
              {t("issueSecret")}
            </button>
          }
        >
          {t("secretsEmpty")}
        </EmptyState>
      ) : (
        <>
          <div className="panel hidden md:block">
            <div className="overflow-x-auto">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>{t("account")}</th>
                    <th>{t("access")}</th>
                    <th>{t("description")}</th>
                    <th>{t("lastUsed")}</th>
                    <th>{t("expiry")}</th>
                    <th>{t("created")}</th>
                    <th className="text-right">{t("ops")}</th>
                  </tr>
                </thead>
                <tbody>
                  {secrets.map((secret) => (
                    <tr key={secret.id}>
                      <td>
                        <span className="ident">{secret.username}</span>
                      </td>
                      <td>
                        <AccessSummary secret={secret} />
                      </td>
                      <td className="max-w-56 truncate text-muted" title={secret.description}>
                        {secret.description || "—"}
                      </td>
                      <td
                        className="cell-nowrap text-muted"
                        title={formatDate(secret.lastUsedAt)}
                      >
                        {formatWhen(secret.lastUsedAt)}
                      </td>
                      <td>
                        <ExpiryState secret={secret} />
                      </td>
                      <td
                        className="cell-nowrap text-muted"
                        title={formatDate(secret.createdAt)}
                      >
                        {formatWhen(secret.createdAt)}
                      </td>
                      <td className="cell-actions">{actions(secret)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          <div className="space-y-3 md:hidden">
            {secrets.map((secret) => (
              <article key={secret.id} className="panel p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <h2 className="ident truncate text-sm">
                      {secret.username}
                    </h2>
                    <p className="mt-1 text-xs text-muted">
                      {secret.description || "—"}
                    </p>
                  </div>
                  {secret.lastUsedAt && (
                    <span
                      className="shrink-0 text-xs text-muted"
                      title={formatDate(secret.lastUsedAt)}
                    >
                      {t("lastUsed")} {formatWhen(secret.lastUsedAt)}
                    </span>
                  )}
                </div>
                <div className="my-3">
                  <AccessSummary secret={secret} />
                </div>
                <div className="mb-3">
                  <ExpiryState secret={secret} />
                </div>
                {actions(secret, true)}
              </article>
            ))}
          </div>
        </>
      )}

      {creating && (
        <CreateModal onClose={() => setCreating(false)} onCreated={load} />
      )}
      {editing && (
        <EditAccessModal
          secret={editing}
          onClose={() => setEditing(null)}
          onSaved={load}
        />
      )}
      {rotating && (
        <RotateModal
          secret={rotating}
          onClose={() => setRotating(null)}
          onRotated={(plaintext) =>
            setRotated({ username: rotating.username, plaintext })
          }
        />
      )}
      {rotated && (
        <RevealPanel
          username={rotated.username}
          plaintext={rotated.plaintext}
          onDone={() => {
            setRotated(null);
            load();
          }}
        />
      )}
    </div>
  );
}
