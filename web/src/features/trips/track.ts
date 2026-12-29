import type { TrackPoint } from "../../types";

/** Splits a track at every gap, so that unknown stretches are not drawn. */
export function segments(points: TrackPoint[]): { x: number; y: number }[][] {
  const out: { x: number; y: number }[][] = [];
  let part: { x: number; y: number }[] = [];
  for (const p of points) {
    if ((p.break || !p.position) && part.length) {
      out.push(part);
      part = [];
    }
    if (p.position && part.length) for (const [x, y] of p.via ?? []) part.push({ x, y });
    if (p.position) part.push({ x: p.position.x, y: p.position.y });
  }
  if (part.length) out.push(part);
  return out.filter((s) => s.length > 1);
}

export const methodText = {
  position: "Measured from positions",
  odometer: "Measured by the odometer",
  speed_estimate: "Estimated from the speed",
  "": "Unknown",
};
