import { useState } from "react";
import { KG_PER_N, type Values, axleName, axles } from "./values";

/** Bumps and curves move the weight by a tenth and more within a second. */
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

/** Collects the last readings while the view is open. */
export function useReadings(m: Values): Values[] {
  const [list, setList] = useState<Values[]>([]);
  if (!m.wheels?.length || list.at(-1)?.wheels === m.wheels) return m.wheels?.length ? list : [m];
  const next = [...list, m].slice(-READINGS);
  setList(next); // React renders again at once, before anything is shown
  return next;
}
