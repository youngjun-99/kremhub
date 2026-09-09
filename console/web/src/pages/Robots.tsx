import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatWhen, type PushScope, type Robot } from "../api";
import { useLang } from "../i18n";
import { Confirm, EmptyState, ErrorLine, Field, Loading, Modal } from "../ui";

function repositories(raw: string): string[] {
  return raw.split(",").map((v) => v.trim()).filter(Boolean);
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

  if (token) return (
    <Modal title={t("robotTokenTitle")} onClose={() => { onCreated(); onClose(); }}>
      <p className="mb-3 text-xs text-danger">{t("robotTokenOnce")}</p>
      <p className="mb-2 font-mono text-xs">{username}</p>
      <pre className="overflow-auto rounded-lg bg-raised p-3 text-xs">{token}</pre>
      <button className="btn btn-primary mt-4 w-full" onClick={() => { onCreated(); onClose(); }}>{t("storedItClose")}</button>
    </Modal>
  );

  return (
    <Modal title={t("createRobot")} onClose={onClose}>
      <form onSubmit={async (e) => {
        e.preventDefault(); setBusy(true); setError(null);
        try {
          const result = await api.createRobot({
            name, description, enabled: true,
            expiresAt: expiry ? new Date(expiry).toISOString() : undefined,
            pullScope, pullRepositories: pullScope === "selected" ? repositories(pullRepos) : [],
            pushScope, pushRepositories: pushScope === "selected" ? repositories(pushRepos) : [],
          });
          setToken(result.token); setUsername(result.robot.username);
        } catch (err) { setError(err instanceof ApiError ? err.message : String(err)); setBusy(false); }
      }}>
        <ErrorLine error={error} />
        <Field label={t("name")}><input className="field" value={name} onChange={(e) => setName(e.target.value.toLowerCase())} autoFocus /></Field>
        <Field label={t("description")}><input className="field" value={description} onChange={(e) => setDescription(e.target.value)} /></Field>
        <Field label={t("expiresAt")}><input className="field" type="datetime-local" value={expiry} onChange={(e) => setExpiry(e.target.value)} /></Field>
        <Field label={t("pullScopeLabel")}>
          <select className="field" value={pullScope} onChange={(e) => setPullScope(e.target.value as PushScope)}><option value="none">none</option><option value="all">all</option><option value="selected">selected</option></select>
        </Field>
        {pullScope === "selected" && <Field label={t("allowedRepositories")}><input className="field" value={pullRepos} onChange={(e) => setPullRepos(e.target.value)} placeholder="org/app, team/image" /></Field>}
        <Field label={t("pushScopeLabel")}>
          <select className="field" value={pushScope} onChange={(e) => setPushScope(e.target.value as PushScope)}><option value="none">none</option><option value="all">all</option><option value="selected">selected</option></select>
        </Field>
        {pushScope === "selected" && <Field label={t("allowedRepositories")}><input className="field" value={pushRepos} onChange={(e) => setPushRepos(e.target.value)} placeholder="org/app, team/image" /></Field>}
        <button className="btn btn-primary w-full" disabled={busy || !name}>{busy ? t("creating") : t("createRobot")}</button>
      </form>
    </Modal>
  );
}

export function Robots() {
  const { t } = useLang();
  const [items, setItems] = useState<Robot[] | null>(null);
  const [creating, setCreating] = useState(false);
  const [oneTime, setOneTime] = useState<{ username: string; token: string } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => api.listRobots().then((r) => setItems(r.robots)).catch((e) => setError(e instanceof ApiError ? e.message : String(e))), []);
  useEffect(() => { void load(); }, [load]);
  return <div>
    <div className="mb-5 flex items-center justify-between"><div><h2 className="text-lg font-semibold">{t("robotsTitle")}</h2><p className="text-[13px] text-muted">{t("robotsDesc")}</p></div><button className="btn btn-primary" onClick={() => setCreating(true)}>+ {t("createRobot")}</button></div>
    <ErrorLine error={error} />
    {items === null ? <Loading /> : items.length === 0 ? <EmptyState>{t("robotsEmpty")}</EmptyState> : <div className="panel overflow-x-auto"><table className="data-table"><thead><tr><th>{t("name")}</th><th>{t("access")}</th><th>{t("expiry")}</th><th>{t("lastUsed")}</th><th className="text-right">{t("ops")}</th></tr></thead><tbody>{items.map((robot) => <tr key={robot.id}>
      <td><p className="font-medium">{robot.name}</p><p className="font-mono text-xs text-muted">{robot.username}</p></td>
      <td><span className="badge">pull {robot.pullScope}</span> <span className="badge">push {robot.pushScope}</span>{!robot.enabled && <span className="badge badge-danger ml-1">{t("disabled")}</span>}</td>
      <td>{formatWhen(robot.expiresAt)}</td><td>{formatWhen(robot.lastUsedAt)}</td>
      <td className="space-x-1 text-right"><button className="btn" onClick={async () => { try { await api.updateRobot(robot.id, { enabled: !robot.enabled }); load(); } catch (e) { setError(e instanceof ApiError ? e.message : String(e)); } }}>{robot.enabled ? t("disable") : t("enable")}</button><button className="btn" onClick={async () => { try { const r = await api.rotateRobot(robot.id); setOneTime({ username: r.robot.username, token: r.token }); } catch (e) { setError(e instanceof ApiError ? e.message : String(e)); } }}>{t("rotate")}</button><Confirm message={t("revokeRobotWarn")} action={t("revoke")} danger onConfirm={async () => { await api.deleteRobot(robot.id); load(); }} /></td>
    </tr>)}</tbody></table></div>}
    {creating && <RobotModal onClose={() => setCreating(false)} onCreated={load} />}
    {oneTime && <Modal title={t("robotTokenTitle")} onClose={() => setOneTime(null)}><p className="mb-3 text-xs text-danger">{t("robotTokenOnce")}</p><p className="mb-2 font-mono text-xs">{oneTime.username}</p><pre className="overflow-auto rounded-lg bg-raised p-3 text-xs">{oneTime.token}</pre><button className="btn btn-primary mt-4 w-full" onClick={() => setOneTime(null)}>{t("storedItClose")}</button></Modal>}
  </div>;
}
