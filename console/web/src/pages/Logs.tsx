import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type LogEntry } from "../api";
import { useLang } from "../i18n";
import { EmptyState, ErrorLine, Loading } from "../ui";

export function Logs() {
  const { t } = useLang();
  const [logs, setLogs] = useState<LogEntry[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [filter, setFilter] = useState("");

  const load = useCallback(() => {
    api
      .listLogs(300)
      .then((r) => setLogs(r.logs))
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);
  useEffect(load, [load]);

  const q = filter.trim().toLowerCase();
  const visible =
    logs === null
      ? null
      : q === ""
        ? logs
        : logs.filter((l) =>
            [l.actor, l.action, l.detail, l.ip].some((v) =>
              v.toLowerCase().includes(q),
            ),
          );

  return (
    <div>
      <div className="mb-5 flex items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-ink">{t("logsTitle")}</h2>
          <p className="mt-0.5 text-[13px] text-muted">{t("logsDesc")}</p>
        </div>
        <div className="flex items-center gap-2">
          <input
            className="field w-52"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder={t("filterLogs")}
            spellCheck={false}
          />
          <button className="btn" onClick={load}>
            {t("refresh")}
          </button>
        </div>
      </div>

      <ErrorLine error={error} />

      {visible === null ? (
        <Loading />
      ) : visible.length === 0 ? (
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
              {visible.map((l) => (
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
                  <td className="max-w-72 truncate font-mono text-[12.5px] text-muted" title={l.detail}>
                    {l.detail || "—"}
                  </td>
                  <td className="whitespace-nowrap text-muted">{l.ip || "—"}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
