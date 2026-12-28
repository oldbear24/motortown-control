import type { Agent, LiveState } from "../types";
import { parseTime } from "./format";

export type Freshness = "live" | "stale" | "lost" | "ended";
export interface Thresholds {
  staleSeconds: number;
  lostSeconds: number;
  agentOfflineSeconds: number;
}
export const defaultThresholds: Thresholds = { staleSeconds: 5, lostSeconds: 15, agentOfflineSeconds: 45 };

export function ageSeconds(state: Pick<LiveState, "observedAt">, now: number): number {
  return Math.max(0, (now - parseTime(state.observedAt)) / 1000);
}

/** Decides whether an observation may be presented as current. */
export function freshness(state: Pick<LiveState, "observedAt" | "status">, now: number, t: Thresholds): Freshness {
  if (state.status === "ended") return "ended";
  const seconds = ageSeconds(state, now);
  if (!(seconds > t.staleSeconds)) return "live";
  return seconds > t.lostSeconds ? "lost" : "stale";
}

export function describe(state: Pick<LiveState, "observedAt" | "status">, now: number, t: Thresholds): string {
  switch (freshness(state, now, t)) {
    case "live":
      return { driving: "Driving", stopped: "Stopped", paused: "Game paused", ended: "" }[state.status];
    case "stale":
      return "Signal delayed";
    default:
      return "Not driving now";
  }
}

/** The agent's own connection, independent of whether the game is running. */
export function agentOnline(agent: Pick<Agent, "lastSeen" | "revokedAt">, now: number, t: Thresholds): boolean {
  return !agent.revokedAt && !!agent.lastSeen && (now - parseTime(agent.lastSeen)) / 1000 <= t.agentOfflineSeconds;
}
