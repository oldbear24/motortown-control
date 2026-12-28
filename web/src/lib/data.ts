import { useQuery, useQueryClient } from "@tanstack/react-query";
import type { RecordSubscription } from "pocketbase";
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import type { Capabilities } from "../types";
import { call, pb, query } from "./api";
import { defaultThresholds } from "./freshness";

interface Row {
  id: string;
}

/** Applies one realtime event to a cached list without disturbing its order. */
export function applyEvent<T extends Row>(list: T[] | undefined, event: { action: string; record: T }): T[] | undefined {
  if (!list) return list;
  const index = list.findIndex((r) => r.id === event.record.id);
  if (event.action === "delete") return index < 0 ? list : list.filter((_, i) => i !== index);
  if (index < 0) return [...list, event.record];
  const next = list.slice();
  next[index] = event.record;
  return next;
}

/**
 * Loads all records of a company and keeps them current through PocketBase realtime. The
 * server evaluates the access rules for every event; the filter only reduces traffic.
 */
export function useCollection<T extends Row>(name: string, company: string, options: { sort?: string; expand?: string; live?: boolean; filter?: string } = {}) {
  const { sort = "created", expand, live = true, filter } = options;
  const client = useQueryClient();
  const key = useMemo(() => ["collection", name, company, filter ?? "", sort], [name, company, filter, sort]);
  const result = useQuery({
    queryKey: key,
    enabled: !!company,
    queryFn: () => pb.collection(name).getFullList<T>({ filter: pb.filter("company = {:c}", { c: company }) + (filter ? ` && ${filter}` : ""), sort, expand }),
  });
  useEffect(() => {
    if (!live || !company) return;
    let cancelled = false;
    const stops: (() => void)[] = [];
    const keep = (stop: () => void) => (cancelled ? stop() : void stops.push(stop));
    const onEvent = (event: RecordSubscription<T>) => {
      // Filtered or expanded lists cannot be patched safely, so they are loaded again.
      if (filter || expand) void client.invalidateQueries({ queryKey: key });
      else client.setQueryData<T[]>(key, (old) => applyEvent(old, event));
    };
    pb.collection(name).subscribe<T>("*", onEvent, { filter: pb.filter("company = {:c}", { c: company }) }).then(keep, () => undefined);
    // Events sent while the connection was down are lost, so reload after a reconnect.
    let first = true;
    pb.realtime.subscribe("PB_CONNECT", () => {
      if (!first) void client.invalidateQueries({ queryKey: key });
      first = false;
    }).then(keep, () => undefined);
    return () => {
      cancelled = true;
      for (const stop of stops) stop();
    };
  }, [name, company, live, client, key, filter, expand]);
  return result;
}

let offset = 0; // server clock minus browser clock

export function useCapabilities(company: string) {
  return useQuery({
    queryKey: ["capabilities", company],
    enabled: !!company,
    refetchInterval: 60_000,
    queryFn: async () => {
      const sent = Date.now();
      const c = await call<Capabilities>("GET", `/capabilities${query({ company })}`);
      offset = Date.parse(c.serverTime) - (sent + Date.now()) / 2;
      return c;
    },
  });
}

export function useThresholds(company: string) {
  return useCapabilities(company).data?.thresholds ?? defaultThresholds;
}

/** The server's current time, updated every second. Ages stay right even if this device's clock is wrong. */
export function useNow(): number {
  const [now, setNow] = useState(() => Date.now() + offset);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now() + offset), 1000);
    return () => clearInterval(id);
  }, []);
  return now;
}

export function useUser() {
  // The name is part of the snapshot: it can change while the token stays the same.
  useSyncExternalStore(
    (notify) => pb.authStore.onChange(notify),
    () => `${pb.authStore.token}\n${pb.authStore.record?.name ?? ""}`,
  );
  return pb.authStore.isValid && pb.authStore.record ? { id: pb.authStore.record.id, name: String(pb.authStore.record.name ?? ""), email: String(pb.authStore.record.email ?? "") } : null;
}
