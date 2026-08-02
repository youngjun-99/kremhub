import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type User } from "./api";
import { LangToggle, useLang, type MsgKey } from "./i18n";
import { AccountModal } from "./pages/AccountModal";
import { ForcePasswordChange } from "./pages/ForcePasswordChange";
import { Login } from "./pages/Login";
import { Logs } from "./pages/Logs";
import { Repositories } from "./pages/Repositories";
import { Secrets } from "./pages/Secrets";
import { Settings } from "./pages/Settings";
import { ThemeToggle } from "./theme";

// heroicons (MIT) outline paths
const ICONS: Record<string, string> = {
  repositories:
    "M21 7.5l-9-5.25L3 7.5m18 0l-9 5.25m9-5.25v9l-9 5.25M3 7.5l9 5.25M3 7.5v9l9 5.25m0-9v9",
  secrets:
    "M15.75 5.25a3 3 0 013 3m3 0a6 6 0 01-7.029 5.912c-.563-.097-1.159.026-1.563.43L10.5 17.25H8.25v2.25H6v2.25H2.25v-2.818c0-.597.237-1.17.659-1.591l6.499-6.499c.404-.404.527-1 .43-1.563A6 6 0 1121.75 8.25z",
  logs: "M12 6v6h4.5m4.5 0a9 9 0 11-18 0 9 9 0 0118 0z",
  settings:
    "M9.594 3.94c.09-.542.56-.94 1.11-.94h2.593c.55 0 1.02.398 1.11.94l.213 1.281c.063.374.313.686.645.87.074.04.147.083.22.127.324.196.72.257 1.075.124l1.217-.456a1.125 1.125 0 011.37.49l1.296 2.247a1.125 1.125 0 01-.26 1.431l-1.003.827c-.293.24-.438.613-.431.992a6.759 6.759 0 010 .255c-.007.378.138.75.43.99l1.005.828c.424.35.534.954.26 1.43l-1.298 2.247a1.125 1.125 0 01-1.369.491l-1.217-.456c-.355-.133-.75-.072-1.076.124a6.57 6.57 0 01-.22.128c-.331.183-.581.495-.644.869l-.213 1.28c-.09.543-.56.941-1.11.941h-2.594c-.55 0-1.02-.398-1.11-.94l-.213-1.281c-.062-.374-.312-.686-.644-.87a6.52 6.52 0 01-.22-.127c-.325-.196-.72-.257-1.076-.124l-1.217.456a1.125 1.125 0 01-1.369-.49l-1.297-2.247a1.125 1.125 0 01.26-1.431l1.004-.827c.292-.24.437-.613.43-.992a6.932 6.932 0 010-.255c.007-.378-.138-.75-.43-.99l-1.004-.828a1.125 1.125 0 01-.26-1.43l1.297-2.247a1.125 1.125 0 011.37-.491l1.216.456c.356.133.751.072 1.076-.124.072-.044.146-.087.22-.128.332-.183.582-.495.644-.869l.214-1.281zM15 12a3 3 0 11-6 0 3 3 0 016 0z",
  logout:
    "M15.75 9V5.25A2.25 2.25 0 0013.5 3h-6a2.25 2.25 0 00-2.25 2.25v13.5A2.25 2.25 0 007.5 21h6a2.25 2.25 0 002.25-2.25V15m3 0l3-3m0 0l-3-3m3 3H9",
};

function Icon({ name }: { name: string }) {
  return (
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth={1.6} aria-hidden>
      <path strokeLinecap="round" strokeLinejoin="round" d={ICONS[name]} />
    </svg>
  );
}

