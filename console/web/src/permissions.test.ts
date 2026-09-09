import { describe, expect, it } from "vitest";
import { visibleTabsForRole } from "./permissions";

describe("role navigation", () => {
  it.each([
    ["admin", ["repositories", "scans", "secrets", "policies", "operations", "logs", "settings"]],
    ["developer", ["repositories", "scans", "secrets", "policies"]],
  ] as const)("shows only %s tabs", (role, expected) => {
    expect(visibleTabsForRole(role).map((tab) => tab.id)).toEqual(expected);
  });
});
