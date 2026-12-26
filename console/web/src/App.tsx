import { AppShell } from "@astryxdesign/core/AppShell";
import { DropdownMenu } from "@astryxdesign/core/DropdownMenu";
import {
  SideNav,
  SideNavHeading,
  SideNavItem,
  SideNavSection,
} from "@astryxdesign/core/SideNav";
import { CircleUserRound } from "lucide-react";
import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { api, ApiError, type User } from "./api";
import { KremhubMark } from "./brand";
import { LangToggle, useLang } from "./i18n";
import { navForRole, pageFor, type NavPage } from "./nav";
import { AccountModal } from "./pages/AccountModal";
import { ForcePasswordChange } from "./pages/ForcePasswordChange";
import { Login } from "./pages/Login";
import { Repositories } from "./pages/Repositories";
import { linkClick, useSegments } from "./route";
import { ssoResult } from "./sso";
import { ThemeToggle } from "./theme";
import { ErrorLine, ICON, Loading, Notice, Status } from "./ui";

// Each page is its own chunk, so signing in does not download all of them.
const Backup = lazy(() => import("./pages/Backup").then((m) => ({ default: m.Backup })));
const Logs = lazy(() => import("./pages/Logs").then((m) => ({ default: m.Logs })));
const Immutability = lazy(() => import("./pages/Policies").then((m) => ({ default: m.Immutability })));
const Retention = lazy(() => import("./pages/Policies").then((m) => ({ default: m.Retention })));
const Robots = lazy(() => import("./pages/Robots").then((m) => ({ default: m.Robots })));
const Scans = lazy(() => import("./pages/Scans").then((m) => ({ default: m.Scans })));
const Secrets = lazy(() => import("./pages/Secrets").then((m) => ({ default: m.Secrets })));
const Maintenance = lazy(() => import("./pages/Settings").then((m) => ({ default: m.Maintenance })));
const SessionSettings = lazy(() => import("./pages/Settings").then((m) => ({ default: m.SessionSettings })));
const Storage = lazy(() => import("./pages/Storage").then((m) => ({ default: m.Storage })));
const TrustedIps = lazy(() => import("./pages/TrustedIps").then((m) => ({ default: m.TrustedIps })));
const Users = lazy(() => import("./pages/Users").then((m) => ({ default: m.Users })));
const Webhooks = lazy(() => import("./pages/Webhooks").then((m) => ({ default: m.Webhooks })));

/** Registry health, checked every 30 seconds. */
function useHealth() {
  const [healthy, setHealthy] = useState(true);
  useEffect(() => {
    const check = () =>
      fetch("/healthz")
        .then((r) => setHealthy(r.ok))
        .catch(() => setHealthy(false));
    void check();
    const timer = setInterval(check, 30_000);
    return () => clearInterval(timer);
  }, []);
  return healthy;
}

function Rail({
  user,
  active,
  version,
  healthy,
  onAccount,
  onSignOut,
}: {
  user: User;
  active: NavPage;
  version: string;
  healthy: boolean;
  onAccount: () => void;
  onSignOut: () => void;
}) {
  const { t } = useLang();
  const name = user.displayName || user.username;
  return (
      <SideNav
        header={<SideNavHeading heading="KremHub" icon={<KremhubMark size={32} />} headingHref="/" />}
        footer={
          <div className="flex flex-col gap-2">
            <div className="flex items-center gap-1">
              <div className="min-w-0 grow">
                <DropdownMenu
                  button={{
                    label: name,
                    variant: "ghost",
                    icon: <CircleUserRound {...ICON} size={18} />,
                  }}
                  placement="above"
                  items={[
                    { label: t("accountTitle"), description: user.role, onClick: onAccount },
                    { type: "divider" },
                    { label: t("signOut"), onClick: onSignOut },
                  ]}
                />
              </div>
              <ThemeToggle />
            </div>
            <div className="flex items-center justify-between gap-2 ps-2 text-[13px]">
              <span role="status">
                <Status tone={healthy ? "success" : "error"}>
                  {healthy ? t("registryOnline") : t("registryUnreachable")}
                </Status>
              </span>
              <LangToggle />
            </div>
            <p className="flex flex-wrap gap-x-3 px-2 text-xs text-secondary">
              {version && <span className="tabular">v{version}</span>}
              <a
                className="underline-offset-4 hover:underline"
                href="https://github.com/youngjun-99/kremhub"
                target="_blank"
                rel="noopener noreferrer"
              >
                GitHub
              </a>
              <a
                className="underline-offset-4 hover:underline"
                href="https://hub.docker.com/r/nyj5979/kremhub"
                target="_blank"
                rel="noopener noreferrer"
              >
                Docker Hub
              </a>
            </p>
          </div>
        }
      >
        <SideNavSection title={t("navMain")} isHeaderHidden>
          {navForRole(user.role).map((group) => (
            <SideNavItem
              key={group.title}
              label={t(group.title)}
              icon={<group.icon {...ICON} size={18} />}
              href={group.pages[0].path}
              isSelected={group.pages.some((page) => page.id === active.id)}
            />
          ))}
        </SideNavSection>
      </SideNav>
  );
}

