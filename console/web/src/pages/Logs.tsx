import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type LogEntry } from "../api";
import { useLang } from "../i18n";
import { EmptyState, ErrorLine, Loading } from "../ui";

export function Logs() {
  const { t } = useLang();
  const [logs, setLogs] = useState<LogEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [actor, setActor] = useState("");
  const [action, setAction] = useState("");
  const [repository, setRepository] = useState("");
  const [outcome, setOutcome] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [cursor, setCursor] = useState("");

  const load = useCallback((next = "", append = false) => {
    api
      .listLogs({ actor, action, targetRepository: repository, outcome, from: from ? new Date(from).toISOString() : undefined, to: to ? new Date(to).toISOString() : undefined, cursor: next })
      .then((r) => { setLogs((old) => append && old ? [...old, ...r.logs] : r.logs); setCursor(r.nextCursor); })
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, [actor, action, repository, outcome, from, to]);
  useEffect(load, [load]);

  return (
    <div>
      <div className="mb-5 flex items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-ink">{t("logsTitle")}</h2>
          <p className="mt-0.5 text-[13px] text-muted">{t("logsDesc")}</p>
        </div>
        <div className="flex items-center gap-2">
          <button className="btn" onClick={() => load()}>
            {t("refresh")}
          </button>
        </div>
      </div>

      <ErrorLine error={error} />

      <form className="panel mb-4 grid gap-3 p-4 sm:grid-cols-3" onSubmit={(e) => { e.preventDefault(); void load(); }}>
        <input className="field" value={actor} onChange={(e) => setActor(e.target.value)} placeholder={t("colActor")} />
        <input className="field" value={action} onChange={(e) => setAction(e.target.value)} placeholder={t("colAction")} />
        <input className="field" value={repository} onChange={(e) => setRepository(e.target.value)} placeholder={t("repository")} />
        <select className="field" value={outcome} onChange={(e) => setOutcome(e.target.value)}><option value="">{t("allOutcomes")}</option><option value="success">success</option><option value="failure">failure</option><option value="denied">denied</option></select>
        <input className="field" type="datetime-local" value={from} onChange={(e) => setFrom(e.target.value)} />
        <input className="field" type="datetime-local" value={to} onChange={(e) => setTo(e.target.value)} />
        <button className="btn btn-primary sm:col-span-3">{t("filter")}</button>
      </form>

      {logs === null ? (
        <Loading />
      ) : logs.length === 0 ? (
        <EmptyState>{t("logsEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("colTime")}</th>
                <th>{t("colActor")}</th>
                <th>{t("colAction")}</th>
                <th>{t("colImage")}</th>
                <th>ip</th>
              </tr>
            </thead>
            <tbody>
              {logs.map((l) => (
                <tr key={l.id}>
                  <td className="whitespace-nowrap text-muted" title={formatDate(l.createdAt)}>
                    {formatWhen(l.createdAt)}
                  </td>
                  <td className="font-medium">{l.actor || "—"}</td>
                  <td>
                    <span className={`badge ${l.action === "push" ? "badge-amber" : ""}`}>
                      {l.action}
                    </span>
                  </td>
                  <td className="max-w-72 truncate font-mono text-[12.5px] text-muted" title={`${l.targetRepository} ${l.detail}`}>
                    {[l.targetRepository, l.detail].filter(Boolean).join(":") || "—"} <span className="badge ml-1">{l.outcome}</span>
                  </td>
                  <td className="whitespace-nowrap text-muted">{l.ip || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {cursor && <button className="btn mt-4" onClick={() => load(cursor, true)}>{t("loadMore")}</button>}
    </div>
  );
}
