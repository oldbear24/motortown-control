import type { Order, Site } from "../../types";
import { type Earning, average } from "../analytics/earnings";
import { type Economy, cargoName, makers, needs, straight } from "../production/economy";

interface XY {
  x: number;
  y: number;
}
/** Something that could be transported next. */
export interface Candidate {
  key: string;
  order: Order | null;
  cargo: string;
  cargoName: string;
  from: XY & { name: string };
  to: XY & { name: string };
  /** Set when there is no job yet. */
  sites?: { from: Site; to: Site };
}
export interface Suggestion extends Candidate {
  emptyM: number;
  loadedM: number;
  road: boolean;
  /** Part of the way with cargo, from 0 to 1. */
  loadedShare: number;
  paid: number | null;
  paidPerKm: number | null;
  /** For the whole way, or null when it is not known from earlier drives. */
  seconds: number | null;
  paidPerHour: number | null;
}
interface Way {
  m: number;
  road: boolean;
  seconds?: number | null;
}

const maxJobs = 20;
const maxIdeas = 20;
const sources = 10;
const leastM = 800; // closer ramps belong to the same factory

/** What could be loaded near a place: open jobs first, then cargo that is made close by. */
export function candidates(here: XY, open: Order[], economy: Economy | null): Candidate[] {
  const jobs = open.map((o): Candidate => ({ key: o.id, order: o, cargo: o.cargo, cargoName: o.cargoName, from: { name: o.fromName, x: o.fromX, y: o.fromY }, to: { name: o.toName, x: o.toX, y: o.toY } }))
    .sort((a, b) => straight(here, a.from) - straight(here, b.from)).slice(0, maxJobs);
  if (!economy) return jobs;
  const ideas: Candidate[] = [];
  const near = [...economy.sites.values()].filter((s) => s.recipes?.some((r) => r.out?.length)).sort((a, b) => straight(here, a) - straight(here, b)).slice(0, sources);
  for (const from of near) {
    const made = new Set((from.recipes ?? []).flatMap((r) => (r.out ?? []).flatMap((a) => a.of.slice(0, 1))));
    for (const cargo of made) {
      const places = [...new Map(needs(economy, cargo).map((n) => [n.at.id, n.at])).values()].filter((at) => straight(from, at) >= leastM).sort((a, b) => straight(from, a) - straight(from, b));
      for (const to of places.slice(0, 2)) {
        const same = jobs.some((j) => j.cargo === cargo && j.from.name === from.name && j.to.name === to.name);
        if (!same) ideas.push({ key: `${from.id}/${to.id}/${cargo}`, order: null, cargo, cargoName: cargoName(economy, cargo), from, to, sites: { from, to } });
      }
    }
  }
  return [...jobs, ...ideas.slice(0, maxIdeas)];
}

export type By = "share" | "money";
/** Puts the best transport first: the least empty driving, or the most money for the whole way. */
export function rate(list: Candidate[], ways: (Way | undefined)[], earned: Earning[], by: By): Suggestion[] {
  const out = list.flatMap((c, i): Suggestion[] => {
    const [empty, loaded] = [ways[i * 2], ways[i * 2 + 1]];
    if (!empty || !loaded) return [];
    const known = earned.filter((e) => e.fromName === c.from.name && e.toName === c.to.name && e.cargoName === c.cargoName && e.paidTimes > 0);
    const paid = known.length ? known.reduce((sum, e) => sum + (average(e) ?? 0), 0) / known.length : null;
    const total = Math.max(1, empty.m + loaded.m);
    const seconds = empty.seconds != null && loaded.seconds != null ? empty.seconds + loaded.seconds : null;
    return [{ ...c, seconds, paidPerHour: paid === null || !seconds ? null : (paid / seconds) * 3600, emptyM: empty.m, loadedM: loaded.m, road: empty.road && loaded.road, loadedShare: loaded.m / total, paid, paidPerKm: paid === null ? null : (paid / total) * 1000 }];
  });
  // Time says more than distance, but only when it is known for everything that is compared.
  const byTime = out.every((s) => s.paid === null || s.paidPerHour !== null);
  const money = (s: Suggestion) => (byTime ? s.paidPerHour : s.paidPerKm) ?? -1;
  // Jobs that somebody asked for go before ideas.
  return out.sort((a, b) => (by === "money" ? money(b) - money(a) : 0) || Number(!!b.order) - Number(!!a.order) || b.loadedShare - a.loadedShare);
}

/** What is made next to a place, so the way back need not be empty. */
export function onward(economy: Economy | null, at: XY): string[] {
  if (!economy) return [];
  const names = new Set<string>();
  for (const site of economy.sites.values()) if (straight(site, at) <= 500) for (const r of site.recipes ?? []) for (const a of r.out ?? []) if (a.of[0] && makers(economy, a.of[0]).length) names.add(cargoName(economy, a.of[0]));
  return [...names].slice(0, 2);
}
