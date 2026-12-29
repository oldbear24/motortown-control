import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { MapImage } from "../features/map/worldMap";
import type { Affine, LiveState, Metrics, Position, TrackPoint, Trip, VehicleRef } from "../types";

/** Talks to the program behind the window. */
export async function local<T = void>(method: "GET" | "POST", path: string, body?: unknown): Promise<T> {
  const res = await fetch(`/local${path}`, { method, headers: { "X-Fleet-App": "1", ...(body !== undefined && { "Content-Type": "application/json" }) }, body: body === undefined ? undefined : JSON.stringify(body) });
  const answer = (await res.json().catch(() => null)) as (T & { message?: string }) | null;
  if (!res.ok) throw new Error(answer?.message ?? "The app did not answer.");
  return answer as T;
}

export interface AppStatus {
  version: string;
  demo: boolean;
  listenAddress: string;
  connection: "local" | "connecting" | "online" | "offline" | "unauthorized" | "outdated";
  lastError: string;
  company: string;
  server: string;
  gameState: "no_data" | "invalid" | "receiving" | "interrupted";
  detectedFormat: string;
  packets: number;
  queuedSamples: number;
  droppedSamples: number;
  storeBytes: number;
  sharePosition: boolean | null;
}
export interface UpdateState {
  enabled: boolean;
  phase: "" | "loading" | "ready" | "failed";
  version: string;
  problem: string;
  driving: boolean;
}
export interface AppState {
  update: UpdateState;
  status: AppStatus;
  connected: boolean;
  lastServer: string;
  unsentTrips: number;
  waitingForBrowser: boolean;
  connectProblem: string;
  settings: { port: string; shareMoney: boolean; autoUpdate: boolean; autostart: boolean; autostartAvailable: boolean };
}
export type LiveSample = Metrics & { vehicleRef: VehicleRef | null; position: Position | null; capturedAt: string };
export type LocalTrip = Pick<Trip, "id" | "startedAt" | "endedAt" | "durationS" | "movingS" | "distanceM" | "distanceMethod" | "maxSpeedKmh" | "avgMovingSpeedKmh" | "fuelUsedL" | "energyUsedKwh" | "vehicleRef" | "quality" | "condition"> & { active: boolean; synced: boolean };
export interface TeamMember {
  id: string;
  name: string;
  own: boolean;
  vehicle: string;
  status: LiveState["status"];
  observedAt: string;
  position: Position | null;
  positionWithheld: boolean;
  metrics: Metrics;
}
export interface Team {
  serverTime: string;
  company: string;
  members: TeamMember[];
}

export const useAppState = () => useQuery({ queryKey: ["state"], refetchInterval: 1000, queryFn: () => local<AppState>("GET", "/state") });
export const useLive = () => useQuery({ queryKey: ["live"], refetchInterval: 200, structuralSharing: false, queryFn: () => local<{ sample: LiveSample | null; ageMs: number }>("GET", "/live") });
export const useHistory = () => useQuery({ queryKey: ["history"], refetchInterval: 5000, queryFn: async () => (await local<{ points: { at: string; sample: LiveSample }[] }>("GET", "/history?minutes=10")).points.map((p) => ({ at: p.at, metrics: p.sample, position: p.sample.position, break: false })) });
export const useTrips = () => useQuery({ queryKey: ["trips"], refetchInterval: 5000, queryFn: () => local<LocalTrip[]>("GET", "/trips") });
export const useTrack = (id: string, version: string) => useQuery({ queryKey: ["track", id, version], placeholderData: (old) => old, queryFn: () => local<TrackPoint[]>("GET", `/trips/${encodeURIComponent(id)}/track`) });
export const useTeam = (connected: boolean) => useQuery({ queryKey: ["team"], enabled: connected, refetchInterval: 2000, retry: false, queryFn: () => local<Team | null>("GET", "/team") });

/** The organization's map images. The app keeps a copy, so they are there without a connection too. */
export function useMaps() {
  return useQuery({
    queryKey: ["maps"],
    refetchInterval: 15_000,
    queryFn: async () => (await local<{ id: string; file: string; width: number; height: number; transform: Affine; attribution: string }[]>("GET", "/maps")).map((m): MapImage => ({ url: `/local/maps/${m.id}?${m.file}`, width: m.width, height: m.height, transform: m.transform, attribution: m.attribution })),
  });
}

interface Roads {
  cursor: number;
  lines: number[];
}
/** Loads driven roads step by step. The same endpoint form exists for this PC and the team. */
export function useRoads(path: "/roads" | "/team/roads", enabled = true) {
  const client = useQueryClient();
  return useQuery({
    queryKey: ["roads", path],
    enabled,
    refetchInterval: path === "/roads" ? 5000 : 15_000,
    structuralSharing: false,
    retry: false,
    queryFn: async () => {
      const old = client.getQueryData<Roads>(["roads", path]) ?? { cursor: 0, lines: [] };
      let { cursor } = old;
      const added: number[][] = [];
      for (let more = true; more; ) {
        const page = await local<(Roads & { more?: boolean }) | null>("GET", `${path}?after=${cursor}`);
        if (!page) break;
        cursor = page.cursor;
        more = page.more === true;
        if (page.lines.length) added.push(page.lines);
      }
      return added.length ? { cursor, lines: old.lines.concat(...added) } : old;
    },
  });
}
