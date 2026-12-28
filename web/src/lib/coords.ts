import type { Affine } from "../types";

/**
 * The only place that converts between game metres and Leaflet.
 *
 * The game uses a left-handed system with Z up: seen from above, Y points to the right of
 * X. Drawing X to the right and Y downwards keeps that orientation, so the map is never
 * mirrored. Whether "up" matches north on the in-game map is not verified.
 * With CRS.Simple, Leaflet expects [latitude, longitude] with latitude growing upwards.
 */
export function toLatLng(x: number, y: number): [number, number] {
  return [-y, x];
}

export function fromLatLng(p: { lat: number; lng: number }): { x: number; y: number } {
  return { x: p.lng, y: -p.lat };
}

export function applyAffine(t: Affine, px: number, py: number): { x: number; y: number } {
  return { x: t.a * px + t.b * py + t.c, y: t.d * px + t.e * py + t.f };
}

/** Smallest box around the points, as two corners. Empty without points. */
export function corners(points: Iterable<{ x: number; y: number }>): { x: number; y: number }[] {
  let [x1, y1, x2, y2] = [Infinity, Infinity, -Infinity, -Infinity];
  for (const p of points) {
    x1 = Math.min(x1, p.x);
    y1 = Math.min(y1, p.y);
    x2 = Math.max(x2, p.x);
    y2 = Math.max(y2, p.y);
  }
  return x1 <= x2 ? [{ x: x1, y: y1 }, { x: x2, y: y2 }] : [];
}

/**
 * What the map shows first. The game world is large and its origin is an arbitrary place,
 * so the view must come from real content: everything if it fits into a few kilometres,
 * otherwise the vehicles, and the known area only when there is no vehicle.
 */
export function firstView(vehicles: { x: number; y: number }[], known: { x: number; y: number }[], nearMetres = 6000): { x: number; y: number }[] {
  const all = corners([...vehicles, ...known]);
  const [a, b] = all;
  if (!a || !b) return [];
  if (Math.max(b.x - a.x, b.y - a.y) <= nearMetres) return all;
  return vehicles.length ? corners(vehicles) : corners(known);
}

export interface Pixel {
  x: number;
  y: number;
}

/** CSS matrix that maps an image of w × h pixels onto the screen positions of its corners. */
export function imageMatrix(w: number, h: number, topLeft: Pixel, topRight: Pixel, bottomLeft: Pixel): string {
  const m = [(topRight.x - topLeft.x) / w, (topRight.y - topLeft.y) / w, (bottomLeft.x - topLeft.x) / h, (bottomLeft.y - topLeft.y) / h, topLeft.x, topLeft.y];
  return `matrix(${m.join(",")})`;
}

/** Screen angle of a heading that is measured from world +X towards +Y. 0 points right, clockwise. */
export function headingToCss(deg: number): number {
  return deg;
}
