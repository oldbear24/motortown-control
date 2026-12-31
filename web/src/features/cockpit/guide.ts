import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import type { Order, Warning } from "../../types";

export interface XY {
  x: number;
  y: number;
}
export interface Turn extends XY {
  atM: number;
  to: "left" | "right" | "back";
}
/** The way to a place as the server found it. Without a known road it is a straight line. */
export interface Way extends XY {
  name: string;
  lengthM: number;
  road: boolean;
  path: [number, number][];
  turns: Turn[];
  /** How long earlier drives took. Absent when too little has been driven, or with an older server. */
  seconds?: number | null;
  /** The seconds at every point of the path. */
  times?: number[];
  /** Part of the way on which somebody has driven before, from 0 to 1. */
  measured?: number;
}
export interface Destination extends XY {
  label: string;
}
/** What the driver wants. The app has the same rules (internal/agent/voice/guide.go). */
export interface Choice {
  /** A place of their own choice, which goes before the job. */
  to: Destination | null;
  /** Lead to fuel when it gets low, now, or not even when it is low. */
  fuel: "auto" | "now" | "no";
  /** The job whose way is not wanted. The next job leads again. */
  off: string;
}
export const noChoice: Choice = { to: null, fuel: "auto", off: "" };
export interface Target {
  /** Changes when another way is needed. */
  key: string;
  what: "Load at" | "Deliver to" | "Drive to" | "Refuel at" | "Charge at";
  to?: Destination;
  nearest?: "fuel" | "charger";
}
type Job = Pick<Order, "id" | "loadedAt" | "fromName" | "fromX" | "fromY" | "toName" | "toX" | "toY">;

const fuelWarnings = new Set(["low_fuel", "fuel_range"]);
type Kinds = Pick<Warning, "kind">[] | null | undefined;
const isLow = (warnings: Kinds) => !!warnings?.some((w) => fuelWarnings.has(w.kind));

/** Where the driver has to go: to fuel, to the chosen place or to the job. */
export function chooseTarget(choice: Choice, job: Job | undefined, warnings: Kinds, electric: boolean): Target | null {
  if (choice.fuel === "now" || (choice.fuel === "auto" && isLow(warnings))) {
    const nearest = electric ? "charger" : "fuel";
    return { key: nearest, what: electric ? "Charge at" : "Refuel at", nearest };
  }
  if (choice.to) return { key: `to-${Math.round(choice.to.x)},${Math.round(choice.to.y)}`, what: "Drive to", to: choice.to };
  if (!job || choice.off === job.id) return null;
  return job.loadedAt
    ? { key: `${job.id}-to`, what: "Deliver to", to: { x: job.toX, y: job.toY, label: job.toName } }
    : { key: `${job.id}-from`, what: "Load at", to: { x: job.fromX, y: job.fromY, label: job.fromName } };
}

/** The choice after the driver has cancelled the way that is shown. The one behind it comes back. */
export function cancel(choice: Choice, target: Target, warnings: Kinds, job: Pick<Job, "id"> | undefined): Choice {
  if (target.nearest) return { ...choice, fuel: isLow(warnings) ? "no" : "auto" };
  return choice.to ? { ...choice, to: null } : { ...choice, off: job?.id ?? "" };
}
/** The choice after a place was chosen. Whoever chooses one wants to go there, even if the fuel is low. */
export const driveTo = (choice: Choice, to: Destination, warnings: Kinds): Choice => ({ ...choice, to, fuel: isLow(warnings) ? "no" : "auto" });

const longest = 80; // bytes, a limit of the server
/** A place with a name that the server accepts. */
export function destination(p: XY, name: string | null): Destination {
  let label = (name ?? "").trim() || "the chosen point";
  while (new TextEncoder().encode(label).length > longest) label = [...label].slice(0, -1).join("");
  return { x: p.x, y: p.y, label };
}

const thereM = 120;
const awayM = 500;
const refuelled = 5; // percent more than before
/**
 * Ends a choice when it has been fulfilled: a place after the driver was there and drives
 * on, and fuel after refuelling.
 */
export class Upkeep {
  private lowest: number | null = null;
  private at: Destination | null = null;
  private arrived = false;

  next(choice: Choice, fuelPercent: number | null | undefined, me: XY): Choice {
    let { fuel, to } = choice;
    if (fuel === "auto") this.lowest = null;
    else if (fuelPercent != null) {
      if (this.lowest !== null && fuelPercent >= this.lowest + refuelled) [fuel, this.lowest] = ["auto", null];
      else this.lowest = Math.min(this.lowest ?? fuelPercent, fuelPercent);
    }
    if (to?.x !== this.at?.x || to?.y !== this.at?.y) [this.at, this.arrived] = [to, false];
    if (to) {
      const d = Math.hypot(to.x - me.x, to.y - me.y);
      this.arrived ||= d < thereM;
      if (this.arrived && d > awayM) [to, this.at, this.arrived] = [null, null, false];
    }
    return fuel === choice.fuel && to === choice.to ? choice : { ...choice, fuel, to };
  }
}