const TABS: { id: string; labelKey: MsgKey }[] = [
  { id: "repositories", labelKey: "tabRepositories" },
  { id: "secrets", labelKey: "tabSecrets" },
  { id: "logs", labelKey: "tabLogs" },
  { id: "settings", labelKey: "tabSettings" },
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
  const [version, setVersion] = useState("");
  const [accountOpen, setAccountOpen] = useState(false);

  const refreshMe = useCallback(() => {
    api
      .me()
      .then((r) => setUser(r.user))
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) setUser(null);
      });
  }, []);

  useEffect(refreshMe, [refreshMe]);

  // registry health dot in the header
  useEffect(() => {
    const check = () =>
      fetch("/healthz")
        .then((r) => setHealthy(r.ok))
        .catch(() => setHealthy(false));
    check();
    const timer = setInterval(check, 30_000);
    return () => clearInterval(timer);
  }, []);

  // version for the footer
  useEffect(() => {
    if (user === null || user === "loading" || user.mustChangePassword) return;
    api
      .getSettings()
      .then((s) => setVersion(s.version.replace(/^v/, "")))
      .catch(() => {});
  }, [user]);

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
      <div className="flex min-h-screen items-center justify-center text-sm text-faint">
        <span className="cursor-block">dotgan </span>
      </div>
    );
  }

  if (user === null) {
    return <Login onLogin={(u) => setUser(u)} />;
  }

  // Bootstrap admin/admin (or any flagged account) must set a new password
  // before anything else is reachable.
  if (user.mustChangePassword) {
    return <ForcePasswordChange user={user} onDone={refreshMe} />;
  }

  return (
    <div className="flex min-h-screen flex-col">
      {/* header + tab row, NPG style */}
      <header className="border-b border-line bg-panel">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 pt-3 pb-1">
          <div className="flex items-center gap-2.5">
            <span className="flex h-8 w-8 items-center justify-center rounded-lg bg-primary-600 text-sm font-semibold text-white">
              돗
            </span>
            <div className="leading-tight">
              <p className="text-[15px] font-semibold">dotgan</p>
              <p className="text-[11px] text-faint">container registry</p>
            </div>
            <span className="ml-3 flex items-center gap-1.5 text-xs text-muted">
              <span className={`led ${healthy ? "" : "led-down"}`} aria-hidden />
              {healthy ? t("registryOnline") : t("registryUnreachable")}
            </span>
          </div>

          <div className="flex items-center gap-1.5">
            <ThemeToggle />
            <LangToggle />
            <button
              className="btn btn-ghost ml-2 gap-2 text-[13px] font-medium"
              onClick={() => setAccountOpen(true)}
              title={t("accountTitle")}
            >
              <span className="flex h-6 w-6 items-center justify-center rounded-full bg-primary-600 text-[11px] font-semibold text-white">
                {(user.displayName || user.username).slice(0, 1).toUpperCase()}
              </span>
              {user.displayName || user.username}
            </button>
          </div>
        </div>

        <nav className="mx-auto -mb-px flex max-w-6xl gap-1 px-6">
          {TABS.map(({ id, labelKey }) => (
            <button
              key={id}
              onClick={() => navigate(id)}
              className={`tab-item ${tab === id ? "active" : ""}`}
            >
              <Icon name={id} />
              {t(labelKey)}
            </button>
          ))}
        </nav>
      </header>

      <main className="reveal mx-auto w-full max-w-6xl grow p-6">
        {tab === "repositories" && <Repositories />}
        {tab === "secrets" && <Secrets />}
        {tab === "logs" && <Logs />}
        {tab === "settings" && <Settings me={user} />}
      </main>

      {/* footer, NPG style: product · version · links */}
      <footer className="border-t border-line bg-panel">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4 text-xs text-muted">
          <span>
            <span className="font-semibold text-ink">dotgan</span>
            <span className="mx-1.5 text-faint">·</span>돗간
            {version && (
              <>
                <span className="mx-1.5 text-faint">·</span>v{version}
              </>
            )}
          </span>
          <span className="flex items-center gap-4">
            <a
              className="hover:text-ink"
              href="https://github.com/youngjun-99/dotgan"
              target="_blank"
              rel="noreferrer"
            >
              GitHub
            </a>
            <a
              className="hover:text-ink"
              href="https://hub.docker.com/r/nyj5979/dotgan"
              target="_blank"
              rel="noreferrer"
            >
              Docker Hub
            </a>
          </span>
        </div>
      </footer>

      {accountOpen && (
        <AccountModal
          me={user}
          onClose={() => setAccountOpen(false)}
          onChanged={refreshMe}
          onLogout={() => {
            void api.logout().finally(() => setUser(null));
          }}
        />
      )}
    </div>
  );
}
