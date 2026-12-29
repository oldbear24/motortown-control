import type { Position } from "../../types";
import type { Values } from "./values";

export interface Recorded {
  at: string;
  metrics: Values;
  position?: Position | null;
  via?: [number, number][];
  break?: boolean;
}
/** One place on a track with the moment it was passed. */
export interface Dot {
  t: number;
  x: number;
  y: number;
  /** Distance from the beginning. */
  m: number;
  kmh: number | null;
  /** Dots of different parts are not connected: the way between them is not known. */
  part: number;
}

/** The track with every recorded position. The time between two points is spread over the way. */
export function dots(points: Recorded[]): Dot[] {
  const out: Dot[] = [];
  let part = 0;
  let last: Recorded | null = null;
  for (const p of points) {
    if (!p.position) {
      last = null;
      continue;
    }
    const t = Date.parse(p.at);
    const from = out.at(-1);
    const kmh = p.metrics.speedKmh ?? null;
    if (!last || p.break || !from) {
      if (from) part++;
      out.push({ t, x: p.position.x, y: p.position.y, m: from?.m ?? 0, kmh, part });
    } else {
      const way: [number, number][] = [[from.x, from.y], ...(p.via ?? []), [p.position.x, p.position.y]];
      const along = [0];
      for (let i = 1; i < way.length; i++) along.push((along[i - 1] as number) + Math.hypot((way[i]?.[0] ?? 0) - (way[i - 1]?.[0] ?? 0), (way[i]?.[1] ?? 0) - (way[i - 1]?.[1] ?? 0)));
      const total = along.at(-1) ?? 0;
      for (let i = 1; i < way.length; i++) {
        const share = total > 0 ? (along[i] as number) / total : i / (way.length - 1);
        const [x, y] = way[i] as [number, number];
        out.push({ t: from.t + (t - from.t) * share, x, y, m: from.m + (along[i] as number), kmh: from.kmh === null || kmh === null ? kmh : from.kmh + (kmh - from.kmh) * share, part });
      }
    }
    last = p;
  }
  return out;
}

/** Index of the last dot at or before a moment, or -1. */
function before(list: Dot[], t: number): number {
  let [low, high] = [0, list.length];
  while (low < high) {
    const mid = (low + high) >> 1;
    if ((list[mid] as Dot).t <= t) low = mid + 1;
    else high = mid;
  }
  return low - 1;
}

/** Where the vehicle was at a moment, or null when that is not known. */
export function placeAt(list: Dot[], t: number): { x: number; y: number } | null {
  const i = before(list, t);
  const a = list[i];
  const b = list[i + 1];
  if (!a || (!b && t > a.t)) return null;
  if (!b || a.t === t) return { x: a.x, y: a.y };
  if (a.part !== b.part) return null;
  const share = (t - a.t) / (b.t - a.t || 1);
  return { x: a.x + (b.x - a.x) * share, y: a.y + (b.y - a.y) * share };
}

export interface Row {
  /** Distance from the beginning of the common road. */
  m: number;
  /** Seconds by which the first drive is ahead. */
  lead: number;
  a: number | null;
  b: number | null;
}
export interface Common {
  lengthM: number;
  /** Beginning of the common road in both drives. */
  fromA: number;
  fromB: number;
  secondsA: number;
  secondsB: number;
  rows: Row[];
}

const besideM = 20; // the lanes of one road
const cellM = 80;
const lookAhead = 80;
const misses = 4;
const leastM = 500;

/** The longest road that both drives took in the same direction, and who was faster on it. */
export function compare(a: Dot[], b: Dot[], least = leastM): Common | null {
  const cells = new Map<string, number[]>();
  for (let j = 0; j + 1 < b.length; j++) {
    const d = b[j] as Dot;
    if (d.part !== b[j + 1]?.part) continue;
    const key = `${Math.floor(d.x / cellM)},${Math.floor(d.y / cellM)}`;
    const cell = cells.get(key);
    if (cell) cell.push(j);
    else cells.set(key, [j]);
  }
  // The place on a piece of the other drive that lies beside a dot.
  const beside = (p: Dot, dx: number, dy: number, j: number) => {
    const [q, r] = [b[j] as Dot, b[j + 1]];
    if (!r || q.part !== r.part) return null;
    const [ex, ey] = [r.x - q.x, r.y - q.y];
    const l = ex * ex + ey * ey;
    if (l === 0 || dx * ex + dy * ey <= 0) return null; // standing, or the other direction
    const share = Math.min(1, Math.max(0, ((p.x - q.x) * ex + (p.y - q.y) * ey) / l));
    const off = Math.hypot(p.x - q.x - ex * share, p.y - q.y - ey * share);
    return off > besideM ? null : { off, j, t: q.t + (r.t - q.t) * share, kmh: q.kmh === null || r.kmh === null ? null : q.kmh + (r.kmh - q.kmh) * share };
  };
  type Match = NonNullable<ReturnType<typeof beside>>;
  let best: { p: Dot; o: Match }[] = [];
  let run: { p: Dot; o: Match }[] = [];
  let missed = 0;
  const length = (r: typeof run) => (r.at(-1)?.p.m ?? 0) - (r[0]?.p.m ?? 0);
  const close = () => {
    if (length(run) > length(best)) best = run;
    run = [];
    missed = 0;
  };
  for (let i = 0; i < a.length; i++) {
    const p = a[i] as Dot;
    const next = a[i + 1]?.part === p.part ? (a[i + 1] as Dot) : p;
    const past = a[i - 1]?.part === p.part ? (a[i - 1] as Dot) : p;
    if (run.length && run[0]?.p.part !== p.part) close();
    const [dx, dy] = [next.x - past.x, next.y - past.y];
    if (dx === 0 && dy === 0) continue;
    let found: Match | null = null;
    const last = run.at(-1)?.o.j;
    const options: number[] = [];
    if (last !== undefined) for (let j = last; j < Math.min(b.length - 1, last + lookAhead); j++) options.push(j);
    else for (let cx = -1; cx <= 1; cx++) for (let cy = -1; cy <= 1; cy++) options.push(...(cells.get(`${Math.floor(p.x / cellM) + cx},${Math.floor(p.y / cellM) + cy}`) ?? []));
    for (const j of options) {
      const o = beside(p, dx, dy, j);
      if (o && (!found || o.off < found.off)) found = o;
      else if (last !== undefined && found && !o && j > found.j + 3) break; // the same road comes again later
    }
    if (found && (last === undefined || found.t >= (run.at(-1)?.o.t ?? 0))) {
      run.push({ p, o: found });
      missed = 0;
    } else if (run.length && ++missed > misses) close();
  }
  close();
  const [first, end] = [best[0], best.at(-1)];
  if (!first || !end || length(best) < least) return null;
  return {
    lengthM: length(best), fromA: first.p.t, fromB: first.o.t, secondsA: (end.p.t - first.p.t) / 1000, secondsB: (end.o.t - first.o.t) / 1000,
    rows: best.map(({ p, o }) => ({ m: p.m - first.p.m, lead: (o.t - first.o.t - (p.t - first.p.t)) / 1000, a: p.kmh, b: o.kmh })),
  };
}
