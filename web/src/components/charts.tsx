import { type ReactNode, useId, useState } from "react";
import { Bar, BarChart, CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { num } from "../lib/format";
import { Button, Table } from "./ui";

const axis = { stroke: "var(--ink-soft)", fontSize: 12, tickLine: false, axisLine: false } as const;
const tooltip = {
  contentStyle: { background: "var(--surface)", border: "1px solid var(--line)", borderRadius: 6, color: "var(--ink)" },
  labelStyle: { color: "var(--ink-soft)" },
  itemStyle: { color: "var(--ink)" },
} as const;

export interface TimePoint {
  at: number;
  value: number | null;
}

function Frame({ title, unit, empty, chart, table, legend }: { title: string; unit: string; empty: boolean; chart: ReactNode; table: ReactNode; legend?: [name: string, color: string][] }) {
  const [asTable, setAsTable] = useState(false);
  const id = useId();
  return (
    <figure aria-labelledby={id} className="min-w-0">
      <figcaption className="mb-1 flex items-center justify-between gap-2">
        <span id={id} className="font-semibold">
          {title} <span className="font-normal text-soft">{unit}</span>
        </span>
        {!empty && (
          <Button tone="quiet" className="min-h-8 px-1 text-sm" onClick={() => setAsTable(!asTable)}>
            {asTable ? "Show chart" : "Show table"}
          </Button>
        )}
      </figcaption>
      {legend && !empty && (
        <ul className="mb-1 flex flex-wrap gap-x-4 text-sm">
          {legend.map(([name, color]) => (
            <li key={name} className="flex items-center gap-1.5">
              <span aria-hidden className="h-0.5 w-4 rounded" style={{ background: color }} />
              {name}
            </li>
          ))}
        </ul>
      )}
      {empty ? <p className="grid h-40 place-items-center rounded-md bg-ground text-soft">No values received</p> : asTable ? <div className="h-40 overflow-y-auto">{table}</div> : <div className="h-40">{chart}</div>}
    </figure>
  );
}

export interface Series {
  name: string;
  points: TimePoint[];
}
const colors = ["var(--series-1)", "var(--series-2)", "var(--series-3)", "var(--series-4)"];
const dayMs = 86_400_000;

/** Times within a day are shown as time, longer ranges as dates. */
function timeText(span: number): { tick: (t: number) => string; full: (t: number) => string } {
  const clock = (t: number) => new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  if (span <= dayMs) return { tick: (t) => clock(t).slice(0, 5), full: clock };
  const date = (t: number) => new Date(t).toLocaleDateString("en-GB", { day: "numeric", month: "short" });
  return { tick: date, full: (t) => `${date(t)}, ${clock(t).slice(0, 5)}` };
}

export interface Axis {
  tick: (at: number) => string;
  full: (at: number) => string;
  head: string;
}

/** One measure over time, of up to four things. Every measure has its own chart, so scales are never mixed. Gaps in the data stay gaps. */
export function LinesChart({ title, unit, series, decimals = 0, domain, dots, axis: along }: { title: string; unit: string; series: Series[]; decimals?: number; domain?: [number, number]; dots?: boolean; /** Something else than time. */ axis?: Axis }) {
  const shown = series.slice(0, colors.length);
  const times = [...new Set(shown.flatMap((s) => s.points.map((p) => p.at)))].sort((a, b) => a - b);
  const maps = shown.map((s) => new Map(s.points.map((p) => [p.at, p.value])));
  const rows = times.map((at) => ({ at, v: maps.map((m) => m.get(at) ?? null) }));
  const { tick, full, head } = along ?? { ...timeText((times.at(-1) ?? 0) - (times[0] ?? 0)), head: "Time" };
  const step = Math.max(1, Math.ceil(rows.length / 60));
  return (
    <Frame
      title={title}
      unit={unit}
      legend={shown.length > 1 ? shown.map((s, i) => [s.name, colors[i] as string]) : undefined}
      empty={!rows.some((r) => r.v.some((v) => v !== null))}
      chart={
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={rows} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--line)" />
            <XAxis dataKey="at" type="number" domain={["dataMin", "dataMax"]} tickFormatter={tick} minTickGap={48} {...axis} />
            <YAxis width={44} tickFormatter={(v: number) => num(v, Number.isInteger(v) ? 0 : Math.min(2, decimals)) ?? ""} domain={domain ?? ["auto", "auto"]} {...axis} />
            <Tooltip {...tooltip} isAnimationActive={false} labelFormatter={(t) => full(Number(t))} formatter={(v, name) => [`${num(Number(v), decimals)} ${unit}`, name]} />
            {shown.map((s, i) => (
              <Line key={s.name} dataKey={(r: { v: (number | null)[] }) => r.v[i]} name={s.name} stroke={colors[i]} strokeWidth={2} dot={dots ? { r: 3, strokeWidth: 0, fill: colors[i] } : false} activeDot={{ r: 4 }} isAnimationActive={false} connectNulls={false} />
            ))}
          </LineChart>
        </ResponsiveContainer>
      }
      table={
        <Table caption={title} head={[head, ...shown.map((s) => `${s.name} (${unit})`)]}>
          {rows.filter((_, i) => i % step === 0).map((r) => (
            <tr key={r.at}>
              <td>{full(r.at)}</td>
              {r.v.map((v, i) => <td key={i}>{num(v, decimals) ?? "Not available"}</td>)}
            </tr>
          ))}
        </Table>
      }
    />
  );
}

export function TimeChart({ title, points, ...rest }: { title: string; unit: string; points: TimePoint[]; decimals?: number; dots?: boolean }) {
  return <LinesChart title={title} series={[{ name: title, points }]} {...rest} />;
}

export function DayBars({ title, unit, days, decimals = 0 }: { title: string; unit: string; days: { day: string; value: number | null }[]; decimals?: number }) {
  return (
    <Frame
      title={title}
      unit={unit}
      empty={!days.some((d) => d.value !== null)}
      chart={
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={days} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--line)" />
            <XAxis dataKey="day" tickFormatter={(d: string) => d.slice(5)} minTickGap={24} {...axis} />
            <YAxis width={44} tickFormatter={(v: number) => num(v) ?? ""} {...axis} />
            <Tooltip {...tooltip} cursor={{ fill: "var(--sunken)" }} isAnimationActive={false} formatter={(v) => [`${num(Number(v), decimals)} ${unit}`, title]} />
            <Bar dataKey="value" fill="var(--series-1)" radius={[4, 4, 0, 0]} maxBarSize={28} isAnimationActive={false} />
          </BarChart>
        </ResponsiveContainer>
      }
      table={
        <Table caption={title} head={["Day", `${title} (${unit})`]}>
          {days.map((d) => (
            <tr key={d.day}>
              <td>{d.day}</td>
              <td>{num(d.value, decimals) ?? "Not available"}</td>
            </tr>
          ))}
        </Table>
      }
    />
  );
}
