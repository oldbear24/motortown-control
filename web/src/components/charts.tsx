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

function Frame({ title, unit, empty, chart, table }: { title: string; unit: string; empty: boolean; chart: ReactNode; table: ReactNode }) {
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
      {empty ? <p className="grid h-40 place-items-center rounded-md bg-ground text-soft">No values received</p> : asTable ? <div className="h-40 overflow-y-auto">{table}</div> : <div className="h-40">{chart}</div>}
    </figure>
  );
}

/** One measure over time. Every measure has its own chart, so scales are never mixed. Gaps in the data stay gaps. */
export function TimeChart({ title, unit, points, decimals = 0 }: { title: string; unit: string; points: TimePoint[]; decimals?: number }) {
  const time = (t: number) => new Date(t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  return (
    <Frame
      title={title}
      unit={unit}
      empty={!points.some((p) => p.value !== null)}
      chart={
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={points} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke="var(--line)" />
            <XAxis dataKey="at" type="number" domain={["dataMin", "dataMax"]} tickFormatter={(t: number) => time(t).slice(0, 5)} minTickGap={48} {...axis} />
            <YAxis width={44} tickFormatter={(v: number) => num(v) ?? ""} domain={["auto", "auto"]} {...axis} />
            <Tooltip {...tooltip} isAnimationActive={false} labelFormatter={(t) => time(Number(t))} formatter={(v) => [`${num(Number(v), decimals)} ${unit}`, title]} />
            <Line dataKey="value" stroke="var(--series-1)" strokeWidth={2} dot={false} activeDot={{ r: 4 }} isAnimationActive={false} connectNulls={false} />
          </LineChart>
        </ResponsiveContainer>
      }
      table={
        <Table caption={title} head={["Time", `${title} (${unit})`]}>
          {points.filter((_, i) => i % Math.max(1, Math.ceil(points.length / 60)) === 0).map((p) => (
            <tr key={p.at}>
              <td>{time(p.at)}</td>
              <td>{num(p.value, decimals) ?? "Not available"}</td>
            </tr>
          ))}
        </Table>
      }
    />
  );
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
