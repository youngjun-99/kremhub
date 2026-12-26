import { describe, expect, it } from "vitest";
import { layoutBays } from "./bays";

describe("storage floor plan", () => {
  const items = [600, 300, 200, 80, 20].map((size, i) => ({ size, name: `r${i}` }));

  it("gives every repository an area proportional to its size, inside the floor", () => {
    const bays = layoutBays(items, 1000, 300);
    expect(bays).toHaveLength(items.length);
    for (const bay of bays) {
      expect(bay.w * bay.h).toBeCloseTo((bay.item.size / 1200) * 300_000, 3);
      expect(bay.x).toBeGreaterThanOrEqual(-1e-6);
      expect(bay.y).toBeGreaterThanOrEqual(-1e-6);
      expect(bay.x + bay.w).toBeLessThanOrEqual(1000 + 1e-6);
      expect(bay.y + bay.h).toBeLessThanOrEqual(300 + 1e-6);
    }
  });

  it("never overlaps two bays", () => {
    const bays = layoutBays(items, 1000, 300);
    bays.forEach((a, i) =>
      bays.slice(i + 1).forEach((b) => {
        const overlapX = Math.min(a.x + a.w, b.x + b.w) - Math.max(a.x, b.x);
        const overlapY = Math.min(a.y + a.h, b.y + b.h) - Math.max(a.y, b.y);
        expect(overlapX > 1e-6 && overlapY > 1e-6).toBe(false);
      }),
    );
  });

  it("has nothing to draw for an empty registry", () => {
    expect(layoutBays([], 1000, 300)).toEqual([]);
  });
});
