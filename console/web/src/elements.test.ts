import { expect, test } from "vitest";
import { assignSymbols, groupRepos, shortName } from "./elements";

test("groups by the first path segment, loose repositories last", () => {
  expect(groupRepos(["nginx", "live/web", "alpha/api", "live/team/api"])).toEqual([
    { folder: "alpha", repos: ["alpha/api"] },
    { folder: "live", repos: ["live/team/api", "live/web"] },
    { folder: null, repos: ["nginx"] },
  ]);
  expect(shortName("live/team/api")).toBe("team/api");
  expect(shortName("nginx")).toBe("nginx");
});

test("symbols are unique in a group and follow the words of the name", () => {
  const symbols = assignSymbols(["live/whatno-api", "live/whatno-web", "live/kremer", "alpha/kremer", "3proxy", "7"]);
  expect(symbols.get("live/whatno-api")).toBe("Wh");
  expect(symbols.get("live/whatno-web")).toBe("Ww");
  expect(symbols.get("live/kremer")).toBe("Kr");
  expect(symbols.get("alpha/kremer")).toBe("Kr");
  expect(symbols.get("3proxy")).toBe("Pr");
  expect(symbols.get("7")).toBe("X");
});

test("many similar names still get different symbols", () => {
  const names = Array.from({ length: 20 }, (_, i) => `app-${i}`);
  expect(new Set(assignSymbols(names).values()).size).toBe(20);
});
