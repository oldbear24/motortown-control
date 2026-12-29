import { num } from "../../lib/format";
import type { Order } from "../../types";

export type JobLike = Pick<Order, "cargoName" | "amount" | "fromName" | "toName" | "targetKg" | "deliveredKg" | "deliveries" | "loadedAt">;

export const jobText = (o: Pick<JobLike, "cargoName" | "amount" | "fromName" | "toName">) => `${o.amount ? `${num(o.amount)} × ` : ""}${o.cargoName}, ${o.fromName} to ${o.toName}`;

/** Weights of single pieces vary in the game, so the target is only about right. */
export function progress(o: JobLike): string {
  if (o.deliveries > 0) return o.targetKg ? `${num(o.deliveredKg / 1000, 1)} of about ${num(o.targetKg / 1000, 1)} t delivered` : `${num(o.deliveredKg / 1000, 1)} t delivered`;
  return o.loadedAt ? "Loaded, on the way" : "Not loaded yet";
}
