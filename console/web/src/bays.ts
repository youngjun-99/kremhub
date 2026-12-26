// Squarified treemap: areas proportional to size, bays as close to square as
// the floor allows (Bruls, Huizing and van Wijk, 2000).
export interface Bay<T> {
  item: T;
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Lay out items (largest first, all sizes > 0) on a w × h floor. */
export function layoutBays<T extends { size: number }>(items: T[], w: number, h: number): Bay<T>[] {
  const total = items.reduce((sum, item) => sum + item.size, 0);
  if (total <= 0) return [];
  const scale = (w * h) / total;
  const out: Bay<T>[] = [];
  let x = 0;
  let y = 0;
  let row: T[] = [];
  let rest = items;

  // the widest-to-narrowest ratio of a row laid along a side
  const worst = (candidate: T[], side: number) => {
    const area = candidate.reduce((sum, item) => sum + item.size * scale, 0);
    const depth = area / side;
    return Math.max(
      ...candidate.map((item) => {
        const length = (item.size * scale) / depth;
        return Math.max(length / depth, depth / length);
      }),
    );
  };

  const place = (done: T[]) => {
    const area = done.reduce((sum, item) => sum + item.size * scale, 0);
    const vertical = w >= h; // a column on the left, or a strip on top
    const depth = area / (vertical ? h : w);
    let offset = 0;
    for (const item of done) {
      const length = (item.size * scale) / depth;
      out.push(
        vertical
          ? { item, x, y: y + offset, w: depth, h: length }
          : { item, x: x + offset, y, w: length, h: depth },
      );
      offset += length;
    }
    if (vertical) {
      x += depth;
      w -= depth;
    } else {
      y += depth;
      h -= depth;
    }
  };

  while (rest.length > 0) {
    const side = Math.min(w, h);
    const next = [...row, rest[0]];
    if (row.length === 0 || worst(next, side) <= worst(row, side)) {
      row = next;
      rest = rest.slice(1);
    } else {
      place(row);
      row = [];
    }
  }
  if (row.length > 0) place(row);
  return out;
}
