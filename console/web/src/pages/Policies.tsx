import { Banner } from "@astryxdesign/core/Banner";
import { Text } from "@astryxdesign/core/Text";
import { Plus } from "lucide-react";
import { useCallback, useEffect, useState } from "react";
import {
  api,
  type RetentionResult,
  type TagImmutabilityRule,
  type TagRetentionRule,
} from "../api";
import { useLang } from "../i18n";
import {
  Actions,
  Block,
  Button,
  DataTable,
  ErrorLine,
  errorText,
  FormDialog,
  ICON,
  IdentInput,
  inRange,
  Loading,
  NumberField,
  Page,
  PageHeader,
  Status,
  When,
} from "../ui";

function RuleDialog({
  rule,
  onClose,
  onSaved,
}: {
  rule?: TagImmutabilityRule;
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useLang();
  const [repositoryGlob, setRepositoryGlob] = useState(rule?.repositoryGlob ?? "");
  const [tagGlob, setTagGlob] = useState(rule?.tagGlob ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    setBusy(true);
    setError(null);
    try {
      const input = { repositoryGlob, tagGlob };
      if (rule) await api.updateTagRule(rule.id, input);
      else await api.createTagRule(input);
      onSaved();
      onClose();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={rule ? t("editRule") : t("createRule")}
      submitLabel={busy ? t("saving") : t("save")}
      isBusy={busy}
      isDisabled={!repositoryGlob || !tagGlob}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      <IdentInput
        label={t("repositoryGlob")}
        description={t("repositoryGlobHint")}
        placeholder="production/**"
        value={repositoryGlob}
        onChange={setRepositoryGlob}
        hasAutoFocus
      />
      <IdentInput
        label={t("tagGlob")}
        description={t("tagGlobHint")}
        placeholder="v[0-9]*"
        value={tagGlob}
        onChange={setTagGlob}
      />
    </FormDialog>
  );
}

/** Tags that may not be overwritten or deleted. */
export function Immutability() {
  const { t } = useLang();
  const [rules, setRules] = useState<TagImmutabilityRule[] | null>(null);
  const [editing, setEditing] = useState<TagImmutabilityRule | null | "new">(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listTagRules()
      .then((r) => {
        setRules(r.rules);
        setError(null);
      })
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);

  const remove = async (rule: TagImmutabilityRule) => {
    try {
      await api.deleteTagRule(rule.id);
      load();
    } catch (e) {
      setError(errorText(e));
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("policiesTitle")}
        desc={t("policiesDesc")}
        actions={
          <Button
            variant="primary"
            label={t("addRule")}
            icon={<Plus {...ICON} />}
            onClick={() => setEditing("new")}
          />
        }
      />
      <ErrorLine error={error} />
      {rules === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("policiesTitle")}
          rows={rules}
          rowKey={(rule) => rule.id}
          empty={t("rulesEmpty")}
          columns={[
            {
              key: "repo",
              header: t("repositoryGlob"),
              cell: (rule) => <span className="ident">{rule.repositoryGlob}</span>,
            },
            {
              key: "tag",
              header: t("tagGlob"),
              cell: (rule) => <span className="ident">{rule.tagGlob}</span>,
            },
            { key: "updated", header: t("updated"), cell: (rule) => <When at={rule.updatedAt} /> },
          ]}
          actions={(rule) => (
            <Actions
              target={`${rule.repositoryGlob}:${rule.tagGlob}`}
              primary={[{ label: t("edit"), run: () => setEditing(rule) }]}
              more={[
                {
                  label: t("delete"),
                  confirm: t("deleteRuleWarn"),
                  danger: true,
                  run: () => remove(rule),
                },
              ]}
            />
          )}
        />
      )}
      <Block title={t("globSemanticsTitle")}>
        <div className="flex max-w-[72ch] flex-col gap-2">
          <Text type="body" color="secondary" as="p">
            {t("globSemantics")}
          </Text>
          <Text type="body" color="secondary" as="p">
            {t("immutabilityProtection")}
          </Text>
        </div>
      </Block>
      {editing && (
        <RuleDialog
          rule={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
        />
      )}
    </Page>
  );
}

function RetentionDialog({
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
  const [preserveRegex, setPreserveRegex] = useState(rule?.preserveRegex ?? "^v\\d");
  const [untaggedDays, setUntaggedDays] = useState(String(rule?.untaggedDays ?? 30));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const valid =
    inRange(keepCount, 0, 10000) &&
    inRange(untaggedDays, 0, 36500) &&
    (Number(keepCount) > 0 || Number(untaggedDays) > 0);

  const submit = async () => {
    setBusy(true);
    setError(null);
    const input = {
      repository,
      keepCount: Number(keepCount),
      preserveRegex,
      untaggedDays: Number(untaggedDays),
      enabled: false,
    };
    try {
      if (rule) await api.updateTagRetentionRule(rule.id, input);
      else await api.createTagRetentionRule(input);
      onSaved();
      onClose();
    } catch (err) {
      setError(errorText(err));
      setBusy(false);
    }
  };

  return (
    <FormDialog
      title={rule ? t("editRetentionRule") : t("createRetentionRule")}
      submitLabel={busy ? t("saving") : t("save")}
      isBusy={busy}
      isDisabled={!repository || !valid}
      error={error}
      onClose={onClose}
      onSubmit={submit}
    >
      {rule && <Banner status="warning" title={t("retentionEditDisables")} />}
      <IdentInput
        label={t("repository")}
        description={t("retentionRepositoryHint")}
        placeholder="production/service"
        value={repository}
        onChange={setRepository}
        hasAutoFocus
      />
      <NumberField
        label={t("retentionKeepCount")}
        description={t("retentionKeepCountHint")}
        min={0}
        max={10000}
        value={keepCount}
        onChange={setKeepCount}
      />
      <IdentInput
        label={t("retentionPreserveRegex")}
        description={t("retentionPreserveRegexHint")}
        placeholder="^v\d"
        value={preserveRegex}
        onChange={setPreserveRegex}
      />
      <NumberField
        label={t("retentionUntaggedDays")}
        description={t("retentionUntaggedDaysHint")}
        min={0}
        max={36500}
        value={untaggedDays}
        onChange={setUntaggedDays}
      />
    </FormDialog>
  );
}

/** What the last dry run or run decided, tag by tag. */
function RetentionDecisions({ result }: { result: RetentionResult }) {
  const { t } = useLang();
  const candidates = result.decisions.filter((decision) => !decision.protected).length;
  return (
    <div role="status">
      <Block
        title={result.dryRun ? t("retentionPreviewResult") : t("retentionRunResult")}
        desc={`${t("retentionCandidates")}: ${candidates}`}
      >
        <DataTable
          label={t("retentionPreviewResult")}
          rows={result.decisions.map((decision, index) => ({ decision, index }))}
          rowKey={({ index }) => String(index)}
          empty={t("retentionNoDecisions")}
          columns={[
            {
              key: "tag",
              header: t("tag"),
              cell: ({ decision }) => (
                <span className="ident break-all">{decision.tag ?? decision.digest}</span>
              ),
            },
            {
              key: "reason",
              header: t("details"),
              cell: ({ decision }) => (
                <Status tone={decision.protected ? "success" : "error"}>
                  {(decision.protected ? decision.protectionReason : decision.reason) ?? "—"}
                </Status>
              ),
            },
          ]}
        />
      </Block>
    </div>
  );
}

/** Rules that untag old pushes and remove untagged manifests. */
export function Retention() {
  const { t } = useLang();
  const [rules, setRules] = useState<TagRetentionRule[] | null>(null);
  const [editing, setEditing] = useState<TagRetentionRule | null | "new">(null);
  const [result, setResult] = useState<RetentionResult | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const load = useCallback(() => {
    api
      .listTagRetentionRules()
      .then((r) => {
        setRules(r.rules);
        setError(null);
      })
      .catch((err) => setError(errorText(err)));
  }, []);
  useEffect(load, [load]);

  const attempt = async (rule: TagRetentionRule, work: () => Promise<unknown>) => {
    setBusy(rule.id);
    setError(null);
    try {
      await work();
      load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(null);
    }
  };

  return (
    <Page>
      <PageHeader
        title={t("retentionTitle")}
        desc={t("retentionDesc")}
        actions={
          <Button
            variant="primary"
            label={t("addRetentionRule")}
            icon={<Plus {...ICON} />}
            onClick={() => setEditing("new")}
          />
        }
      />
      <Banner status="info" title={t("retentionSafety")} />
      <ErrorLine error={error} />
      {rules === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("retentionTitle")}
          rows={rules}
          rowKey={(rule) => rule.id}
          empty={t("retentionEmpty")}
          columns={[
            {
              key: "repo",
              header: t("repository"),
              cell: (rule) => <span className="ident">{rule.repository}</span>,
            },
            {
              key: "keep",
              header: t("retentionKeepCount"),
              cell: (rule) => rule.keepCount || "—",
            },
            {
              key: "regex",
              header: t("retentionPreserveRegex"),
              cell: (rule) => <span className="ident">{rule.preserveRegex || "—"}</span>,
            },
            {
              key: "days",
              header: t("retentionUntaggedDays"),
              cell: (rule) => rule.untaggedDays || "—",
            },
            {
              key: "status",
              header: t("status"),
              cell: (rule) => (
                <Status tone={rule.enabled ? "success" : "neutral"}>
                  {rule.enabled ? t("active") : t("disabled")}
                </Status>
              ),
            },
          ]}
          actions={(rule) => (
            <Actions
              target={rule.repository}
              primary={[
                {
                  label: t("retentionPreview"),
                  isDisabled: busy === rule.id,
                  run: () =>
                    attempt(rule, async () =>
                      setResult(await api.previewTagRetentionRule(rule.id)),
                    ),
                },
                {
                  label: rule.enabled ? t("retentionDisable") : t("retentionEnable"),
                  // a rule can be enabled only after its dry run
                  isDisabled: busy === rule.id || (!rule.previewedAt && !rule.enabled),
                  run: () =>
                    attempt(rule, () =>
                      api.updateTagRetentionRule(rule.id, {
                        repository: rule.repository,
                        keepCount: rule.keepCount,
                        preserveRegex: rule.preserveRegex,
                        untaggedDays: rule.untaggedDays,
                        enabled: !rule.enabled,
                      }),
                    ),
                },
              ]}
              more={[
                { label: t("edit"), run: () => setEditing(rule) },
                ...(rule.previewedAt
                  ? [
                      {
                        label: t("retentionRun"),
                        confirm: t("retentionRunWarn"),
                        danger: true,
                        isDisabled: busy === rule.id,
                        run: () =>
                          attempt(rule, async () =>
                            setResult(await api.runTagRetentionRule(rule.id)),
                          ),
                      },
                    ]
                  : []),
                {
                  label: t("delete"),
                  confirm: t("deleteRetentionWarn"),
                  danger: true,
                  run: () =>
                    attempt(rule, async () => {
                      await api.deleteTagRetentionRule(rule.id);
                      setResult((old) => (old?.ruleId === rule.id ? null : old));
                    }),
                },
              ]}
            />
          )}
        />
      )}
      {result && <RetentionDecisions result={result} />}
      {editing && (
        <RetentionDialog
          rule={editing === "new" ? undefined : editing}
          onClose={() => setEditing(null)}
          onSaved={load}
        />
      )}
    </Page>
  );
}
