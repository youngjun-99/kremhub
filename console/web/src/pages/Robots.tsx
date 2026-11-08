import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type PushScope, type Robot } from "../api";
import { useLang, type MsgKey } from "../i18n";
import { Icon } from "../icons";
import { Callout, Confirm, CopyButton, EmptyState, ErrorLine, Field, Loading, Modal, PageHeader } from "../ui";

function repositories(raw: string): string[] {
  return raw.split(",").map((v) => v.trim()).filter(Boolean);
}

const SCOPES: Array<{ value: PushScope; label: MsgKey }> = [
  { value: "none", label: "pushScopeNone" },
  { value: "all", label: "pushScopeAll" },
  { value: "selected", label: "pushScopeSelected" },
];

function ScopeSelect({
  value,
  onChange,
}: {
  value: PushScope;
  onChange: (v: PushScope) => void;
}) {
  const { t } = useLang();
  return (
    <select className="field" value={value} onChange={(e) => onChange(e.target.value as PushScope)}>
      {SCOPES.map((s) => (
        <option key={s.value} value={s.value}>
          {t(s.label)}
        </option>
      ))}
    </select>
  );
}

/** One-time token reveal after create or rotate. */
function TokenPanel({
  username,
  token,
  onClose,
}: {
  username: string;
  token: string;
  onClose: () => void;
}) {
  const { t } = useLang();
  return (
    <Modal title={t("robotTokenTitle")} subtitle={username} onClose={onClose}>
      <Callout tone="warn" className="mb-4">
        {t("robotTokenOnce")}
      </Callout>
      <div className="flex items-center gap-2">
        <code className="snippet min-w-0 grow select-all">{token}</code>
        <CopyButton text={token} />
      </div>
      <button type="button" className="btn btn-primary mt-5 w-full" onClick={onClose}>
        {t("storedItClose")}
      </button>
    </Modal>
  );
}

