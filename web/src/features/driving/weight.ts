import { useEffect, useMemo, useState } from "react";
import { num } from "../../lib/format";
import { KG_PER_N, type Values, axleName, axles } from "./values";

/** Seconds. Bumps and curves move the weight by a tenth and more from one second to the next. */
const READINGS = 10;

interface Part {
  kg: number;
  /** Share of everything that the wheels carry, 0 to 1. */
  share: number;
}
export interface Trailers {
  count: number;
  /** All trailers together, as the game says. */
  kg: number;
  /** What the wheels carry more than the vehicle weighs. Negative: the trailer lifts the vehicle. */
  restingKg: number;
  /** The rest of the trailers' weight: it is on their own wheels. */
  ownKg: number;
}
export interface Weights {
  totalKg: number;
  wheels: (Part & { f: number; r: number })[];
  axles: (Part & { name: string })[];
  /** null when the wheels are in one line, like on a motorcycle. */
  left: Part | null;
  right: Part | null;
  trailers: Trailers | null;
}

/** Some vehicles report 0 for every wheel. That is no weight, but an unknown one. */
const known = (m: Values) => !!m.wheels?.length && m.wheels.every((w) => w.loadN !== undefined) && m.wheels.some((w) => w.loadN !== 0);

/** Loading, coupling and another vehicle change the weights: older readings do not count any more. */
const comparable = (a: Values, b: Values) =>
  a.vehicleWeightKg === b.vehicleWeightKg && a.grossWeightKg === b.grossWeightKg && a.trailerCount === b.trailerCount && a.wheels?.length === b.wheels?.length;

/** Who carries how much, as the average of the readings. */
export function weights(readings: Values[]): Weights | null {
  const last = readings.at(-1);
  if (!last?.wheels || !known(last)) return null;
  const used = readings.filter((m) => known(m) && comparable(m, last));
  const kg = last.wheels.map((_, i) => Math.max(0, (used.reduce((sum, m) => sum + (m.wheels?.[i]?.loadN ?? 0), 0) / used.length) * KG_PER_N));
  const totalKg = kg.reduce((a, b) => a + b, 0);
  if (totalKg <= 0) return null;
  const part = (list: { kg: number }[]): Part => {
    const sum = list.reduce((a, w) => a + w.kg, 0);
    return { kg: sum, share: sum / totalKg };
  };
  const wheels = last.wheels.map((w, i) => ({ f: w.f, r: w.r, ...part([{ kg: kg[i] ?? 0 }]) }));
  const rows = axles(wheels);
  const sides = rows.some((a) => a.length > 1);
  const own = last.vehicleWeightKg;
  const all = last.grossWeightKg;
  return {
    totalKg, wheels,
    axles: rows.map((a, i) => ({ name: axleName(i, rows.length), ...part(a) })),
    left: sides ? part(wheels.filter((w) => w.r < 0)) : null,
    right: sides ? part(wheels.filter((w) => w.r > 0)) : null,
    trailers: last.trailerCount && own != null && all != null ? { count: last.trailerCount, kg: all - own, restingKg: totalKg - own, ownKg: all - totalKg } : null,
  };
}

/** Collects one reading per second while the view is open. The app shows new values five times a second, the website once. */
export function useReadings(m: Values): Values[] {
  const [list, setList] = useState<{ at: number; m: Values }[]>([]);
  useEffect(() => {
    if (!known(m)) return;
    const now = Date.now();
    setList((old) => {
      const last = old.at(-1);
      if (last && comparable(last.m, m) && now - last.at < 900) return old;
      return [...old.filter((x) => comparable(x.m, m)), { at: now, m }].slice(-READINGS);
    });
  }, [m]);
  const last = list.at(-1);
  // After a change of the load, and before the first second is over, the current reading is all there is.
  return useMemo(() => (last && known(m) && comparable(last.m, m) ? list.map((x) => x.m) : [m]), [list, last, m]);
}

const kg = (v: number) => `${num(v)} kg`;
const about = (v: number) => `about ${num(Math.round(v / 10) * 10)} kg`;

/** What everything weighs, as pairs of a name and a value. */
export function weightFacts(m: Values, w: Weights | null): [string, string][] {
  const facts: [string, string][] = [];
  const own = m.vehicleWeightKg;
  const count = m.trailerCount ?? 0;
  const one = count === 1;
  if (m.grossWeightKg != null) facts.push(["Total weight", kg(m.grossWeightKg)]);
  if (own != null && m.cargoWeightKg != null) facts.push(["Vehicle without cargo", kg(own - m.cargoWeightKg)]);
  if (!count || own == null) return facts;
  if (m.grossWeightKg != null && m.trailerCargoWeightKg != null) facts.push([one ? "Trailer without cargo" : `${count} trailers without cargo`, kg(m.grossWeightKg - own - m.trailerCargoWeightKg)]);
  const t = w?.trailers;
  if (!t) return facts;
  // The wheels carry what the vehicle weighs within about 3 %. A smaller difference says nothing.
  const clear = Math.abs(t.restingKg) >= own * 0.03;
  facts.push([clear && t.restingKg < 0 ? (one ? "Trailer lifts your vehicle by" : "Trailers lift your vehicle by") : one ? "Trailer rests on your vehicle with" : "Trailers rest on your vehicle with", clear ? about(Math.abs(t.restingKg)) : "Almost nothing"]);
  facts.push([one ? "On the trailer's own wheels" : "On the trailers' own wheels", about(Math.max(0, clear ? t.ownKg : t.kg))]);
  return facts;
}
