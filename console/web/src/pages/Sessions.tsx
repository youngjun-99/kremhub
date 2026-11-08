import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type Session } from "../api";
import { useLang } from "../i18n";
import { Confirm, EmptyState, ErrorLine, Loading, PageHeader } from "../ui";

export function Sessions() {
  const { t } = useLang();
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .listSessions()
      .then((r) => setSessions(r.sessions))
      .catch((e) => setError(e instanceof ApiError ? e.message : String(e)));
  }, []);
  useEffect(load, [load]);

  return (
    <div>
      <PageHeader level={2} title={t("sessionsTitle")} desc={t("sessionsDesc")} />

      <ErrorLine error={error} />

      {sessions === null ? (
        <Loading />
      ) : sessions.length === 0 ? (
        <EmptyState>{t("sessionsEmpty")}</EmptyState>
      ) : (
        <div className="panel overflow-x-auto">
          <table className="data-table">
            <thead>
              <tr>
                <th>{t("session")}</th>
                <th>{t("colIp")}</th>
                <th>{t("agent")}</th>
                <th>{t("opened")}</th>
                <th>{t("lastSeen")}</th>
                <th>{t("expires")}</th>
                <th className="text-right">{t("ops")}</th>
              </tr>
            </thead>
            <tbody>
              {sessions.map((s) => (
                <tr key={s.id}>
                  <td className="cell-nowrap">
                    <span className="font-mono text-[12.5px] text-muted">{s.id.slice(0, 8)}</span>
                    {s.current && <span className="badge badge-accent ml-2">{t("thisOne")}</span>}
                  </td>
                  <td className="cell-nowrap font-mono text-[12.5px] text-muted">{s.ip || "—"}</td>
                  <td className="max-w-64 truncate text-[13px] text-muted" title={s.userAgent}>
                    {s.userAgent || "—"}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(s.createdAt)}>
                    {formatWhen(s.createdAt)}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(s.lastSeenAt)}>
                    {formatWhen(s.lastSeenAt)}
                  </td>
                  <td className="cell-nowrap text-muted" title={formatDate(s.expiresAt)}>
                    {formatWhen(s.expiresAt)}
                  </td>
                  <td className="cell-actions">
                    {!s.current && (
                      <Confirm
                        message={t("revokeSessionWarn")}
                        action={t("revoke")}
                        target={s.id.slice(0, 8)}
                        danger
                        small
                        onConfirm={async () => {
                          try {
                            await api.revokeSession(s.id);
                            load();
                          } catch (e) {
                            setError(e instanceof ApiError ? e.message : String(e));
                          }
                        }}
                      />
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
