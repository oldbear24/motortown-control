import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { call, query } from "../../lib/api";
import { num } from "../../lib/format";

export type Measure = "delivered" | "distance" | "jobs" | "deliveries" | "earned";
export interface Goal {
  id: string;
  name: string;
  measure: Measure;
  target: number;
  period: "week" | "month";
  repeat: boolean;
  createdBy: string;
  /** The current week or month, in the time zone of the organization. */
  from: string;
  to: string;
  value: number;
  drivers: { driver: string; value: number }[];
}
export interface Badge {
  key: string;
  name: string;
  steps: { target: number; text: string }[];
  /** What every member has reached. */
  values: Record<string, number> | null;
}

export const measureNames: [Measure, string][] = [["delivered", "Delivered cargo"], ["distance", "Driven distance"], ["jobs", "Finished jobs"], ["deliveries", "Deliveries"], ["earned", "Earned money"]];

export function amount(measure: Measure, v: number, currency: string): string {
  const text = num(v, Number.isInteger(v) || v >= 100 ? 0 : 1) ?? "";
  if (measure === "delivered") return `${text} t`;
  if (measure === "distance") return `${text} km`;
  if (measure === "earned") return `${text} ${currency}`.trim();
  const [one, many] = measure === "jobs" ? ["job", "jobs"] : ["delivery", "deliveries"];
  return `${text} ${v === 1 ? one : many}`;
}
export const goalTitle = (g: Pick<Goal, "name" | "measure" | "target">, currency: string) => g.name || `${amount(g.measure, g.target, currency)}${g.measure === "delivered" ? " delivered" : g.measure === "distance" ? " driven" : g.measure === "earned" ? " earned" : ""}`;

const dayMs = 86_400_000;
/** What a goal needs now: reached, missed, or how much is left for how long. */
export function goalState(g: Goal, now: number, currency: string): { tone: "good" | "bad" | "idle"; text: string } {
  if (g.value >= g.target) return { tone: "good", text: "Reached" };
  const left = Date.parse(g.to) - now;
  if (left <= 0) return { tone: "bad", text: "Not reached" };
  const days = Math.floor(left / dayMs);
  const time = days >= 1 ? `${days} ${days === 1 ? "day" : "days"} left` : `${Math.max(1, Math.round(left / 3_600_000))} h left`;
  return { tone: "idle", text: `${amount(g.measure, Math.round((g.target - g.value) * 100) / 100, currency)} to go, ${time}` };
}

export const levelOf = (b: Badge, member: string) => b.steps.filter((s) => (b.values?.[member] ?? 0) >= s.target).length;

export const useGoals = (company: string) => useQuery({ queryKey: ["goals", company], refetchInterval: 60_000, placeholderData: keepPreviousData, queryFn: async () => (await call<{ goals: Goal[] }>("GET", `/goals${query({ company })}`)).goals });
export const useBadges = (company: string) => useQuery({ queryKey: ["badges", company], refetchInterval: 60_000, queryFn: async () => (await call<{ badges: Badge[] }>("GET", `/badges${query({ company })}`)).badges });
