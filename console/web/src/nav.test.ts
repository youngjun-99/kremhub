import { describe, expect, it } from "vitest";
import { navForRole, pageFor } from "./nav";

const ids = (role: "admin" | "developer") =>
  navForRole(role).flatMap((group) => group.pages.map((page) => page.id));

describe("role navigation", () => {
  it("shows an admin every page", () => {
    expect(ids("admin")).toEqual([
      "repositories", "scans", "secrets", "robots", "trusted-ips", "immutability", "retention",
      "storage", "webhooks", "backup", "logs", "users", "session", "maintenance",
    ]);
  });
  it("shows a developer only the shared pages", () => {
    expect(ids("developer")).toEqual(["repositories", "scans", "secrets", "immutability"]);
  });
});

describe("page for a URL", () => {
  it.each([
    [[], "repositories"],
    [["repositories", "alpha", "api"], "repositories"],
    [["policies"], "immutability"],
    [["policies", "retention"], "retention"],
    [["policies", "trusted-ips"], "trusted-ips"],
    [["operations"], "storage"],
    [["operations", "webhooks"], "webhooks"],
    [["operations", "scans"], "scans"],
    [["settings"], "users"],
    [["settings", "robots"], "robots"],
    [["nowhere"], "repositories"],
  ])("opens %j", (segments, page) => {
    expect(pageFor(segments, "admin").id).toBe(page);
  });
  it.each([[["logs"]], [["settings", "users"]], [["operations"]], [["settings", "robots"]]])(
    "sends a developer away from %j",
    (segments) => {
      expect(pageFor(segments, "developer").id).toBe("repositories");
    },
  );
  it("keeps a developer on the shared policy page", () => {
    expect(pageFor(["policies", "retention"], "developer").id).toBe("immutability");
  });
});