/** The pages of the open place, as tabs. A place with one page has none. */
function Tabs({ user, active }: { user: User; active: NavPage }) {
  const { t } = useLang();
  const group = navForRole(user.role).find((g) => g.pages.some((page) => page.id === active.id));
  if (!group || group.pages.length < 2) return null;
  return (
    <nav className="tabs" aria-label={t(group.title)}>
      {group.pages.map((page) => (
        <a
          key={page.id}
          href={page.path}
          onClick={linkClick(page.path)}
          aria-current={page.id === active.id ? "page" : undefined}
        >
          {t(page.label)}
        </a>
      ))}
    </nav>
  );
}

function PageContent({ page, rest, user }: { page: NavPage; rest: string[]; user: User }) {
  switch (page.id) {
    case "repositories":
      return <Repositories role={user.role} selected={rest.join("/") || null} />;
    case "scans":
      return <Scans role={user.role} />;
    case "secrets":
      return <Secrets />;
    case "robots":
      return <Robots />;
    case "trusted-ips":
      return <TrustedIps />;
    case "immutability":
      return <Immutability />;
    case "retention":
      return <Retention />;
    case "storage":
      return <Storage />;
    case "webhooks":
      return <Webhooks />;
    case "backup":
      return <Backup />;
    case "logs":
      return <Logs />;
    case "users":
      return <Users me={user} />;
    case "session":
      return <SessionSettings />;
    case "maintenance":
      return <Maintenance />;
  }
}

export default function App() {
  const { t } = useLang();
  const segments = useSegments();
  const path = segments.join("/");
  const [user, setUser] = useState<User | null | "loading">("loading");
  const [version, setVersion] = useState("");
  const [accountOpen, setAccountOpen] = useState(false);
  const [navOpen, setNavOpen] = useState(false);
  const healthy = useHealth();
  // the result of connecting single sign-on, read once from the URL
  const [sso, setSso] = useState(() => ssoResult(window.location.search));

  // following a link closes the drawer on a phone
  useEffect(() => setNavOpen(false), [path]);
  useEffect(() => {
    if (!sso || user === null || user === "loading") return;
    if (new URLSearchParams(window.location.search).has("sso")) {
      window.history.replaceState(null, "", window.location.pathname);
    }
  }, [sso, user]);

  const refreshMe = useCallback(() => {
    api
      .me()
      .then((r) => setUser(r.user))
      .catch((e) => {
        if (e instanceof ApiError && e.status === 401) setUser(null);
      });
  }, []);
  useEffect(refreshMe, [refreshMe]);

  useEffect(() => {
    if (user === null || user === "loading" || user.mustChangePassword) return;
    if (user.role !== "admin") return; // settings are for admins
    api
      .getSettings()
      .then((s) => setVersion(s.version.replace(/^v/, "")))
      .catch(() => {});
  }, [user]);

  const page = user && user !== "loading" ? pageFor(segments, user.role) : null;
  const title = page ? t(page.label) : "";
  useEffect(() => {
    document.title = title ? `${title} · KremHub` : "KremHub";
  }, [title]);

  if (user === "loading") {
    return (
      <div role="status" className="flex min-h-dvh items-center justify-center text-secondary">
        {t("loading")}
      </div>
    );
  }
  if (user === null) return <Login onLogin={(u) => {
    setSso(null); // the sign-in page has shown it
    setUser(u);
  }} />;
  // Bootstrap admin/admin (or any flagged account) must set a new password
  // before anything else is reachable.
  if (user.mustChangePassword) return <ForcePasswordChange user={user} onDone={refreshMe} />;

  return (
    <AppShell
      variant="wash"
      contentPadding={0}
      mobileNav={{ isOpen: navOpen, onOpenChange: setNavOpen, breakpoint: "lg" }}
      sideNav={
        <Rail
          user={user}
          active={page!}
          version={version}
          healthy={healthy}
          onAccount={() => {
            setNavOpen(false);
            setAccountOpen(true);
          }}
          onSignOut={() => void api.logout().finally(() => setUser(null))}
        />
      }
    >
      {sso && (
        <div className="page-notice">
          {sso.ok ? <Notice>{t(sso.message)}</Notice> : <ErrorLine error={t(sso.message)} />}
        </div>
      )}
      <Tabs user={user} active={page!} />
      <Suspense fallback={<Loading />}>
        <PageContent
          key={page!.id}
          page={page!}
          rest={page!.id === "repositories" ? segments.slice(1) : []}
          user={user}
        />
      </Suspense>
      {accountOpen && (
        <AccountModal me={user} onClose={() => setAccountOpen(false)} onChanged={refreshMe} />
      )}
    </AppShell>
  );
}
