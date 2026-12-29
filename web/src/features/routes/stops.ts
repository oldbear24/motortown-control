import type { Stop } from "../../types";

export function move<T>(list: T[], from: number, to: number): T[] {
  if (to < 0 || to >= list.length) return list;
  const next = list.slice();
  const [item] = next.splice(from, 1);
  if (item !== undefined) next.splice(to, 0, item);
  return next;
}

/** Plain text for configuring the route in the game by hand. */
export function stopList(name: string, stops: Stop[], loop: boolean, cargo: (id: string) => string = (id) => id): string {
  const lines = stops.map((s, i) => {
    const wait = s.dwellSeconds > 0 ? `, wait ${s.dwellSeconds} s` : "";
    const what = s.cargo && (s.action === "load" || s.action === "unload") ? `${s.action === "load" ? ": load" : ": unload"} ${s.amount ? `${s.amount} × ` : ""}${cargo(s.cargo)}` : "";
    return `${i + 1}. ${s.label || "Unnamed stop"}${what} (X ${Math.round(s.x)} m, Y ${Math.round(s.y)} m${wait})`;
  });
  return [name || "Route", ...lines, loop ? "Then back to stop 1." : ""].filter(Boolean).join("\n");
}

export function parseOptional(text: string): number | null {
  const v = Number(text.trim().replace(",", "."));
  return text.trim() === "" || !Number.isFinite(v) ? null : v;
}