const choiceKey = "fleet.guide";
/** The choice of this browser tab. The map and the second screen share it. */
export function storedChoice(company: string): Choice {
  try {
    const c = JSON.parse(sessionStorage.getItem(`${choiceKey}.${company}`) ?? "null") as Choice | null;
    return c ? { ...noChoice, ...c } : noChoice;
  } catch {
    return noChoice;
  }
}
export const storeChoice = (company: string, choice: Choice) => sessionStorage.setItem(`${choiceKey}.${company}`, JSON.stringify(choice));

export interface Progress {
  /** Distance from the way. */
  offM: number;
  leftM: number;
  /** Seconds to the destination, or null when they are not known. */
  leftS: number | null;
  next: (XY & { to: Turn["to"]; inM: number }) | null;
  /** The turn after the next one. */
  then: (XY & { to: Turn["to"]; inM: number }) | null;
  /** The part of the way that is still ahead. */
  ahead: [number, number][];
  /** Direction of the way here, in degrees like the heading of the vehicle. */
  directionDeg: number;
}

/** Where a position is on the way. */
export function follow(way: Way, at: XY): Progress {
  let along = 0;
  let best = { off: Number.POSITIVE_INFINITY, along: 0, i: 1, t: 0, x: way.x, y: way.y };
  for (let i = 1; i < way.path.length; i++) {
    const [ax, ay] = way.path[i - 1] as [number, number];
    const [bx, by] = way.path[i] as [number, number];
    const l = Math.hypot(bx - ax, by - ay);
    const t = l > 0 ? Math.min(1, Math.max(0, ((at.x - ax) * (bx - ax) + (at.y - ay) * (by - ay)) / (l * l))) : 0;
    const [x, y] = [ax + (bx - ax) * t, ay + (by - ay) * t];
    const off = Math.hypot(at.x - x, at.y - y);
    if (off < best.off - 0.01) best = { off, along: along + l * t, i, t, x, y };
    along += l;
  }
  const first = way.turns.findIndex((t) => t.atM > best.along + 5);
  const turn = (i: number) => {
    const t = first < 0 ? undefined : way.turns[i];
    return t ? { to: t.to, x: t.x, y: t.y, inM: t.atM - best.along } : null;
  };
  const times = way.times?.length === way.path.length ? way.times : null;
  const passed = times ? (times[best.i - 1] ?? 0) + ((times[best.i] ?? 0) - (times[best.i - 1] ?? 0)) * best.t : 0;
  // Seen over some metres, because the first piece can be very short.
  let ahead = best.i;
  while (ahead < way.path.length - 1 && Math.hypot((way.path[ahead]?.[0] ?? 0) - best.x, (way.path[ahead]?.[1] ?? 0) - best.y) < 15) ahead++;
  const [dx, dy] = way.path[ahead] ?? [way.x, way.y];
  return {
    offM: best.off,
    leftM: along - best.along,
    leftS: times ? Math.max(0, (times.at(-1) ?? 0) - passed) : null,
    next: turn(first),
    then: turn(first + 1),
    ahead: [[best.x, best.y], ...way.path.slice(best.i)],
    directionDeg: (Math.atan2(dy - best.y, dx - best.x) * 180) / Math.PI,
  };
}

/** Difference of two directions from -180 to 180 degrees. Positive is to the right. */
export const angle = (from: number, to: number) => ((((to - from) % 360) + 540) % 360) - 180;

const offRoadM = 60;
const askAgainMs = 4000;
const straightAgainMs = 20_000;

export interface Guide {
  target: Target;
  /** null: there is no such place. undefined: not known yet. */
  way: Way | null | undefined;
  progress: Progress | null;
}
export type AskWay = (body: { from: XY; to?: Target["to"]; nearest?: Target["nearest"] }) => Promise<{ way: Way | null }>;

/** The clock time of the arrival. */
export const arrival = (seconds: number, now = Date.now()) => new Date(now + seconds * 1000).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" });

