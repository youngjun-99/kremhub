import { useCallback, useEffect, useState } from "react";
import {
  api,
  ApiError,
  formatWhen,
  type Role,
  type RetentionResult,
  type TagImmutabilityRule,
  type TagRetentionRule,
} from "../api";
import { useLang } from "../i18n";
import { Confirm, EmptyState, ErrorLine, Field, Loading, Modal } from "../ui";

function RuleModal({
  rule,
  onClose,
  onSaved,
}: {
  rule?: TagImmutabilityRule;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLang();
  const [repositoryGlob, setRepositoryGlob] = useState(
    rule?.repositoryGlob ?? "",
  );
  const [tagGlob, setTagGlob] = useState(rule?.tagGlob ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const input = { repositoryGlob, tagGlob };
      if (rule) await api.updateTagRule(rule.id, input);
      else await api.createTagRule(input);
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal title={rule ? t("editRule") : t("createRule")} onClose={onClose}>
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("repositoryGlob")} hint={t("repositoryGlobHint")}>
          <input
            className="field font-mono"
            value={repositoryGlob}
            onChange={(e) => setRepositoryGlob(e.target.value)}
            placeholder="production/**"
            autoFocus
          />
        </Field>
        <Field label={t("tagGlob")} hint={t("tagGlobHint")}>
          <input
            className="field font-mono"
            value={tagGlob}
            onChange={(e) => setTagGlob(e.target.value)}
            placeholder="v[0-9]*"
          />
        </Field>
        <button
          className="btn btn-primary w-full"
          disabled={busy || !repositoryGlob || !tagGlob}
        >
          {busy ? t("saving") : t("save")}
        </button>
      </form>
    </Modal>
  );
}

function RetentionRuleModal({
  rule,
  onClose,
  onSaved,
}: {
  rule?: TagRetentionRule;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLang();
  const [repository, setRepository] = useState(rule?.repository ?? "");
  const [keepCount, setKeepCount] = useState(String(rule?.keepCount ?? 10));
  const [preserveRegex, setPreserveRegex] = useState(
    rule?.preserveRegex ?? "^v\\d",
  );
  const [untaggedDays, setUntaggedDays] = useState(
    String(rule?.untaggedDays ?? 30),
  );
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const keep = Number(keepCount);
  const days = Number(untaggedDays);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    const input = {
      repository,
      keepCount: keep,
      preserveRegex,
      untaggedDays: days,
      enabled: false,
    };
    try {
      if (rule) await api.updateTagRetentionRule(rule.id, input);
      else await api.createTagRetentionRule(input);
      onSaved();
      onClose();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
      setBusy(false);
    }
  };

  return (
    <Modal
      title={rule ? t("editRetentionRule") : t("createRetentionRule")}
      onClose={onClose}
    >
      <form onSubmit={submit}>
        <ErrorLine error={error} />
        <Field label={t("repository")} hint={t("retentionRepositoryHint")}>
          <input
            className="field font-mono"
            value={repository}
            onChange={(e) => setRepository(e.target.value)}
            placeholder="production/service"
            autoFocus
          />
        </Field>
        <Field label={t("retentionKeepCount")} hint={t("retentionKeepCountHint")}>
          <input
            className="field"
            type="number"
            min={0}
            max={10000}
            value={keepCount}
            onChange={(e) => setKeepCount(e.target.value)}
          />
        </Field>
        <Field label={t("retentionPreserveRegex")} hint={t("retentionPreserveRegexHint")}>
          <input
            className="field font-mono"
            value={preserveRegex}
            onChange={(e) => setPreserveRegex(e.target.value)}
            placeholder="^v\\d"
          />
        </Field>
        <Field label={t("retentionUntaggedDays")} hint={t("retentionUntaggedDaysHint")}>
          <input
            className="field"
            type="number"
            min={0}
            max={36500}
            value={untaggedDays}
            onChange={(e) => setUntaggedDays(e.target.value)}
          />
        </Field>
        {rule && <p className="mb-3 text-xs text-amber">{t("retentionEditDisables")}</p>}
        <button
          className="btn btn-primary w-full"
          disabled={
            busy ||
            !repository ||
            !Number.isInteger(keep) ||
            !Number.isInteger(days) ||
            (keep === 0 && days === 0)
          }
        >
          {busy ? t("saving") : t("save")}
        </button>
      </form>
    </Modal>
  );
}

