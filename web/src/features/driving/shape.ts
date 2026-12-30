import type { VehicleRef } from "../../types";
import { type Values, axles } from "./values";

/** The game does not send shapes. The kind follows from the model's name and its weight. */
export type Body = "tractor" | "truck" | "bus" | "car";
export interface Box {
  /** Metres from the front of the vehicle. */
  x: number;
  length: number;
  bottom: number;
  top: number;
}
export interface Shape {
  body: Body;
  /** Metres from the front of the vehicle to the end of the last trailer. */
  length: number;
  height: number;
  vehicleLength: number;
  cabEnd: number;
  /** Where the axles really are: the game sends their position. */
  axles: number[];
  /** Where the vehicle itself carries cargo, or null for tractors and buses. */
  hold: Box | null;
  /** Their number is known, their size and wheels are not. */
  trailers: Box[];
}

export function bodyOf(vehicle: VehicleRef | null | undefined, emptyKg: number): Body {
  const name = `${vehicle?.key ?? ""} ${vehicle?.name ?? ""}`;
  if (/semi/i.test(name)) return "tractor";
  if (/bus(\b|_)/i.test(name)) return "bus";
  return emptyKg < 3500 ? "car" : "truck"; // real drives: cars and vans up to 2.6 t, trucks from 5.8 t
}

/** The side view of the vehicle and everything behind it. null when the game does not send enough. */
export function shapeOf(m: Values, vehicle: VehicleRef | null | undefined): Shape | null {
  const weight = m.vehicleWeightKg ?? m.grossWeightKg;
  if (!m.wheels?.length || weight == null) return null;
  const body = bodyOf(vehicle, weight - (m.cargoWeightKg ?? 0));
  const car = body === "car";
  const middles = axles(m.wheels).map((a) => a.reduce((sum, w) => sum + w.f, 0) / a.length);
  const nose = car ? 0.8 : 1.3;
  const at = middles.map((f) => nose + (middles[0] as number) - f);
  const vehicleLength = (at.at(-1) as number) + (car ? 0.8 : 1.1);
  const count = Math.min(m.trailerCount ?? 0, 8);
  // The first trailer of a tractor lies on its rear axles. Others are pulled by a bar.
  const saddle = Math.max(2.9, (at[1] ?? vehicleLength) - 1);
  const cabEnd = body === "tractor" ? saddle - 0.5 : Math.min(2.2, vehicleLength / 2);
  const size = car ? { length: 3, bottom: 0.65, top: 1.9 } : { length: body !== "tractor" ? 6.5 : count > 1 ? 9 : 12, bottom: 1.25, top: 3.9 };
  const trailers: Box[] = [];
  let end = vehicleLength;
  for (let i = 0; i < count; i++) {
    const x = i === 0 && body === "tractor" ? saddle : end + (car ? 0.7 : 1);
    trailers.push({ x, ...size });
    end = x + size.length;
  }
  const hold = body === "truck" ? { x: cabEnd + 0.2, length: vehicleLength - cabEnd - 0.2, bottom: 1.1, top: 3.2 } : car ? { x: vehicleLength * 0.76, length: vehicleLength * 0.22, bottom: 0.95, top: 1.4 } : null;
  return { body, length: Math.max(end, vehicleLength), height: car ? 2.1 : 4.1, vehicleLength, cabEnd, axles: at, hold, trailers };
}
