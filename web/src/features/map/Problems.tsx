import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { useApp } from "../../app/context";
import { Select } from "../../components/ui";
import { call, query } from "../../lib/api";
import { duration, num } from "../../lib/format";
import type { MapPlace } from "../../types";
import { dayRange, localDay } from "../trips/TripsPage";
import type { WorldMap } from "./worldMap";

export type ProblemKind = "brake" | "turn" | "speeding" | "hot" | "slow";
export interface ProblemPlace {
  x: number;
  y: number;
  /** Events, or seconds. */
  amount: number;
  trips: number;
}
export const problemKinds: [ProblemKind, string, string][] = [
  ["slow", "Lost time", "Driving with less than half of the speed limit. Loading, refuelling and long stops do not count."],
  ["brake", "Hard braking", "Braking with more than 0.4 g."],
  ["turn", "Sharp turns", "Turns with more than 0.4 g."],
  ["speeding", "Over the limit", "More than 5 km/h over the speed limit."],
  ["hot", "Hot engine", "Coolant of 100 °C or more, or a warning of the game."],
];

export function amountText(kind: ProblemKind, amount: number): string {
  if (kind === "brake" || kind === "turn") return amount === 1 ? "once" : `${num(amount)} times`;
  return `${duration(amount)}${kind === "slow" ? " lost" : ""}`;
}

/** The closest named place, so that a list can say where something is. */
export function nearestName(places: MapPlace[], p: { x: number; y: number }): string {
  let best = "";
  let near = 4000;
  for (const t of places) {
    if (t.kind !== "town" && t.kind !== "landmark") continue;
    const d = Math.hypot(t.x - p.x, t.y - p.y);
    if (d < near) [near, best] = [d, t.name];
  }
  return best ? `Near ${best}` : `At ${num(p.x)}, ${num(p.y)}`;
}

const periods: [string, string][] = [["7", "Last 7 days"], ["30", "Last 30 days"], ["90", "Last 90 days"]];
const listed = 8;

/** Shows on the map where drivers brake hard, get hot, drive too fast or lose time. */
export function Problems({ map, places }: { map: WorldMap | null; places: MapPlace[] | null | undefined }) {
  const { company, members, memberName } = useApp();
  const [kind, setKind] = useState<ProblemKind | "">("");
  const [days, setDays] = useState("30");
  const [driver, setDriver] = useState("");
  const range = useMemo(() => dayRange(localDay(Number(days) - 1), localDay()), [days]);
  const result = useQuery({
    queryKey: ["problems", company.id, kind, range, driver],
    enabled: !!kind,
    placeholderData: keepPreviousData,
    queryFn: async () => ({ kind, list: (await call<{ places: ProblemPlace[] }>("GET", `/map/problems${query({ company: company.id, kind, ...range, driver })}`)).places }),
  });
  const shown = kind && result.data?.kind === kind ? result.data.list : null;
  const [, , hint] = problemKinds.find(([k]) => k === kind) ?? [];
  useEffect(() => {
    if (!map) return;
    const most = shown?.[0]?.amount ?? 1;
    map.setProblems(kind && shown ? shown.map((p) => ({ x: p.x, y: p.y, size: p.amount / most, lines: [amountText(kind, p.amount), p.trips === 1 ? "on one trip" : `on ${num(p.trips)} trips`] })) : []);
    return () => map.setProblems([]);
  }, [map, shown, kind]);
  return (
    <details className="border-t border-line pt-3" open={!!kind || undefined}>
      <summary className="mb-2 font-bold">Problem places</summary>
      <div className="grid gap-3">
        <Select label="Show" value={kind} onChange={(e) => setKind(e.target.value as ProblemKind | "")} hint={hint} options={[["", "Nothing"], ...problemKinds.map(([k, label]): [string, string] => [k, label])]} />
        {kind && (
          <>
            <div className="grid grid-cols-2 gap-2">
              <Select label="Period" value={days} onChange={(e) => setDays(e.target.value)} options={periods} />
              <Select label="Driver" value={driver} onChange={(e) => setDriver(e.target.value)} options={[["", "Everybody"], ...members.map((m): [string, string] => [m.user, memberName(m.user)])]} />
            </div>
            {result.error ? <p className="text-soft">The places could not be loaded.</p> : shown && !shown.length ? <p className="text-soft">Nothing in this period.</p> : shown && (
              <ol className="grid gap-0.5">
                {shown.slice(0, listed).map((p) => (
                  <li key={`${p.x},${p.y}`}>
                    <button type="button" onClick={() => map?.fit([p], 0)} className="flex w-full items-baseline justify-between gap-3 rounded px-2 py-1.5 text-left hover:bg-sunken">
                      <span className="truncate">{nearestName(places ?? [], p)}</span>
                      <strong className="shrink-0 text-sm">{amountText(kind, p.amount)}</strong>
                    </button>
                  </li>
                ))}
              </ol>
            )}
            <p className="text-sm text-soft">Finished trips with a visible position are counted.</p>
          </>
        )}
      </div>
    </details>
  );
}
