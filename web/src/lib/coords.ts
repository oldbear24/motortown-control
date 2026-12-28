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
