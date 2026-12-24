import { Selector } from "@astryxdesign/core/Selector";
import { RefreshCw } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";
import { api, type LogEntry } from "../api";
import { useLang, type MsgKey } from "../i18n";
import { navigate, useSearch } from "../route";
import {
  Button,
  DataTable,
  DateTimeField,
  ErrorLine,
  errorText,
  ICON,
  IdentInput,
  Loading,
  Muted,
  Page,
  PageHeader,
  Status,
  When,
} from "../ui";

const OUTCOMES: Array<{ value: string; label: MsgKey; tone: "neutral" | "error" | "warning" }> = [
  { value: "success", label: "outcomeSuccess", tone: "neutral" },
  { value: "failure", label: "outcomeFailure", tone: "error" },
  { value: "denied", label: "outcomeDenied", tone: "warning" },
];

/** Success is the normal case and stays quiet; only failures and denials get a dot. */
function Outcome({ value }: { value: string }) {
  const { t } = useLang();
  if (!value) return <Muted>—</Muted>;
  const outcome = OUTCOMES.find((o) => o.value === value);
  if (!outcome) return <Muted>{value}</Muted>;
  if (value === "success") return <Muted>{t(outcome.label)}</Muted>;
  return <Status tone={outcome.tone}>{t(outcome.label)}</Status>;
}

interface Filters {
  actor: string;
  action: string;
  repository: string;
  outcome: string;
  from: string;
  to: string;
}

const EMPTY: Filters = { actor: "", action: "", repository: "", outcome: "", from: "", to: "" };
const KEYS = Object.keys(EMPTY) as Array<keyof Filters>;

function fromSearch(search: string): Filters {
  const params = new URLSearchParams(search);
  const out = { ...EMPTY };
  for (const key of KEYS) out[key] = params.get(key) ?? "";
  return out;
}

function toPath(filters: Filters): string {
  const params = new URLSearchParams();
  for (const key of KEYS) if (filters[key]) params.set(key, filters[key]);
  const query = params.toString();
  return query ? `/logs?${query}` : "/logs";
}

export function Logs() {
  const { t } = useLang();
  const [logs, setLogs] = useState<LogEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  // applied filters live in the URL (shareable, survive reload and back);
  // draft is what the form shows until it is applied
  const search = useSearch();
  const applied = useMemo(() => fromSearch(search), [search]);
  const [draft, setDraft] = useState<Filters>(applied);
  useEffect(() => setDraft(applied), [applied]);
  const [cursor, setCursor] = useState("");
  const [loadingMore, setLoadingMore] = useState(false);

  const load = useCallback(
    (next = "", append = false) => {
      if (append) setLoadingMore(true);
      api
        .listLogs({
          actor: applied.actor,
          action: applied.action,
          targetRepository: applied.repository,
          outcome: applied.outcome,
          from: applied.from ? new Date(applied.from).toISOString() : undefined,
          to: applied.to ? new Date(applied.to).toISOString() : undefined,
          cursor: next,
        })
        .then((r) => {
          setLogs((old) => (append && old ? [...old, ...r.logs] : r.logs));
          setCursor(r.nextCursor);
          setError(null);
        })
        .catch((e) => setError(errorText(e)))
        .finally(() => setLoadingMore(false));
    },
    [applied],
  );
  useEffect(() => load(), [load]);

  const set = (key: keyof Filters) => (value: string) => setDraft((d) => ({ ...d, [key]: value }));
  const dirty = JSON.stringify(draft) !== JSON.stringify(applied);
  const filtered = JSON.stringify(applied) !== JSON.stringify(EMPTY);

  return (
    <Page>
      <PageHeader
        title={t("logsTitle")}
        desc={t("logsDesc")}
        actions={
          <Button label={t("refresh")} icon={<RefreshCw {...ICON} />} onClick={() => load()} />
        }
      />
      <ErrorLine error={error} />
      <form
        className="panel flex flex-col gap-4 p-5"
        aria-label={t("filter")}
        onSubmit={(event) => {
          event.preventDefault();
          navigate(toPath(draft));
        }}
      >
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <IdentInput label={t("colActor")} placeholder="github-action" value={draft.actor} onChange={set("actor")} />
          <IdentInput label={t("colAction")} placeholder="push" value={draft.action} onChange={set("action")} />
          <IdentInput label={t("repository")} placeholder="org/image" value={draft.repository} onChange={set("repository")} />
          <Selector
            label={t("colOutcome")}
            value={draft.outcome || "all"}
            onChange={(value) => set("outcome")(value === "all" ? "" : value)}
            options={[
              { value: "all", label: t("allOutcomes") },
              ...OUTCOMES.map((o) => ({ value: o.value, label: t(o.label) })),
            ]}
          />
        </div>
        <div className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
          <div className="grid gap-4 sm:grid-cols-2">
            <DateTimeField label={t("from")} value={draft.from} onChange={set("from")} />
            <DateTimeField label={t("to")} value={draft.to} onChange={set("to")} />
          </div>
          <div className="flex justify-end gap-2">
            {(filtered || dirty) && (
              <Button
                variant="ghost"
                label={t("resetFilters")}
                onClick={() => {
                  setDraft(EMPTY);
                  navigate("/logs");
                }}
              />
            )}
            <Button type="submit" variant="primary" label={t("applyFilters")} isDisabled={!dirty} />
          </div>
        </div>
      </form>
      {logs === null ? (
        !error && <Loading rows={6} />
      ) : (
        <DataTable
          label={t("logsTitle")}
          rows={logs}
          rowKey={(log) => log.id}
          empty={t("logsEmpty")}
          columns={[
            {
              key: "action",
              header: t("colAction"),
              cell: (log) => <span className="ident whitespace-nowrap">{log.action}</span>,
            },
            {
              key: "target",
              header: t("colImage"),
              cell: (log) => (
                <span className="ident text-secondary">
                  {[log.targetRepository, log.detail].filter(Boolean).join(":") || "—"}
                </span>
              ),
            },
            {
              key: "actor",
              header: t("colActor"),
              cell: (log) => <span className="ident">{log.actor || "—"}</span>,
            },
            { key: "outcome", header: t("colOutcome"), cell: (log) => <Outcome value={log.outcome} /> },
            {
              key: "ip",
              header: t("colIp"),
              cell: (log) => <span className="ident text-secondary">{log.ip || "—"}</span>,
            },
            { key: "time", header: t("colTime"), cell: (log) => <When at={log.createdAt} /> },
          ]}
        />
      )}
      {cursor && (
        <div className="flex justify-center">
          <Button label={t("loadMore")} isLoading={loadingMore} onClick={() => load(cursor, true)} />
        </div>
      )}
    </Page>
  );
}
