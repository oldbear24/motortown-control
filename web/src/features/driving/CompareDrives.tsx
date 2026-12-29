import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { LinesChart } from "../../components/charts";
import { Panel, Select } from "../../components/ui";
import { distance, duration, num } from "../../lib/format";
import { type Dot, type Recorded, compare, dots, placeAt } from "./replay";

export interface OtherDrives {
  options: [id: string, label: string][];
  load: (id: string) => Promise<Recorded[]>;
}
/** The place of the other drive at a moment of this one. */
export type Rival = (t: number) => { x: number; y: number } | null;

const metres = { tick: (m: number) => distance(m), full: (m: number) => distance(m), head: "Distance" };
const seconds = (s: number) => (s < 60 ? `${num(s, 1)} s` : duration(s));

/** Two drives on the same road: where time was won and lost. */
export function CompareDrives({ own, others, onRival }: { own: Dot[]; others: OtherDrives; onRival: (rival: Rival | null) => void }) {
  const [id, setId] = useState("");
  const other = useQuery({ queryKey: ["compare", id], enabled: !!id, staleTime: 60_000, queryFn: async () => dots(await others.load(id)) });
  const common = useMemo(() => (id && other.data ? compare(own, other.data) : null), [own, other.data, id]);
  useEffect(() => {
    const list = other.data;
    onRival(common && list ? (t) => placeAt(list, common.fromB + (t - common.fromA)) : null);
    return () => onRival(null);
  }, [common, other.data, onRival]);
  if (!others.options.length) return null;
  const name = others.options.find(([v]) => v === id)?.[1] ?? "";
  const gain = common ? common.secondsB - common.secondsA : 0;
  // The charts do not get better with more points.
  const step = common ? Math.ceil(common.rows.length / 600) : 1;
  const rows = common?.rows.filter((_, i) => i % step === 0) ?? [];
  return (
    <Panel title="Compare with another drive">
      <div className="grid grid-cols-[minmax(0,1fr)] gap-5">
        <div className="max-w-md">
          <Select label="Other drive" value={id} onChange={(e) => setId(e.target.value)} options={[["", "Choose a drive"], ...others.options]} />
        </div>
        {id && other.isPending && <p role="status" className="text-soft">Loading…</p>}
        {other.error && <p className="text-soft">The track of this drive could not be loaded.</p>}
        {id && other.data && !common && <p className="text-soft">These two drives have no road of at least 500 m in common, in the same direction.</p>}
        {common && (
          <>
            <p>
              <strong>{Math.abs(gain) < 0.05 ? "Both drives took the same time" : `This drive was ${seconds(Math.abs(gain))} ${gain > 0 ? "faster" : "slower"}`}</strong> on {distance(common.lengthM)} of the same road: {seconds(common.secondsA)} and {seconds(common.secondsB)}. The other vehicle is the green dot on the map.
            </p>
            <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
              <LinesChart title="Speed" unit="km/h" axis={metres} series={[{ name: "This drive", points: rows.map((r) => ({ at: r.m, value: r.a })) }, { name, points: rows.map((r) => ({ at: r.m, value: r.b })) }]} />
              <LinesChart title="Lead of this drive" unit="s" decimals={1} axis={metres} series={[{ name: "Lead", points: rows.map((r) => ({ at: r.m, value: r.lead })) }]} />
            </div>
          </>
        )}
      </div>
    </Panel>
  );
}
