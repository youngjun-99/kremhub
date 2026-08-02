import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type Secret } from "../api";
import { useLang } from "../i18n";
import { Confirm, CopyButton, EmptyState, ErrorLine, Field, Loading, Modal, Toggle } from "../ui";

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
  // No real host here on purpose: the console deliberately does not know or
  // display the registry's external address.
  const ghaSnippet = [
    `# repo secrets: REGISTRY_HOST, REGISTRY_USER=${username}, REGISTRY_PASS=<secret below>`,
    `- name: docker login`,
    `  run: echo "\${{ secrets.REGISTRY_PASS }}" | \\`,
    `    docker login "\${{ secrets.REGISTRY_HOST }}" -u "\${{ secrets.REGISTRY_USER }}" --password-stdin`,
  ].join("\n");

  return (
    <Modal title={`${t("secretIssued")} // ${username}`} wide>
      <p className="mb-4 rounded-lg border border-amber/30 bg-amber/5 px-3 py-2 text-xs font-medium text-amber">
        {t("shownOnce")}
      </p>

      <div className="mb-5 flex items-center gap-2">
        <code className="snippet grow select-all">{plaintext}</code>
        <CopyButton text={plaintext} />
      </div>

      <Field label={t("dockerLogin")}>
        <div className="flex items-center gap-2">
          <code className="snippet grow">{`docker login <registry-host> -u ${username} -p '${plaintext}'`}</code>
          <CopyButton text={`docker login <registry-host> -u ${username} -p '${plaintext}'`} />
        </div>
      </Field>

      <Field label={t("githubActions")}>
        <div className="flex items-center gap-2">
          <code className="snippet grow">{ghaSnippet}</code>
          <CopyButton text={ghaSnippet} />
        </div>
      </Field>

      <button className="btn btn-primary mt-2 w-full" onClick={onDone}>
        {t("storedItClose")}
      </button>
    </Modal>
  );
}

function CreateModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useLang();
  const [username, setUsername] = useState("");
  const [description, setDescription] = useState("");
  const [canPush, setCanPush] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [issued, setIssued] = useState<{ username: string; plaintext: string } | null>(null);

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

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const res = await api.createSecret({ username, description, canPush });
      setIssued({ username: res.secret.username, plaintext: res.plaintext });
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={t("issueModalTitle")} onClose={onClose}>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("accountId")} hint={t("accountIdHint")}>
          <input
            className="field"
            value={username}
            onChange={(e) => setUsername(e.target.value.toLowerCase())}
            placeholder="github-action"
            autoFocus
            spellCheck={false}
          />
        </Field>
        <Field label={t("description")}>
          <input
            className="field"
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            placeholder={t("descriptionPlaceholder")}
          />
        </Field>
        <Field label={t("accessLabel")} hint={t("accessHint")}>
          <div className="flex items-center gap-2">
            <span className="badge">pull</span>
            <Toggle checked={canPush} onChange={setCanPush} labelOn="push" labelOff="push" />
          </div>
        </Field>
        <button className="btn btn-primary mt-2 w-full" disabled={busy || !username}>
          {busy ? t("generating") : t("generateSecret")}
        </button>
      </form>
    </Modal>
  );
}

export function Secrets() {
  const { t } = useLang();
  const [secrets, setSecrets] = useState<Secret[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);
  const [rotated, setRotated] = useState<{ username: string; plaintext: string } | null>(null);

  const load = useCallback(() => {
    api
      .listSecrets()
      .then((r) => setSecrets(r.secrets))
      .catch((e) => setError(String(e instanceof ApiError ? e.message : e)));
  }, []);
  useEffect(load, [load]);

  const rotate = async (s: Secret) => {
    try {
      const res = await api.rotateSecret(s.id);
      setRotated({ username: s.username, plaintext: res.plaintext });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    }
  };

  const togglePush = async (s: Secret) => {
    try {
      await api.updateSecret(s.id, { canPush: !s.canPush });
      load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    }
  };

  const remove = async (s: Secret) => {
    try {
      await api.deleteSecret(s.id);
      load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    }
  };

  return (
    <div>
      <div className="mb-5 flex items-center justify-between">
        <div>
          <h2 className="text-lg font-semibold text-ink">{t("secretsTitle")}</h2>
          <p className="mt-0.5 text-[13px] text-muted">{t("secretsDesc")}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setCreating(true)}>
          {t("issueSecret")}
        </button>
      </div>

      <ErrorLine error={error} />

      {secrets === null ? (
        <Loading />
      ) : secrets.length === 0 ? (
        <EmptyState>{t("secretsEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("account")}</th>
                <th>{t("access")}</th>
                <th>{t("description")}</th>
                <th>{t("lastUsed")}</th>
                <th>{t("created")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {secrets.map((s) => (
                <tr key={s.id}>
                  <td className="text-amber-hi">{s.username}</td>
                  <td>
                    <span className="inline-flex items-center gap-1.5">
                      <span className="badge">pull</span>
                      <button
                        onClick={() => togglePush(s)}
                        title={t("togglePushHint")}
                        className={`badge cursor-pointer transition-opacity ${
                          s.canPush
                            ? "badge-amber"
                            : "opacity-45 hover:opacity-100"
                        }`}
                      >
                        push {s.canPush ? "✓" : "+"}
                      </button>
                      {s.disabled && (
                        <span className="badge badge-danger">{t("disabled")}</span>
                      )}
                    </span>
                  </td>
                  <td className="max-w-56 truncate font-sans text-muted">{s.description || "—"}</td>
                  <td className="text-muted" title={formatDate(s.lastUsedAt)}>
                    {formatWhen(s.lastUsedAt)}
                  </td>
                  <td className="text-muted" title={formatDate(s.createdAt)}>
                    {formatWhen(s.createdAt)}
                  </td>
                  <td className="text-right whitespace-nowrap">
                    <span className="mr-2 inline-block">
                      <Confirm
                        message={t("rotateWarn")}
                        action={t("rotate")}
                        onConfirm={() => rotate(s)}
                      />
                    </span>
                    <Confirm
                      message={t("sure")}
                      action={t("delete")}
                      danger
                      onConfirm={() => remove(s)}
                    />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {creating && <CreateModal onClose={() => setCreating(false)} onCreated={load} />}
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
