// The rail: every page of the console, where it lives and who sees it. The
// paths are the ones the console has always used, so old bookmarks still work.
import { Box, HardDrive, KeyRound, Lock, Settings2, type LucideIcon } from "lucide-react";
import type { Role } from "./api";
import type { MsgKey } from "./i18n";

export type PageId =
  | "repositories"
  | "scans"
  | "secrets"
  | "robots"
  | "trusted-ips"
  | "immutability"
  | "retention"
  | "storage"
  | "webhooks"
  | "backup"
  | "logs"
  | "users"
  | "session"
  | "maintenance";

export interface NavPage {
  id: PageId;
  path: string;
  label: MsgKey;
  roles: Role[];
}

const ALL: Role[] = ["admin", "developer"];
const ADMIN: Role[] = ["admin"];

export interface NavGroup {
  title: MsgKey;
  icon: LucideIcon;
  pages: NavPage[];
}

/** Five places in the rail; the pages of a place are tabs at the top of it. */
export const NAV: NavGroup[] = [
  {
    title: "tabRepositories",
    icon: Box,
    pages: [{ id: "repositories", path: "/repositories", label: "tabRepositories", roles: ALL }],
  },
  {
    title: "navAccess",
    icon: KeyRound,
    pages: [
      { id: "secrets", path: "/secrets", label: "tabSecrets", roles: ALL },
      { id: "robots", path: "/settings/robots", label: "subRobots", roles: ADMIN },
      { id: "trusted-ips", path: "/policies/trusted-ips", label: "navTrustedIps", roles: ADMIN },
    ],
  },
  {
    title: "navProtection",
    icon: Lock,
    pages: [
      { id: "immutability", path: "/policies", label: "navImmutability", roles: ALL },
      { id: "retention", path: "/policies/retention", label: "navRetention", roles: ADMIN },
      { id: "scans", path: "/scans", label: "tabScans", roles: ALL },
    ],
  },
  {
    title: "navStorage",
    icon: HardDrive,
    pages: [
      { id: "storage", path: "/operations/storage", label: "subStorageGc", roles: ADMIN },
      { id: "backup", path: "/operations/backup", label: "subBackup", roles: ADMIN },
    ],
  },
  {
    title: "navSettings",
    icon: Settings2,
    pages: [
      { id: "users", path: "/settings/users", label: "subUsers", roles: ADMIN },
      { id: "session", path: "/settings/session", label: "subSession", roles: ADMIN },
      { id: "webhooks", path: "/operations/webhooks", label: "subWebhooks", roles: ADMIN },
      { id: "logs", path: "/logs", label: "tabLogs", roles: ADMIN },
      { id: "maintenance", path: "/settings/maintenance", label: "subMaintenance", roles: ADMIN },
    ],
  },
];

/** The groups a role can open, without empty ones. */
export function navForRole(role: Role) {
  return NAV.map((group) => ({
    ...group,
    pages: group.pages.filter((page) => page.roles.includes(role)),
  })).filter((group) => group.pages.length > 0);
}

/**
 * The page a URL names. Section roots open their first page (/settings,
 * /operations) and anything unknown or not allowed opens the repositories.
 */
export function pageFor(segments: string[], role: Role): NavPage {
  const pages = navForRole(role).flatMap((group) => group.pages);
  const [section = "", sub] = segments;
  // scanning used to live under /operations
  if (section === "operations" && sub === "scans") return pages.find((p) => p.id === "scans")!;
  return (
    pages.find((page) => sub !== undefined && page.path === `/${section}/${sub}`) ??
    pages.find((page) => page.path === `/${section}`) ??
    pages.find((page) => section !== "" && section !== "policies" && page.path === defaultPath(section)) ??
    pages[0]
  );
}

function defaultPath(section: string): string {
  return section === "settings" ? "/settings/users" : `/${section}/storage`;
}
