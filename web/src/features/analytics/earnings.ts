import { useQuery } from "@tanstack/react-query";
import { call, query } from "../../lib/api";
import type { Position } from "../../types";

/** What one transport brought, from the balance of the drivers. */
export interface Earning {
  fromId: string;
  fromName: string;
  toId: string;
  toName: string;
  cargo: string;
  cargoName: string;
  deliveries: number;
  kg: number;
  /** Deliveries at which a balance rose. Only they count for the averages. */
  paidTimes: number;
  paid: number;
  paidKg: number;
  seconds: number;
  to: Position | null;
}
export function useEarnings(company: string, from: string, to: string, enabled = true) {
  return useQuery({ queryKey: ["earnings", company, from, to], enabled, staleTime: 60_000, queryFn: async () => (await call<{ transports: Earning[] }>("GET", `/earnings${query({ company, from, to })}`)).transports });
}
export const average = (e: Earning) => (e.paidTimes ? e.paid / e.paidTimes : null);
/** For the time from loading to unloading. The way back is not in it. */
export const perHour = (e: Earning) => (e.paidTimes && e.seconds >= 60 ? (e.paid / e.seconds) * 3600 : null);