function RobotModal({ onClose, onCreated }: { onClose: () => void; onCreated: () => void }) {
  const { t } = useLang();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [expiry, setExpiry] = useState("");
  const [pullScope, setPullScope] = useState<PushScope>("all");
  const [pushScope, setPushScope] = useState<PushScope>("none");
  const [pullRepos, setPullRepos] = useState("");
  const [pushRepos, setPushRepos] = useState("");
  const [token, setToken] = useState("");
  const [username, setUsername] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  if (token) {
    return (
      <TokenPanel
        username={username}
        token={token}
        onClose={() => {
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
      const result = await api.createRobot({
        name,
        description,
        enabled: true,
        expiresAt: expiry ? new Date(expiry).toISOString() : undefined,
        pullScope,
        pullRepositories: pullScope === "selected" ? repositories(pullRepos) : [],
        pushScope,
        pushRepositories: pushScope === "selected" ? repositories(pushRepos) : [],
      });
      setToken(result.token);
      setUsername(result.robot.username);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={t("createRobot")} onClose={onClose}>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("name")}>
          <input
            className="field"
            value={name}
            onChange={(e) => setName(e.target.value.toLowerCase())}
            autoFocus
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
            placeholder="ci-builder"
          />
        </Field>
        <Field label={t("description")}>
          <input className="field" value={description} onChange={(e) => setDescription(e.target.value)} />
        </Field>
        <Field label={t("expiresAt")} hint={t("expiryHint")}>
          <input className="field" type="datetime-local" value={expiry} onChange={(e) => setExpiry(e.target.value)} />
        </Field>
        <Field label={t("pullScopeLabel")}>
          <ScopeSelect value={pullScope} onChange={setPullScope} />
        </Field>
        {pullScope === "selected" && (
          <Field label={t("allowedRepositories")} hint={t("repositoryNameHint")}>
            <input
              className="field font-mono"
              value={pullRepos}
              onChange={(e) => setPullRepos(e.target.value)}
              placeholder="org/app, team/image"
              autoCapitalize="none"
              spellCheck={false}
            />
          </Field>
        )}
        <Field label={t("pushScopeLabel")}>
          <ScopeSelect value={pushScope} onChange={setPushScope} />
        </Field>
        {pushScope === "selected" && (
          <Field label={t("allowedRepositories")} hint={t("repositoryNameHint")}>
            <input
              className="field font-mono"
              value={pushRepos}
              onChange={(e) => setPushRepos(e.target.value)}
              placeholder="org/app, team/image"
              autoCapitalize="none"
              spellCheck={false}
            />
          </Field>
        )}
        <button className="btn btn-primary mt-1 w-full" disabled={busy || !name}>
          {busy ? t("creating") : t("createRobot")}
        </button>
      </form>
    </Modal>
  );
}

function scopeBadge(kind: "pull" | "push", scope: PushScope) {
  return `${kind} ${scope}`;
}

export function Robots() {
  const { t } = useLang();
  const [items, setItems] = useState<Robot[] | null>(null);
  const [creating, setCreating] = useState(false);
  const [oneTime, setOneTime] = useState<{ username: string; token: string } | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(
    () =>
      api
        .listRobots()
        .then((r) => setItems(r.robots))
        .catch((e) => setError(e instanceof ApiError ? e.message : String(e))),
    [],
  );
  useEffect(() => {
    void load();
  }, [load]);

  const fail = (e: unknown) => setError(e instanceof ApiError ? e.message : String(e));

  const create = (
    <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
      <Icon name="plus" />
      {t("createRobot")}
    </button>
  );

  return (
    <div>
      <PageHeader level={2} title={t("robotsTitle")} desc={t("robotsDesc")} actions={create} />
      <ErrorLine error={error} />
      {items === null ? (
        <Loading />
      ) : items.length === 0 ? (
        <EmptyState>{t("robotsEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("name")}</th>
                <th>{t("access")}</th>
                <th>{t("expiry")}</th>
                <th>{t("lastUsed")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {items.map((robot) => (
                <tr key={robot.id}>
                  <td>
                    <p className="font-medium">{robot.name}</p>
                    <p className="font-mono text-xs text-muted">{robot.username}</p>
                  </td>
                  <td>
                    <span className="inline-flex flex-wrap gap-1.5">
                      <span className="badge">{scopeBadge("pull", robot.pullScope)}</span>
                      <span className={`badge ${robot.pushScope === "none" ? "" : "badge-accent"}`}>
                        {scopeBadge("push", robot.pushScope)}
                      </span>
                      {!robot.enabled && <span className="badge badge-danger">{t("disabled")}</span>}
                    </span>
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(robot.expiresAt)}>
                    {formatWhen(robot.expiresAt)}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(robot.lastUsedAt)}>
                    {formatWhen(robot.lastUsedAt)}
                  </td>
                  <td className="cell-actions">
                    <span className="inline-flex gap-1.5">
                      <button
                        type="button"
                        className="btn btn-sm"
                        onClick={async () => {
                          try {
                            await api.updateRobot(robot.id, { enabled: !robot.enabled });
                            void load();
                          } catch (e) {
                            fail(e);
                          }
                        }}
                      >
                        {robot.enabled ? t("disable") : t("enable")}
                      </button>
                      <Confirm
                        message={t("rotateWarn")}
                        action={t("rotate")}
                        target={robot.username}
                        small
                        onConfirm={async () => {
                          try {
                            const r = await api.rotateRobot(robot.id);
                            setOneTime({ username: r.robot.username, token: r.token });
                          } catch (e) {
                            fail(e);
                          }
                        }}
                      />
                      <Confirm
                        message={t("revokeRobotWarn")}
                        action={t("revoke")}
                        target={robot.username}
                        danger
                        small
                        onConfirm={async () => {
                          try {
                            await api.deleteRobot(robot.id);
                            void load();
                          } catch (e) {
                            fail(e);
                          }
                        }}
                      />
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {creating && <RobotModal onClose={() => setCreating(false)} onCreated={() => void load()} />}
      {oneTime && (
        <TokenPanel
          username={oneTime.username}
          token={oneTime.token}
          onClose={() => setOneTime(null)}
        />
      )}
    </div>
  );
}
