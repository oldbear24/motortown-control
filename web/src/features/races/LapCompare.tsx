import { useQueries } from "@tanstack/react-query";
import { useEffect, useMemo } from "react";
import { LinesChart } from "../../components/charts";
import { Table } from "../../components/ui";
import { call } from "../../lib/api";
import { distance, lapTime, num } from "../../lib/format";
import { type Trace, compareLaps, gainParts, sectors } from "./trace";

export interface LapRef {
  id: string;
  name: string;
  seconds: number;
}
export type Gains = { points: { x: number; y: number }[]; gain: number }[];

const metres = { tick: (m: number) => distance(m), full: (m: number) => distance(m), head: "Distance" };
const parts = 8;
const signed = (s: number) => `${s < 0 ? "−" : "+"}${num(Math.abs(s), 2)} s`;

/** Where one lap was faster or slower than another. */
export function LapCompare({ a, b, onGains }: { a: LapRef; b: LapRef; onGains: (parts: Gains | null) => void }) {
  const [one, two] = useQueries({
    queries: [a.id, b.id].map((id) => ({ queryKey: ["lap-trace", id], staleTime: Number.POSITIVE_INFINITY, queryFn: async () => (await call<{ trace: Trace }>("GET", `/laps/${id}/trace`)).trace })),
  });
  const [ta, tb] = [one?.data, two?.data];
  const common = useMemo(() => (ta && tb ? compareLaps(ta, tb) : null), [ta, tb]);
  const list = useMemo(() => (common ? sectors(common, parts) : []), [common]);
  useEffect(() => {
    onGains(ta && common ? gainParts(ta, common, list) : ta?.length ? [{ points: ta.map(([, x, y]) => ({ x, y })), gain: 0 }] : null);
    return () => onGains(null);
  }, [onGains, ta, common, list]);
  if (one?.error || two?.error) return <p className="text-soft">The driven way of these laps could not be loaded.</p>;
  if (!ta || !tb) return <p role="status" className="text-soft">Loading…</p>;
  if (!ta.length || !tb.length) return <p className="text-soft">The driven way of an older time was not stored, so there is nothing to compare.</p>;
  if (!common) return <p className="text-soft">These laps have no way in common.</p>;
  const step = Math.ceil(common.rows.length / 600);
  const rows = common.rows.filter((_, i) => i % step === 0);
  const best = list.reduce((x, s) => (s.gain > x.gain ? s : x), list[0] as (typeof list)[0]);
  const worst = list.reduce((x, s) => (s.gain < x.gain ? s : x), list[0] as (typeof list)[0]);
  const where = (s: typeof best) => `between ${distance(s.fromM)} and ${distance(s.toM)}`;
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-5">
      <p>
        <strong>{a.name}: {lapTime(a.seconds)}</strong>, {a.seconds === b.seconds ? "the same as" : `${num(Math.abs(a.seconds - b.seconds), 2)} s ${a.seconds < b.seconds ? "faster than" : "slower than"}`} {b.name}: {lapTime(b.seconds)}.
        {best.gain > 0.005 && ` Won most ${where(best)} (${signed(best.gain)}).`}
        {worst.gain < -0.005 && ` Lost most ${where(worst)} (${signed(worst.gain)}).`}
      </p>
      <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
        <LinesChart title="Speed" unit="km/h" axis={metres} series={[{ name: a.name, points: rows.map((r) => ({ at: r.m, value: r.a })) }, { name: b.name, points: rows.map((r) => ({ at: r.m, value: r.b })) }]} />
        <LinesChart title={`Lead of ${a.name}`} unit="s" decimals={2} axis={metres} series={[{ name: "Lead", points: rows.map((r) => ({ at: r.m, value: r.lead })) }]} />
      </div>
      <details>
        <summary className="font-bold">Every part of the lap</summary>
        <Table caption="Every part of the lap" head={["Part", "From", "To", `${a.name} against ${b.name}`]}>
          {list.map((s, i) => <tr key={s.fromM}><td>{i + 1}</td><td>{distance(s.fromM)}</td><td>{distance(s.toM)}</td><td className="font-bold">{Math.abs(s.gain) < 0.005 ? "0.00 s" : `${signed(s.gain)} ${s.gain > 0 ? "won" : "lost"}`}</td></tr>)}
        </Table>
      </details>
    </div>
  );
}

/** Says what the colours on the map mean. */
export function GainLegend({ name }: { name: string }) {
  return (
    <ul className="flex flex-wrap gap-x-5 text-sm">
      {([["var(--series-1)", "won time"], ["var(--series-2)", "lost time"]] as const).map(([color, text]) => (
        <li key={text} className="flex items-center gap-2"><span aria-hidden className="h-1.5 w-6 rounded" style={{ background: color }} />{name} {text}</li>
      ))}
    </ul>
  );
}