/** Keeps a way to the target and asks for a new one when the driver leaves it. */
export function useGuide(ask: AskWay, target: Target | null, position: XY | null | undefined): Guide | null {
  const [attempt, setAttempt] = useState(0);
  const at = useRef(position);
  at.current = position;
  const known = !!position;
  const result = useQuery({
    queryKey: ["way", target?.key ?? "", attempt],
    enabled: !!target && known,
    staleTime: Number.POSITIVE_INFINITY,
    gcTime: 60_000,
    retry: 1,
    // The old way stays on the screen until the new one is there, but never for another target.
    placeholderData: (old, query) => (query?.queryKey[1] === target?.key ? old : undefined),
    queryFn: async () => {
      const from = at.current;
      if (!target || !from) return { way: null };
      return ask({ from: { x: from.x, y: from.y }, ...(target.to ? { to: target.to } : { nearest: target.nearest }) });
    },
  });
  const way = result.data?.way;
  const progress = useMemo(() => (way && position ? follow(way, position) : null), [way, position]);
  const age = Date.now() - result.dataUpdatedAt;
  const again = !result.isFetching && !!progress && age > askAgainMs && ((way?.road && progress.offM > offRoadM) || (!way?.road && age > straightAgainMs));
  useEffect(() => {
    if (again) setAttempt((n) => n + 1);
  }, [again]);
  return target ? { target, way: result.isError ? undefined : way, progress } : null;
}

// ---- convoy

export interface Mate extends XY {
  id: string;
  name: string;
  headingDeg: number | null;
  speedKmh: number | null;
  fuelPercent: number | null;
}
export interface Gap {
  mate: Mate;
  m: number;
  road: boolean;
  side: "ahead" | "behind" | "here";
}
const togetherM = 40;

/** Who is in front and who is behind, seen in the direction of travel. */
export function gaps(me: XY & { headingDeg: number | null }, mates: Mate[], ways: ({ m: number; road: boolean } | undefined)[]): Gap[] {
  return mates
    .map((mate, i): Gap => {
      const straight = Math.hypot(mate.x - me.x, mate.y - me.y);
      const way = ways[i];
      const direction = (Math.atan2(mate.y - me.y, mate.x - me.x) * 180) / Math.PI;
      const behind = me.headingDeg !== null && Math.abs(angle(me.headingDeg, direction)) > 90;
      return { mate, m: straight < togetherM ? straight : (way?.m ?? straight), road: way?.road ?? false, side: straight < togetherM ? "here" : behind ? "behind" : "ahead" };
    })
    .sort((a, b) => a.m - b.m);
}

const watchMs = 30_000;
const lostM = 150;
export type History = Map<string, { at: number; m: number }[]>;
/** Remembers the gaps of the last seconds and says whose gap grows. */
export function trend(history: History, now: number, list: Gap[]): Map<string, "growing" | "closing"> {
  const out = new Map<string, "growing" | "closing">();
  for (const g of list) {
    const past = (history.get(g.mate.id) ?? []).filter((p) => now - p.at <= watchMs);
    const first = past[0];
    if (first && now - first.at > watchMs / 3) {
      if (g.m - first.m > lostM) out.set(g.mate.id, "growing");
      else if (first.m - g.m > lostM) out.set(g.mate.id, "closing");
    }
    if (!past.length || now - (past.at(-1)?.at ?? 0) >= 1000) past.push({ at: now, m: g.m });
    history.set(g.mate.id, past);
  }
  for (const id of history.keys()) if (!list.some((g) => g.mate.id === id)) history.delete(id);
  return out;
}

export type Measure = (pairs: [number, number, number, number][]) => Promise<{ distances: { m: number; road: boolean }[] }>;
/** The convoy by the roads that are known. The distances are measured every five seconds. */
export function useConvoy(measure: Measure, me: (XY & { headingDeg: number | null }) | null | undefined, mates: Mate[], active: boolean) {
  const now = useRef({ me, mates });
  now.current = { me, mates };
  const near = mates.slice(0, 12);
  const ids = near.map((m) => m.id).join();
  const ways = useQuery({
    queryKey: ["convoy", ids],
    enabled: active && !!me && near.length > 0,
    refetchInterval: 5000,
    retry: false,
    placeholderData: (old) => old,
    queryFn: async () => {
      const { me: from, mates: list } = now.current;
      if (!from) return new Map<string, { m: number; road: boolean }>();
      const asked = list.slice(0, 12);
      const { distances } = await measure(asked.map((m) => [from.x, from.y, m.x, m.y]));
      return new Map(asked.map((m, i) => [m.id, distances[i] as { m: number; road: boolean }]));
    },
  });
  const [history] = useState<History>(() => new Map());
  if (!me) return { list: [], trends: new Map<string, "growing" | "closing">() };
  const list = gaps(me, near, near.map((m) => ways.data?.get(m.id)));
  return { list, trends: trend(history, Date.now(), list) };
}