function RetentionPolicies() {
  const { t } = useLang();
  const [rules, setRules] = useState<TagRetentionRule[] | null>(null);
  const [editing, setEditing] = useState<TagRetentionRule | null | "new">(null);
  const [preview, setPreview] = useState<RetentionResult | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listTagRetentionRules()
      .then((result) => {
        setRules(result.rules);
        setError(null);
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : String(err)));
  }, []);
  useEffect(load, [load]);

  const updateEnabled = async (rule: TagRetentionRule, enabled: boolean) => {
    setBusy(rule.id);
    setError(null);
    try {
      await api.updateTagRetentionRule(rule.id, {
        repository: rule.repository,
        keepCount: rule.keepCount,
        preserveRegex: rule.preserveRegex,
        untaggedDays: rule.untaggedDays,
        enabled,
      });
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const dryRun = async (rule: TagRetentionRule) => {
    setBusy(rule.id);
    setError(null);
    try {
      setPreview(await api.previewTagRetentionRule(rule.id));
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const run = async (rule: TagRetentionRule) => {
    setBusy(rule.id);
    setError(null);
    try {
      setPreview(await api.runTagRetentionRule(rule.id));
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    } finally {
      setBusy(null);
    }
  };

  const remove = async (rule: TagRetentionRule) => {
    try {
      await api.deleteTagRetentionRule(rule.id);
      if (preview?.ruleId === rule.id) setPreview(null);
      load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : String(err));
    }
  };

  return (
    <section className="mt-10 border-t border-line pt-8">
      <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-lg font-semibold text-ink">{t("retentionTitle")}</h2>
          <p className="mt-0.5 text-[13px] text-muted">{t("retentionDesc")}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setEditing("new")}>
          {t("addRetentionRule")}
        </button>
      </div>
      <div className="mb-5 rounded-xl border border-amber/25 bg-amber/5 p-4 text-[13px] leading-relaxed text-muted">
        {t("retentionSafety")}
      </div>
      <ErrorLine error={error} />
      {rules === null ? (
        <Loading />
      ) : rules.length === 0 ? (
        <EmptyState>{t("retentionEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[920px]">
            <thead>
              <tr>
                <th>{t("repository")}</th>
                <th>{t("retentionKeepCount")}</th>
                <th>{t("retentionPreserveRegex")}</th>
                <th>{t("retentionUntaggedDays")}</th>
                <th>{t("active")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => (
                <tr key={rule.id}>
                  <td><code>{rule.repository}</code></td>
                  <td>{rule.keepCount || "—"}</td>
                  <td><code>{rule.preserveRegex || "—"}</code></td>
                  <td>{rule.untaggedDays || "—"}</td>
                  <td><span className="badge">{rule.enabled ? t("active") : t("disabled")}</span></td>
                  <td>
                    <div className="flex justify-end gap-2">
                      <button className="btn" disabled={busy === rule.id} onClick={() => dryRun(rule)}>
                        {t("retentionPreview")}
                      </button>
                      <button
                        className="btn"
                        disabled={busy === rule.id || (!rule.previewedAt && !rule.enabled)}
                        onClick={() => updateEnabled(rule, !rule.enabled)}
                      >
                        {rule.enabled ? t("retentionDisable") : t("retentionEnable")}
                      </button>
                      {rule.previewedAt && (
                        <Confirm
                          action={t("retentionRun")}
                          message={t("retentionRunWarn")}
                          target={rule.repository}
                          danger
                          onConfirm={() => run(rule)}
                        />
                      )}
                      <button className="btn" onClick={() => setEditing(rule)}>{t("edit")}</button>
                      <Confirm
                        action={t("delete")}
                        message={t("deleteRuleWarn")}
                        target={rule.repository}
                        danger
                        onConfirm={() => remove(rule)}
                      />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {preview && (
        <div className="panel mt-5 p-4">
          <h3 className="font-semibold text-ink">
            {preview.dryRun ? t("retentionPreviewResult") : t("retentionRunResult")}
          </h3>
          <p className="mt-1 text-sm text-muted">
            {preview.decisions.filter((decision) => !decision.protected).length} {t("retentionCandidates")}
          </p>
          <div className="mt-3 max-h-72 overflow-auto">
            {preview.decisions.map((decision, index) => (
              <div key={`${decision.action}-${decision.tag ?? decision.digest}-${index}`} className="border-t border-line py-2 text-xs">
                <code>{decision.tag ?? decision.digest}</code>{" "}
                <span className={decision.protected ? "text-ok" : "text-danger"}>
                  {decision.protected ? decision.protectionReason : decision.reason}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}
      {editing && (
        <RetentionRuleModal
          rule={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
        />
      )}
    </section>
  );
}

export function Policies({ role }: { role: Role }) {
  const { t } = useLang();
  const [rules, setRules] = useState<TagImmutabilityRule[] | null>(null);
  const [editing, setEditing] = useState<TagImmutabilityRule | null | "new">(
    null,
  );
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listTagRules()
      .then((r) => {
        setRules(r.rules);
        setError(null);
      })
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);
  useEffect(load, [load]);

  const remove = async (rule: TagImmutabilityRule) => {
    try {
      await api.deleteTagRule(rule.id);
      load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : String(e));
    }
  };

  return (
    <div>
      <div className="mb-5 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-lg font-semibold text-ink">
            {t("policiesTitle")}
          </h2>
          <p className="mt-0.5 text-[13px] text-muted">{t("policiesDesc")}</p>
        </div>
        <button className="btn btn-primary" onClick={() => setEditing("new")}>
          {t("addRule")}
        </button>
      </div>
      <div className="mb-5 rounded-xl border border-amber/25 bg-amber/5 p-4 text-[13px] leading-relaxed text-muted">
        <strong className="text-ink">{t("globSemanticsTitle")}</strong>{" "}
        {t("globSemantics")}
        <p className="mt-1 text-danger">{t("immutabilityProtection")}</p>
      </div>
      <ErrorLine error={error} />
      {rules === null ? (
        <Loading />
      ) : rules.length === 0 ? (
        <EmptyState>{t("rulesEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table min-w-[680px]">
            <thead>
              <tr>
                <th>{t("repositoryGlob")}</th>
                <th>{t("tagGlob")}</th>
                <th>{t("updated")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {rules.map((rule) => (
                <tr key={rule.id}>
                  <td>
                    <code className="text-amber-hi">{rule.repositoryGlob}</code>
                  </td>
                  <td>
                    <code>{rule.tagGlob}</code>
                  </td>
                  <td className="text-muted">{formatWhen(rule.updatedAt)}</td>
                  <td>
                    <div className="flex justify-end gap-2">
                      <button className="btn" onClick={() => setEditing(rule)}>
                        {t("edit")}
                      </button>
                      <Confirm
                        action={t("delete")}
                        message={t("deleteRuleWarn")}
                        target={`${rule.repositoryGlob} : ${rule.tagGlob}`}
                        danger
                        onConfirm={() => remove(rule)}
                      />
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {editing && (
        <RuleModal
          rule={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
        />
      )}
      {role === "admin" && <RetentionPolicies />}
    </div>
  );
}
