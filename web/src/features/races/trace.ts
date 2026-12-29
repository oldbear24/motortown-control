import { type Common, type Dot, compare } from "../driving/replay";

/** Seconds since the start, x, y and km/h. */
export type Trace = [t: number, x: number, y: number, kmh: number | null][];

export function dotsOf(trace: Trace): Dot[] {
  const out: Dot[] = [];
  for (const [t, x, y, kmh] of trace) {
    const last = out.at(-1);
    const step = last ? Math.hypot(x - last.x, y - last.y) : 0;
    // A respawn is no way.
    const jump = !!last && step > 140 * Math.max(t - last.t / 1000, 1);
    out.push({ t: t * 1000, x, y, m: (last?.m ?? 0) + (jump ? 0 : step), kmh, part: (last?.part ?? 0) + (jump ? 1 : 0) });
  }
  return out;
}

const leastM = 100;
export const compareLaps = (a: Trace, b: Trace): Common | null => compare(dotsOf(a), dotsOf(b), leastM);

export interface Sector {
  fromM: number;
  toM: number;
  /** Seconds that the first lap won here against the second one. */
  gain: number;
}
/** Splits the common way into equal parts, and says where time was won and lost. */
export function sectors(c: Common, parts: number): Sector[] {
  const at = (m: number) => {
    const i = c.rows.findIndex((r) => r.m >= m);
    if (i <= 0) return c.rows[i === 0 ? 0 : c.rows.length - 1]?.lead ?? 0;
    const [a, b] = [c.rows[i - 1], c.rows[i]] as [Common["rows"][0], Common["rows"][0]];
    return a.lead + ((b.lead - a.lead) * (m - a.m)) / (b.m - a.m || 1);
  };
  return Array.from({ length: parts }, (_, i) => {
    const [fromM, toM] = [(c.lengthM * i) / parts, (c.lengthM * (i + 1)) / parts];
    return { fromM, toM, gain: at(toM) - at(fromM) };
  });
}

/** The way of the first lap in the colours of its sectors. */
export function gainParts(a: Trace, c: Common, list: Sector[]): { points: { x: number; y: number }[]; gain: number }[] {
  const way = dotsOf(a);
  const start = way.find((d) => d.t >= c.fromA)?.m ?? 0;
  return list.map((s, i) => {
    const inside = way.filter((d) => d.m - start >= s.fromM && (i === list.length - 1 || d.m - start <= s.toM));
    const after = way.find((d) => d.m - start > s.toM);
    return { gain: s.gain, points: (after && i < list.length - 1 ? [...inside, after] : inside).map(({ x, y }) => ({ x, y })) };
  });
}
