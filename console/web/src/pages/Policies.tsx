import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatWhen, type TagImmutabilityRule } from "../api";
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

export function Policies() {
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
    </div>
  );
}
