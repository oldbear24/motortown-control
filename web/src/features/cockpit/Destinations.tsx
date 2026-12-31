import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { cx } from "../../components/ui";
import { distance } from "../../lib/format";
import type { MapPlace, MapPoint } from "../../types";
import { kindOf, placeKinds } from "../map/places";
import type { Economy } from "../production/economy";
import type { Measure, XY } from "./guide";

/** Everything that has a name: of the imported world, and entered by the organization itself. */
export function namedPlaces(economy: Economy | null, points: Pick<MapPoint, "type" | "label" | "x" | "y">[] | undefined): MapPlace[] {
  return [
    ...(economy?.places ?? []),
    ...[...(economy?.sites.values() ?? [])].map((s) => ({ kind: "site", name: s.name, x: s.x, y: s.y })),
    ...(points ?? []).map((p) => ({ kind: p.type, name: p.label, x: p.x, y: p.y })),
  ];
}

const plain = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const away = (from: XY, p: XY) => Math.hypot(p.x - from.x, p.y - from.y);

/** Places with all the words in their name or kind, the nearest first. */
export function findPlaces(places: MapPlace[], text: string, kind: string, from: XY | null): MapPlace[] {
  const words = plain(text).split(/\s+/).filter(Boolean);
  return places
    .filter((p) => {
      if (kind && p.kind !== kind) return false;
      const name = plain(`${p.name} ${kindOf(p.kind).label}`);
      return words.every((w) => name.includes(w));
    })
    .sort((a, b) => (from ? away(from, a) - away(from, b) : a.name.localeCompare(b.name)));
}

const listed = 8;

/** Chooses where to go: by name, or the nearest place of a kind. */
export function Destinations({ places, me, measure, onChoose }: { places: MapPlace[]; me: XY | null; measure: Measure | undefined; onChoose: (p: MapPlace) => void }) {
  const [text, setText] = useState("");
  const [kind, setKind] = useState("");
  // The list must not move under a finger, so distances count from where it was opened.
  const [from] = useState(me);
  const kinds = useMemo(() => {
    const order = Object.keys(placeKinds);
    const rank = (k: string) => (order.indexOf(k) + order.length + 1) % (order.length + 1);
    return [...new Set(places.map((p) => p.kind))].sort((a, b) => rank(a) - rank(b));
  }, [places]);
  const all = useMemo(() => findPlaces(places, text, kind, from), [places, text, kind, from]);
  const found = all.slice(0, listed);
  const roads = useQuery({
    queryKey: ["destinations", from, found.map((p) => [p.x, p.y])],
    enabled: !!measure && !!from && found.length > 0,
    staleTime: Number.POSITIVE_INFINITY,
    retry: false,
    queryFn: async () => (measure && from ? (await measure(found.map((p) => [from.x, from.y, p.x, p.y]))).distances : []),
  });
  if (!places.length)
    return <p className="rounded-lg bg-[#16202a] p-[3vmin] text-[3.4vmin] text-[#a5b3bd]">No places are known yet. Import a world file, or add places of your own under Routes. You can also tap the map here and choose “Drive here”.</p>;
  return (
    <section aria-label="Destination" className="grid gap-[1.5vmin]">
      <input type="search" aria-label="Search places" placeholder="Where to?" value={text} onChange={(e) => setText(e.target.value)} className="min-h-12 w-full rounded-md border border-[#33424f] bg-[#16202a] px-4 text-[max(16px,3.6vmin)]" />
      <div role="group" aria-label="Kind of place" className="flex gap-2 overflow-x-auto pb-1">
        {["", ...kinds].map((k) => (
          <button key={k} type="button" aria-pressed={kind === k} onClick={() => setKind(k)} className={cx("min-h-11 shrink-0 rounded-md border border-[#33424f] px-4 text-[max(14px,2.8vmin)]", kind === k && "bg-[#eef2f0] font-bold text-[#17232d]")}>{k ? kindOf(k).label : "All"}</button>
        ))}
      </div>
      {found.length ? (
        <ul className="grid max-h-[52vmin] gap-[1vmin] overflow-y-auto">
          {found.map((p, i) => {
            const road = roads.data?.[i];
            return (
              <li key={`${p.kind} ${p.name} ${p.x} ${p.y}`}>
                <button type="button" onClick={() => onChoose(p)} className="flex min-h-12 w-full items-center justify-between gap-[3vmin] rounded-lg bg-[#16202a] px-[2.5vmin] py-[1vmin] text-left hover:bg-[#1f2d39]">
                  <span className="min-w-0">
                    <span className="block truncate text-[max(16px,3.8vmin)] leading-tight font-bold">{p.name}</span>
                    <span className="block truncate text-[max(13px,2.6vmin)] text-[#a5b3bd]">{[kindOf(p.kind).label, p.note].filter(Boolean).join(", ")}</span>
                  </span>
                  {from && (
                    <span className="shrink-0 text-right leading-tight">
                      <span className="block text-[max(16px,3.8vmin)] font-bold">{distance(road?.m ?? away(from, p))}</span>
                      <span className="text-[max(13px,2.6vmin)] text-[#a5b3bd]">{road?.road ? "by road" : "straight"}</span>
                    </span>
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      ) : <p className="p-[2vmin] text-[3.4vmin] text-[#a5b3bd]">No place has this name.</p>}
      {all.length > listed && <p className="text-[max(13px,2.6vmin)] text-[#a5b3bd]">{from ? `The nearest ${listed}` : `The first ${listed}`} of {all.length}. Search to see others.</p>}
    </section>
  );
}
