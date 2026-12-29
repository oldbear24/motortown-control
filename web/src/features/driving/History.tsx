import { type ReactNode, useEffect, useId, useMemo, useState } from "react";
import { LinesChart, TimeChart } from "../../components/charts";
import { Panel, Select, Tabs } from "../../components/ui";
import { num } from "../../lib/format";
import type { Position, VehicleRef } from "../../types";
import { AllValues } from "./AllValues";
import { type Group, type Value, type Values, type WheelKey, axleName, axles, groups, sideNames, values, wheelValues } from "./values";

export interface Moment {
  at: string;
  metrics: Values;
  position?: Position | null;
}
const overview = ["speedKmh", "rpm", "coolantTempC", "fuelPercent"];
const highest = (key: WheelKey, factor: number) => (m: Values) => {
  const all = (m.wheels ?? []).flatMap((w) => w[key] ?? []);
  return all.length ? Math.max(...all) * factor : null;
};

type Tab = "Overview" | "Tyres and brakes" | Group;

/** What happened over time: every value of the game, by subject. */
export function History({ title, points, vehicle, onMoment }: { title: string; points: Moment[]; vehicle?: VehicleRef | null; onMoment?: (p: Position | null) => void }) {
  const [tab, setTab] = useState<Tab>("Overview");
  const times = useMemo(() => points.map((p) => Date.parse(p.at)), [points]);
  const wheels = points.some((p) => p.metrics.wheels?.length);
  // A subject appears when the recording has something about it.
  const tabs = useMemo<Tab[]>(() => {
    const known = groups.filter((g) => values.some((v) => v.group === g && points.some((p) => v.text(p.metrics) !== null)));
    return ["Overview", ...(wheels ? ["Tyres and brakes" as const] : []), ...known];
  }, [points, wheels]);
  const current = tabs.includes(tab) ? tab : "Overview";
  const series = (pick: (m: Values) => number | null) => points.map((p, i) => ({ at: times[i] as number, value: pick(p.metrics) }));
  return (
    <>
      <Panel title={title}>
        {!points.length ? (
          <p className="text-soft">No values received</p>
        ) : (
          <div className="grid grid-cols-[minmax(0,1fr)] gap-5">
            <Tabs label="Subject" value={current} onChange={setTab} options={tabs.map((t) => [t, t] as const)} />
            {current === "Overview" ? (
              <Grid>
                {overview.map((path) => {
                  const v = values.find((x) => x.path === path);
                  return v?.chart && <TimeChart key={path} title={v.label} unit={v.chart.unit} decimals={v.chart.decimals} points={series(v.chart.pick)} />;
                })}
                {wheels && <TimeChart title="Most worn tyre" unit="%" decimals={1} points={series(highest("damage", 100))} />}
                {wheels && <TimeChart title="Hottest brake" unit="°C" points={series(highest("brake", 1))} />}
              </Grid>
            ) : current === "Tyres and brakes" ? (
              <WheelHistory points={points} times={times} />
            ) : (
              <Subject list={values.filter((v) => v.group === current)} points={points} series={series} />
            )}
          </div>
        )}
      </Panel>
      {onMoment && points.length > 1 && <AtMoment points={points} vehicle={vehicle} onMoment={onMoment} />}
    </>
  );
}

function Grid({ children }: { children: ReactNode }) {
  return <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">{children}</div>;
}

/** Values that changed get a chart. The others are said in one line each. */
function Subject({ list, points, series }: { list: Value[]; points: Moment[]; series: (pick: (m: Values) => number | null) => { at: number; value: number | null }[] }) {
  const rows = list.map((v) => {
    const texts = points.map((p) => v.text(p.metrics));
    const known = texts.filter((t) => t !== null);
    return { v, known, distinct: [...new Set(known)] };
  });
  const charts = rows.filter((r) => r.v.chart && r.distinct.length > 1);
  const facts = rows.filter((r) => r.distinct.length === 1 || (!r.v.chart && r.distinct.length > 1));
  return (
    <>
      {charts.length > 0 && (
        <Grid>
          {charts.map(({ v }) => v.chart && <TimeChart key={v.path} title={v.label} unit={v.chart.unit} decimals={v.chart.decimals} points={series(v.chart.pick)} />)}
        </Grid>
      )}
      {facts.length > 0 && (
        <dl className="grid gap-x-10 sm:grid-cols-2">
          {facts.map(({ v, known, distinct }) => (
            <div key={v.path} className="flex items-baseline justify-between gap-4 border-b border-line/60 py-1">
              <dt className="text-soft">{v.label}</dt>
              <dd className="text-right font-semibold">
                {distinct.length === 1 ? distinct[0] : distinct.slice(0, 4).map((t) => `${t} ${num((known.filter((k) => k === t).length / known.length) * 100)} %`).join(", ")}
                {distinct.length > 1 && <span className="font-normal text-soft"> of the time</span>}
              </dd>
            </div>
          ))}
        </dl>
      )}
    </>
  );
}

