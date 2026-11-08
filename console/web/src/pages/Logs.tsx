import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type LogEntry } from "../api";
import { useLang, type MsgKey } from "../i18n";
import { Icon } from "../icons";
import { navigate, useSearch } from "../route";
import { EmptyState, ErrorLine, Loading, PageHeader } from "../ui";

const OUTCOMES: Array<{ value: string; label: MsgKey; badge: string }> = [
  { value: "success", label: "outcomeSuccess", badge: "badge-ok" },
  { value: "failure", label: "outcomeFailure", badge: "badge-danger" },
  { value: "denied", label: "outcomeDenied", badge: "badge-warn" },
];

function actionBadge(action: string): string {
  if (action === "push") return "badge-accent";
  if (action.includes("delete") || action.endsWith("_revoke")) return "badge-danger";
  return "";
}

/** Success is the normal case and stays quiet; only failures and denials get a badge. */
function Outcome({ value }: { value: string }) {
  const { t } = useLang();
  if (!value) return <>{"—"}</>;
  const outcome = OUTCOMES.find((o) => o.value === value);
  const label = outcome ? t(outcome.label) : value;
  if (value === "success") return <span className="text-muted">{label}</span>;
  return <span className={`badge ${outcome?.badge ?? ""}`}>{label}</span>;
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
        .catch((e) => setError(e instanceof ApiError ? e.message : String(e)))
        .finally(() => setLoadingMore(false));
    },
    [applied],
  );
  useEffect(load, [load]);

  const set = (key: keyof Filters) => (e: { target: { value: string } }) =>
    setDraft((d) => ({ ...d, [key]: e.target.value }));
  const dirty = JSON.stringify(draft) !== JSON.stringify(applied);
  const filtered = JSON.stringify(applied) !== JSON.stringify(EMPTY);

  return (
    <div>
      <PageHeader
        title={t("logsTitle")}
        desc={t("logsDesc")}
        actions={
          <button type="button" className="btn" onClick={() => load()}>
            <Icon name="refresh" />
            {t("refresh")}
          </button>
        }
      />

      <ErrorLine error={error} />

      <form
        className="panel mb-4 p-4"
        aria-label={t("filter")}
        onSubmit={(e) => {
          e.preventDefault();
          navigate(toPath(draft));
        }}
      >
        <div className="grid gap-x-3 gap-y-3 sm:grid-cols-2 lg:grid-cols-3">
          <label className="block">
            <span className="microlabel mb-1 block">{t("colActor")}</span>
            <input className="field" value={draft.actor} onChange={set("actor")} autoComplete="off" spellCheck={false} placeholder="github-action" />
          </label>
          <label className="block">
            <span className="microlabel mb-1 block">{t("colAction")}</span>
            <input className="field" value={draft.action} onChange={set("action")} autoComplete="off" spellCheck={false} placeholder="push" />
          </label>
          <label className="block">
            <span className="microlabel mb-1 block">{t("repository")}</span>
            <input className="field" value={draft.repository} onChange={set("repository")} autoComplete="off" spellCheck={false} placeholder="org/image" />
          </label>
          <label className="block">
            <span className="microlabel mb-1 block">{t("colOutcome")}</span>
            <select className="field" value={draft.outcome} onChange={set("outcome")}>
              <option value="">{t("allOutcomes")}</option>
              {OUTCOMES.map((o) => (
                <option key={o.value} value={o.value}>
                  {t(o.label)}
                </option>
              ))}
            </select>
          </label>
          <label className="block">
            <span className="microlabel mb-1 block">{t("from")}</span>
            <input className="field" type="datetime-local" value={draft.from} onChange={set("from")} />
          </label>
          <label className="block">
            <span className="microlabel mb-1 block">{t("to")}</span>
            <input className="field" type="datetime-local" value={draft.to} onChange={set("to")} />
          </label>
        </div>
        <div className="mt-4 flex justify-end gap-2">
          {(filtered || dirty) && (
            <button
              type="button"
              className="btn btn-ghost"
              onClick={() => {
                setDraft(EMPTY);
                navigate("/logs");
              }}
            >
              {t("resetFilters")}
            </button>
          )}
          <button className="btn btn-primary" disabled={!dirty}>
            {t("applyFilters")}
          </button>
        </div>
      </form>

      {logs === null ? (
        <Loading rows={6} />
      ) : logs.length === 0 ? (
        <EmptyState>{t("logsEmpty")}</EmptyState>
      ) : (
        <>
        <ul className="panel divide-y divide-line-soft md:hidden">
          {logs.map((l) => {
            const target = [l.targetRepository, l.detail].filter(Boolean).join(":");
            return (
              <li key={l.id} className="px-4 py-3">
                <div className="flex items-center justify-between gap-3">
                  <span className="flex min-w-0 items-center gap-2">
                    <span className={`badge font-mono font-medium ${actionBadge(l.action)}`}>
                      {l.action}
                    </span>
                    {l.actor && <span className="ident truncate text-[13px]">{l.actor}</span>}
                  </span>
                  <time
                    className="shrink-0 text-xs text-muted"
                    dateTime={l.createdAt}
                    title={formatDate(l.createdAt)}
                  >
                    {formatWhen(l.createdAt)}
                  </time>
                </div>
                {target && (
                  <p className="mt-1.5 truncate font-mono text-[12.5px] text-muted" title={target}>
                    {target}
                  </p>
                )}
                <p className="mt-1 flex items-center gap-2 text-xs">
                  <Outcome value={l.outcome} />
                  {l.ip && <span className="font-mono text-muted">{l.ip}</span>}
                </p>
              </li>
            );
          })}
        </ul>
        <div className="panel hidden overflow-x-auto md:block">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("colTime")}</th>
                <th>{t("colActor")}</th>
                <th>{t("colAction")}</th>
                <th>{t("colImage")}</th>
                <th>{t("colOutcome")}</th>
                <th>{t("colIp")}</th>
              </tr>
            </thead>
            <tbody>
              {logs.map((l) => {
                const target = [l.targetRepository, l.detail].filter(Boolean).join(":");
                return (
                  <tr key={l.id}>
                    <td className="cell-nowrap text-muted">
                      <time dateTime={l.createdAt} title={formatDate(l.createdAt)}>
                        {formatWhen(l.createdAt)}
                      </time>
                    </td>
                    <td className="cell-nowrap">
                      {l.actor ? <span className="ident">{l.actor}</span> : "—"}
                    </td>
                    <td className="cell-nowrap">
                      <span className={`badge font-mono font-medium ${actionBadge(l.action)}`}>
                        {l.action}
                      </span>
                    </td>
                    <td
                      className="max-w-[26rem] truncate font-mono text-[12.5px] text-muted"
                      title={target || undefined}
                    >
                      {target || "—"}
                    </td>
                    <td className="cell-nowrap">
                      <Outcome value={l.outcome} />
                    </td>
                    <td className="cell-nowrap font-mono text-[12.5px] text-muted">{l.ip || "—"}</td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
        </>
      )}
      {cursor && (
        <div className="mt-4 flex justify-center">
          <button
            type="button"
            className="btn"
            disabled={loadingMore}
            onClick={() => load(cursor, true)}
          >
            {loadingMore ? t("loading") : t("loadMore")}
          </button>
        </div>
      )}
    </div>
  );
}
