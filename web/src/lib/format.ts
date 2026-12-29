/** Shown wherever a value is unknown. It is never replaced by zero. */
export const UNAVAILABLE = "Not available";

export function num(value: number | null | undefined, decimals = 0): string | null {
  if (value === null || value === undefined || !Number.isFinite(value)) return null;
  const text = value.toLocaleString("en-GB", { minimumFractionDigits: decimals, maximumFractionDigits: decimals });
  return /[1-9]/.test(text) ? text : text.replace("-", ""); // no "-0.0"
}

export function withUnit(value: number | null | undefined, unit: string, decimals = 0): string {
  const text = num(value, decimals);
  return text === null ? UNAVAILABLE : `${text} ${unit}`;
}

export function distance(metres: number | null | undefined): string {
  if (metres === null || metres === undefined) return UNAVAILABLE;
  return metres < 1000 ? withUnit(metres, "m") : withUnit(metres / 1000, "km", 1);
}

export function duration(seconds: number | null | undefined): string {
  if (seconds === null || seconds === undefined) return UNAVAILABLE;
  const s = Math.round(seconds);
  if (s < 60) return `${s} s`;
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  return h > 0 ? `${h} h ${m} min` : `${m} min ${s % 60} s`;
}

/** Estimated times in whole minutes: seconds would look exact. */
export function minutes(seconds: number): string {
  const m = Math.round(seconds / 60);
  if (m < 1) return "less than a minute";
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h${m % 60 ? ` ${m % 60} min` : ""}`;
}

export function age(seconds: number): string {
  if (seconds < 1.5) return "just now";
  if (seconds < 60) return `${Math.round(seconds)} s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
  if (seconds < 86_400) return `${Math.floor(seconds / 3600)} h ago`;
  return `${Math.floor(seconds / 86_400)} d ago`;
}

export function gear(value: number | null | undefined): string {
  if (value === null || value === undefined) return UNAVAILABLE;
  if (value === 0) return "N";
  return value < 0 ? `R${value < -1 ? -value : ""}` : String(value);
}

/** 13.5 becomes 13:30. */
export function clock(hours: number | null | undefined): string | null {
  if (hours === null || hours === undefined) return null;
  const minutes = Math.round(hours * 60) % 1440;
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}

export function lapTime(seconds: number | null | undefined): string | null {
  if (seconds === null || seconds === undefined) return null;
  return `${Math.floor(seconds / 60)}:${(seconds % 60).toFixed(2).padStart(5, "0")}`;
}

/** Words of the game's protocol, such as "bus_stop". */
export function words(value: string | undefined): string | null {
  return value ? value.charAt(0).toUpperCase() + value.slice(1).replaceAll("_", " ") : null;
}

export function dateTime(iso: string, timeZone?: string): string {
  if (!iso) return "Never";
  const options: Intl.DateTimeFormatOptions = { dateStyle: "medium", timeStyle: "short" };
  try {
    return new Intl.DateTimeFormat("en-GB", { ...options, timeZone: timeZone || undefined }).format(new Date(iso));
  } catch {
    return new Intl.DateTimeFormat("en-GB", options).format(new Date(iso));
  }
}

/** PocketBase stores "2026-12-28 15:00:00.000Z"; Safari needs the T. */
export function parseTime(value: string): number {
  return value ? Date.parse(value.replace(" ", "T")) : Number.NaN;
}