function WheelHistory({ points, times }: { points: Moment[]; times: number[] }) {
  const [key, setKey] = useState<WheelKey>("damage");
  const measures = wheelValues.filter((v) => points.some((p) => p.metrics.wheels?.some((w) => w[v.key] !== undefined)));
  const v = measures.find((x) => x.key === key) ?? measures[0];
  const first = points.find((p) => p.metrics.wheels?.length)?.metrics.wheels ?? [];
  if (!v) return null;
  // Wheels keep their order in a recording, so an index means the same wheel all the time.
  const list = axles(first.map((w, index) => ({ f: w.f, r: w.r, index })));
  return (
    <>
      <div className="max-w-xs">
        <Select label="Show" value={v.key} onChange={(e) => setKey(e.target.value as WheelKey)} options={measures.map((x) => [x.key, x.label])} />
      </div>
      <AxleCharts
        label={v.label} unit={v.unit} decimals={v.decimals}
        axles={list.map((axle) => axle.map((w) => points.map((p, i) => {
          const raw = p.metrics.wheels?.[w.index]?.[v.key];
          return { at: times[i] as number, value: raw === undefined ? null : raw * v.factor };
        })))}
      />
    </>
  );
}

/** One chart per axle on the same scale, so axles can be compared. */
export function AxleCharts({ label, unit, decimals, axles: list, dots }: { label: string; unit: string; decimals: number; axles: { at: number; value: number | null }[][][]; dots?: boolean }) {
  let [low, high] = [Infinity, -Infinity];
  for (const { value } of list.flat(2)) {
    if (value === null) continue;
    low = Math.min(low, value);
    high = Math.max(high, value);
  }
  const room = Math.max((high - low) * 0.1, 5 * 10 ** -decimals);
  const domain: [number, number] | undefined = low <= high ? [low >= 0 ? Math.max(0, low - room) : low - room, high + room] : undefined;
  return (
    <Grid>
      {list.map((axle, i) => (
        <LinesChart key={i} title={`${label}, ${axleName(i, list.length).toLowerCase()}`} unit={unit} decimals={decimals} domain={domain} dots={dots} series={axle.map((points, n) => ({ name: sideNames(axle.length)[n] ?? "", points }))} />
      ))}
    </Grid>
  );
}

function AtMoment({ points, vehicle, onMoment }: { points: Moment[]; vehicle?: VehicleRef | null; onMoment: (p: Position | null) => void }) {
  const [index, setIndex] = useState(points.length - 1);
  const id = useId();
  const point = points[Math.min(index, points.length - 1)];
  const position = point?.position ?? null;
  useEffect(() => {
    onMoment(position);
    return () => onMoment(null);
  }, [onMoment, position]);
  if (!point) return null;
  const time = new Date(point.at).toLocaleTimeString("en-GB");
  return (
    <Panel title="Everything at one moment">
      <div className="mb-5 grid gap-1">
        <label htmlFor={id} className="font-semibold">Time: {time}</label>
        <input id={id} type="range" min={0} max={points.length - 1} value={Math.min(index, points.length - 1)} aria-valuetext={time} onChange={(e) => setIndex(Number(e.target.value))} className="w-full accent-sign" />
        <p className="text-sm text-soft">Move the slider to any moment of the trip. The orange dot on the map shows the place.</p>
      </div>
      <AllValues m={point.metrics} vehicle={vehicle} position={position} />
    </Panel>
  );
}
