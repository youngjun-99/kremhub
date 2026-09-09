import type { Role } from "./api";
import type { MsgKey } from "./i18n";

export const TAB_POLICIES: Array<{ id: string; labelKey: MsgKey; roles: Role[] }> = [
  { id: "repositories", labelKey: "tabRepositories", roles: ["admin", "developer"] },
  { id: "scans", labelKey: "tabScans", roles: ["admin", "developer"] },
  { id: "secrets", labelKey: "tabSecrets", roles: ["admin", "developer"] },
  { id: "policies", labelKey: "tabPolicies", roles: ["admin", "developer"] },
  { id: "operations", labelKey: "tabOperations", roles: ["admin"] },
  { id: "logs", labelKey: "tabLogs", roles: ["admin"] },
  { id: "settings", labelKey: "tabSettings", roles: ["admin"] },
];

export function visibleTabsForRole(role: Role) {
  return TAB_POLICIES.filter((tab) => tab.roles.includes(role));
}
