import { useCallback, useEffect, useState } from "react";
import { api, ApiError, formatDate, formatWhen, type Session } from "../api";
import { useLang } from "../i18n";
import { Confirm, EmptyState, ErrorLine, Loading } from "../ui";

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
      <div className="mb-5">
        <h2 className="font-mono text-lg text-ink">{t("sessionsTitle")}</h2>
        <p className="mt-0.5 font-sans text-xs text-muted">{t("sessionsDesc")}</p>
      </div>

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
                <th>ip</th>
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
                  <td>
                    <span className="text-muted">{s.id.slice(0, 8)}</span>
                    {s.current && <span className="badge badge-ok ml-2">{t("thisOne")}</span>}
                  </td>
                  <td className="text-muted">{s.ip || "—"}</td>
                  <td className="max-w-64 truncate font-sans text-xs text-muted" title={s.userAgent}>
                    {s.userAgent || "—"}
                  </td>
                  <td className="text-muted" title={formatDate(s.createdAt)}>
                    {formatWhen(s.createdAt)}
                  </td>
                  <td className="text-muted" title={formatDate(s.lastSeenAt)}>
                    {formatWhen(s.lastSeenAt)}
                  </td>
                  <td className="text-muted" title={formatDate(s.expiresAt)}>
                    {formatWhen(s.expiresAt)}
                  </td>
                  <td className="text-right">
                    {!s.current && (
                      <Confirm
                        message={t("sure")}
                        action={t("revoke")}
                        danger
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
