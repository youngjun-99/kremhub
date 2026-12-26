import { describe, expect, it } from "vitest";
import { byLastPush } from "./pages/Repositories";

describe("repository list", () => {
  it("puts the last push first and unknown pushes last, by name", () => {
    expect(
      byLastPush({
        repositories: ["b", "a", "old", "new"],
        tagCounts: {},
        latest: {
          old: { tag: "1", pushedAt: "2026-01-01T00:00:00Z" },
          new: { tag: "2", pushedAt: "2026-02-01T00:00:00Z" },
          b: { tag: "latest" },
        },
      }),
    ).toEqual(["new", "old", "a", "b"]);
  });
});
