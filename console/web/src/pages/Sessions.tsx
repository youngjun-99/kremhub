import { useCallback, useEffect, useState } from "react";
import { api, type Session } from "../api";
import { useLang } from "../i18n";
import { Actions, Badge, DataTable, ErrorLine, errorText, Loading, When } from "../ui";

export function Sessions() {
  const { t } = useLang();
  const [sessions, setSessions] = useState<Session[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(() => {
    api
      .listSessions()
      .then((r) => setSessions(r.sessions))
      .catch((e) => setError(errorText(e)));
  }, []);
  useEffect(load, [load]);

  return (
    <>
      <ErrorLine error={error} />
      {sessions === null ? (
        !error && <Loading />
      ) : (
        <DataTable
          label={t("sessionsTitle")}
          rows={sessions}
          rowKey={(session) => session.id}
          empty={t("sessionsEmpty")}
          columns={[
            {
              key: "session",
              header: t("session"),
              cell: (session) => (
                <span className="inline-flex items-center gap-2 whitespace-nowrap">
                  <span className="ident">{session.id.slice(0, 8)}</span>
                  {session.current && <Badge label={t("thisOne")} />}
                </span>
              ),
            },
            {
              key: "ip",
              header: t("colIp"),
              cell: (session) => <span className="ident text-secondary">{session.ip || "—"}</span>,
            },
            {
              key: "agent",
              header: t("agent"),
              cell: (session) => (
                <span className="block max-w-64 truncate text-secondary" title={session.userAgent}>
                  {session.userAgent || "—"}
                </span>
              ),
            },
            { key: "opened", header: t("opened"), cell: (session) => <When at={session.createdAt} /> },
            { key: "seen", header: t("lastSeen"), cell: (session) => <When at={session.lastSeenAt} /> },
            { key: "expires", header: t("expires"), cell: (session) => <When at={session.expiresAt} /> },
          ]}
          actions={(session) =>
            !session.current && (
              <Actions
                target={session.id.slice(0, 8)}
                primary={[
                  {
                    label: t("revoke"),
                    confirm: t("revokeSessionWarn"),
                    danger: true,
                    run: async () => {
                      try {
                        await api.revokeSession(session.id);
                        load();
                      } catch (e) {
                        setError(errorText(e));
                      }
                    },
                  },
                ]}
              />
            )
          }
        />
      )}
    </>
  );
}
