import { useCallback, useEffect, useState } from "react";
import { api, ApiError, setRegistryHost, type User } from "./api";
import { LangToggle, useLang, type MsgKey } from "./i18n";
import { Login } from "./pages/Login";
import { Repositories } from "./pages/Repositories";
import { Secrets } from "./pages/Secrets";
import { Sessions } from "./pages/Sessions";
import { Users } from "./pages/Users";

const TABS: { id: string; labelKey: MsgKey }[] = [
  { id: "repositories", labelKey: "tabRepositories" },
  { id: "secrets", labelKey: "tabSecrets" },
  { id: "users", labelKey: "tabOperators" },
  { id: "sessions", labelKey: "tabSessions" },
];

function tabFromPath(): string {
  const seg = window.location.pathname.replace(/^\//, "").split("/")[0];
  return TABS.find((t) => t.id === seg)?.id ?? "repositories";
}

export default function App() {
  const { t } = useLang();
  const [user, setUser] = useState<User | null | "loading">("loading");
  const [tab, setTab] = useState<string>(tabFromPath);
  const [healthy, setHealthy] = useState(true);

  const refreshMe = useCallback(() => {
    api
      .me()
      .then((r) => setUser(r.user))
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) setUser(null);
      });
  }, []);

  useEffect(refreshMe, [refreshMe]);

  // externally reachable registry address for snippets/badges
  useEffect(() => {
    if (user === null || user === "loading") return;
    api
      .config()
      .then((c) => setRegistryHost(c.registryHost, c.registryPort))
      .catch(() => {});
  }, [user]);

  // registry health LED in the header
  useEffect(() => {
    const check = () =>
      fetch("/healthz")
        .then((r) => setHealthy(r.ok))
        .catch(() => setHealthy(false));
    check();
    const timer = setInterval(check, 30_000);
    return () => clearInterval(timer);
  }, []);

  useEffect(() => {
    const onPop = () => setTab(tabFromPath());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);

  const navigate = (id: string) => {
    window.history.pushState(null, "", `/${id}`);
    setTab(id);
  };

  if (user === "loading") {
    return (
      <div className="flex min-h-screen items-center justify-center font-mono text-sm text-faint">
        <span className="cursor-block">dotgan://registry </span>
      </div>
    );
  }

  if (user === null) {
    return <Login onLogin={(u) => setUser(u)} />;
  }

  return (
    <div className="mx-auto min-h-screen max-w-6xl px-6">
      <header className="reveal flex items-center justify-between border-b border-line py-4">
        <div className="flex items-center gap-3">
          <span className="led" aria-hidden />
          <span className="font-mono text-sm font-semibold tracking-wide text-ink">
            dotgan<span className="text-amber">://</span>registry
          </span>
          {!healthy && <span className="badge badge-danger">{t("registryUnreachable")}</span>}
        </div>
        <div className="flex items-center gap-3">
          <LangToggle />
          <span className="font-mono text-xs text-muted">
            {user.displayName || user.username}
          </span>
          <button
            className="btn btn-ghost"
            onClick={() => {
              void api.logout().finally(() => setUser(null));
            }}
          >
            {t("signOut")}
          </button>
        </div>
      </header>

      {user.mustChangePassword && (
        <div className="reveal mt-4 border border-amber/50 bg-amber/5 px-4 py-3 font-mono text-xs text-amber">
          ▲ {t("tempPasswordBanner")}{" "}
          <button className="cursor-pointer underline" onClick={() => navigate("users")}>
            {t("changeItNow")}
          </button>
        </div>
      )}

      <nav className="reveal mt-6 flex gap-1" style={{ animationDelay: "60ms" }}>
        {TABS.map(({ id, labelKey }) => (
          <button
            key={id}
            onClick={() => navigate(id)}
            className={`microlabel border px-4 py-2 transition-colors ${
              tab === id
                ? "border-amber bg-amber/10 text-amber!"
                : "border-transparent hover:border-line-hi hover:text-ink"
            }`}
          >
            {t(labelKey)}
          </button>
        ))}
      </nav>

      <main className="reveal py-6" style={{ animationDelay: "120ms" }}>
        {tab === "repositories" && <Repositories />}
        {tab === "secrets" && <Secrets />}
        {tab === "users" && <Users me={user} onMeChanged={refreshMe} />}
        {tab === "sessions" && <Sessions />}
      </main>

      <footer className="border-t border-line py-4 text-center">
        <span className="font-mono text-[11px] text-faint">{t("footer")}</span>
      </footer>
    </div>
  );
}
