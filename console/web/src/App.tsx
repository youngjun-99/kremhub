import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError, type User } from "./api";
import { LangToggle, useLang } from "./i18n";
import { Icon, type IconName } from "./icons";
import { TAB_POLICIES, visibleTabsForRole } from "./permissions";
import { AccountModal } from "./pages/AccountModal";
import { ForcePasswordChange } from "./pages/ForcePasswordChange";
import { Login } from "./pages/Login";
import { Logs } from "./pages/Logs";
import { Operations } from "./pages/Operations";
import { Policies } from "./pages/Policies";
import { Repositories } from "./pages/Repositories";
import { Scans } from "./pages/Scans";
import { Secrets } from "./pages/Secrets";
import { Settings } from "./pages/Settings";
import { linkClick, useSegments } from "./route";
import { ThemeToggle } from "./theme";

export default function App() {
  const { t } = useLang();
  const segments = useSegments();
  const [user, setUser] = useState<User | null | "loading">("loading");
  const [healthy, setHealthy] = useState(true);
  const [version, setVersion] = useState("");
  const [accountOpen, setAccountOpen] = useState(false);
  const navRef = useRef<HTMLElement>(null);
  const tabKey = segments[0] ?? "";

  // On a phone the tab strip scrolls; bring the current tab into view.
  useEffect(() => {
    navRef.current
      ?.querySelector<HTMLElement>('[aria-current="page"]')
      ?.scrollIntoView({ inline: "nearest", block: "nearest" });
  }, [tabKey, user]);

  const refreshMe = useCallback(() => {
    api
      .me()
      .then((r) => setUser(r.user))
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) setUser(null);
      });
  }, []);

  useEffect(refreshMe, [refreshMe]);

  // registry health in the header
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

  if (user === "loading") {
    return (
      <div
        role="status"
        className="flex min-h-dvh items-center justify-center text-sm text-muted"
      >
        {t("loading")}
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

  const visibleTabs = visibleTabsForRole(user.role);
  const requested = TAB_POLICIES.find((item) => item.id === segments[0])?.id;
  const activeTab =
    requested && visibleTabs.some((item) => item.id === requested)
      ? requested
      : visibleTabs[0].id;
  const rest = activeTab === requested ? segments.slice(1) : [];
  const healthLabel = healthy ? t("registryOnline") : t("registryUnreachable");

  return (
    <div className="flex min-h-dvh flex-col">
      <a className="skip-link" href="#main-content">
        {t("skipToContent")}
      </a>
      <header className="app-header sticky top-0 z-40 border-b border-line">
        <div className="mx-auto flex max-w-6xl items-center justify-between gap-3 px-4 pt-3 pb-1 sm:px-6">
          <div className="flex min-w-0 items-center gap-2.5">
            <a
              href="/"
              onClick={linkClick("/")}
              className="flex items-center gap-2.5 rounded-lg"
            >
              <span className="brand-mark">
                <img src="/logo.png" alt="" width={28} height={28} className="h-7 w-7" />
              </span>
              <span className="text-[15px] font-semibold tracking-[-0.01em]" translate="no">
                Dotgan
              </span>
            </a>
            <span
              className="status-chip ml-1 sm:ml-2"
              data-state={healthy ? "ok" : "down"}
              role="status"
              title={healthLabel}
            >
              <span className="status-dot" aria-hidden="true" />
              <span className={healthy ? "sr-only sm:not-sr-only" : ""}>
                {healthLabel}
              </span>
            </span>
          </div>

          <div className="flex items-center gap-1 sm:gap-1.5">
            <ThemeToggle />
            <LangToggle />
            <button
              type="button"
              className="btn btn-ghost ml-0.5 gap-2 px-1.5 sm:ml-2 sm:px-2.5"
              onClick={() => setAccountOpen(true)}
              aria-haspopup="dialog"
              title={t("accountTitle")}
            >
              <span
                className="flex h-7 w-7 items-center justify-center rounded-full bg-primary-600 text-[12px] font-semibold text-white"
                aria-hidden="true"
              >
                {(user.displayName || user.username).slice(0, 1).toUpperCase()}
              </span>
              <span className="sr-only md:not-sr-only md:max-w-32 md:truncate md:text-[13px] md:font-medium md:text-ink">
                {user.displayName || user.username}
              </span>
              <span className="badge hidden sm:inline-flex">{user.role}</span>
            </button>
          </div>
        </div>

        <nav
          ref={navRef}
          aria-label="Primary"
          className="scrollbar-none mx-auto -mb-px flex max-w-6xl gap-0.5 overflow-x-auto px-4 sm:px-6"
        >
          {visibleTabs.map(({ id, labelKey }) => (
            <a
              key={id}
              href={`/${id}`}
              onClick={linkClick(`/${id}`)}
              className="tab-item"
              aria-current={activeTab === id ? "page" : undefined}
            >
              <Icon name={id as IconName} />
              {t(labelKey)}
            </a>
          ))}
        </nav>
      </header>

      <main
        id="main-content"
        tabIndex={-1}
        className="mx-auto w-full max-w-6xl grow px-4 py-6 outline-none sm:px-6 sm:py-8"
      >
        {activeTab === "repositories" && (
          <Repositories role={user.role} selected={rest.join("/") || null} />
        )}
        {activeTab === "scans" && <Scans role={user.role} />}
        {activeTab === "secrets" && <Secrets />}
        {activeTab === "policies" && <Policies role={user.role} />}
        {activeTab === "operations" && <Operations sub={rest[0]} />}
        {activeTab === "logs" && <Logs />}
        {activeTab === "settings" && <Settings me={user} sub={rest[0]} />}
      </main>

      <footer className="border-t border-line bg-panel">
        <div className="mx-auto flex max-w-6xl flex-col gap-3 px-4 py-4 text-xs text-muted sm:flex-row sm:items-center sm:justify-between sm:px-6">
          <span>
            <span className="font-semibold text-ink" translate="no">
              Dotgan
            </span>
            {version && <span className="ml-1.5 tabular">v{version}</span>}
          </span>
          <span className="flex items-center gap-4">
            <a
              className="inline-flex items-center gap-1 hover:text-ink"
              href="https://github.com/youngjun-99/dotgan"
              target="_blank"
              rel="noopener noreferrer"
            >
              GitHub
              <Icon name="external" className="h-3.5 w-3.5" />
            </a>
            <a
              className="inline-flex items-center gap-1 hover:text-ink"
              href="https://hub.docker.com/r/nyj5979/dotgan"
              target="_blank"
              rel="noopener noreferrer"
            >
              Docker Hub
              <Icon name="external" className="h-3.5 w-3.5" />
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
