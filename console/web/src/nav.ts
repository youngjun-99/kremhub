// The rail: every page of the console, where it lives and who sees it. The
// paths are the ones the console has always used, so old bookmarks still work.
import {
  Archive,
  Bot,
  Boxes,
  FileClock,
  HardDrive,
  History,
  KeyRound,
  Lock,
  MonitorSmartphone,
  Network,
  ScanSearch,
  UserRound,
  Webhook,
  Wrench,
  type LucideIcon,
} from "lucide-react";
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
  icon: LucideIcon;
  roles: Role[];
}

const ALL: Role[] = ["admin", "developer"];
const ADMIN: Role[] = ["admin"];

export const NAV: Array<{ title: MsgKey; pages: NavPage[] }> = [
  {
    title: "navRegistry",
    pages: [
      { id: "repositories", path: "/repositories", label: "tabRepositories", icon: Boxes, roles: ALL },
      { id: "scans", path: "/scans", label: "tabScans", icon: ScanSearch, roles: ALL },
    ],
  },
  {
    title: "navAccess",
    pages: [
      { id: "secrets", path: "/secrets", label: "tabSecrets", icon: KeyRound, roles: ALL },
      { id: "robots", path: "/settings/robots", label: "subRobots", icon: Bot, roles: ADMIN },
      { id: "trusted-ips", path: "/policies/trusted-ips", label: "navTrustedIps", icon: Network, roles: ADMIN },
    ],
  },
  {
    title: "navProtection",
    pages: [
      { id: "immutability", path: "/policies", label: "navImmutability", icon: Lock, roles: ALL },
      { id: "retention", path: "/policies/retention", label: "navRetention", icon: History, roles: ADMIN },
    ],
  },
  {
    title: "navOperations",
    pages: [
      { id: "storage", path: "/operations/storage", label: "subStorageGc", icon: HardDrive, roles: ADMIN },
      { id: "webhooks", path: "/operations/webhooks", label: "subWebhooks", icon: Webhook, roles: ADMIN },
      { id: "backup", path: "/operations/backup", label: "subBackup", icon: Archive, roles: ADMIN },
      { id: "logs", path: "/logs", label: "tabLogs", icon: FileClock, roles: ADMIN },
    ],
  },
  {
    title: "navConsole",
    pages: [
      { id: "users", path: "/settings/users", label: "subUsers", icon: UserRound, roles: ADMIN },
      { id: "session", path: "/settings/session", label: "subSession", icon: MonitorSmartphone, roles: ADMIN },
      { id: "maintenance", path: "/settings/maintenance", label: "subMaintenance", icon: Wrench, roles: ADMIN },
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
