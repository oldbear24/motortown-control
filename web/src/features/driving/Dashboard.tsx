import type { ReactNode } from "react";
import { TimeChart } from "../../components/charts";
import { Panel, cx } from "../../components/ui";
import { UNAVAILABLE, clock, distance, gear, lapTime, num, withUnit, words } from "../../lib/format";
import type { Metrics, Wheel } from "../../types";
import { CoolantMeter, LimitSign, Meter } from "./gauges";

type Values = Partial<Metrics>;

/** The current values of one vehicle. Used by the website and by the Windows app. */
export function Dashboard({ title, subtitle, status, m }: { title: ReactNode; subtitle: ReactNode; status: ReactNode; m: Values }) {
  const electric = m.energyKwh != null;
  return (
    <>
      <Panel>
        <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
          <div>
            <h2>{title}</h2>
            <p className="text-soft">{subtitle}</p>
          </div>
          <div className="flex flex-wrap items-center gap-4">{status}</div>
        </div>
        <div className="mt-6 flex flex-wrap items-center gap-x-10 gap-y-6">
          <div className="flex items-center gap-6">
            <p className="min-w-40 leading-none">
              <span className="text-7xl font-extrabold tracking-tight">{num(m.speedKmh) ?? "–"}</span> <span className="text-xl text-soft">km/h</span>
              {m.speedKmh === undefined && <span className="mt-1 block text-base text-soft">No current speed</span>}
            </p>
            <LimitSign limit={m.speedLimitKmh ?? null} />
          </div>
          <div className="grid flex-1 grid-cols-2 gap-x-8 gap-y-5 sm:grid-cols-3 lg:min-w-[34rem]">
            <Meter label="Engine speed" value={m.rpm ?? null} unit="rpm" share={m.rpm && m.maxRpm ? m.rpm / m.maxRpm : null} />
            <CoolantMeter celsius={m.coolantTempC ?? null} overheated={m.engineOverheated ?? null} />
            <Meter label={electric ? "Battery" : "Fuel"} value={m.energyKwh ?? m.fuelL ?? m.fuelPercent ?? null} unit={electric ? "kWh" : m.fuelL != null ? "L" : "%"} share={m.fuelPercent == null ? null : m.fuelPercent / 100} alert={m.fuelPercent != null && m.fuelPercent < 15} note={m.fuelPercent == null ? undefined : `${num(m.fuelPercent)} %`} />
          </div>
        </div>
        <Facts
          rows={[
            ["Gear", gear(m.gear)],
            ["Total weight", withUnit(m.grossWeightKg, "kg")],
            ["Cargo in vehicle", withUnit(m.cargoWeightKg, "kg")],
            ["Cargo in trailers", m.trailerCount === 0 ? "No trailer" : withUnit(m.trailerCargoWeightKg, "kg")],
            ["Odometer", withUnit(m.odometerKm, "km", 1)],
            ["To destination", distance(m.destinationDistanceM)],
            ["Engine damage", m.engineDamage == null ? UNAVAILABLE : `${num(m.engineDamage * 100)} %`],
            ["Driven by", m.aiDriving == null ? UNAVAILABLE : m.aiDriving ? "Autopilot" : "Player"],
          ]}
        />
      </Panel>
      {(m.powerKw !== undefined || !!m.wheels?.length) && (
        <div className="grid gap-5 lg:grid-cols-2">
          <Panel title={electric ? "Motor" : "Engine"}>
            <div className="grid grid-cols-2 gap-x-8 gap-y-5">
              <Meter label="Power" value={m.powerKw ?? null} unit="kW" note={m.powerKw !== undefined && m.powerKw < -1 ? "Engine braking" : undefined} />
              <Meter label="Torque" value={m.torqueNm ?? null} unit="Nm" />
              <Meter label="Consumption" value={m.fuelRateLph ?? null} unit={electric ? "kW" : "L/h"} decimals={1} />
              {electric ? <Meter label="Motor load" value={m.motorPowerRatio === undefined ? null : m.motorPowerRatio * 100} unit="%" /> : <Meter label="Boost" value={m.boostBar ?? null} unit="bar" decimals={2} />}
            </div>
            <div className="mt-5 grid gap-2 border-t border-line pt-4">
              <Pedal label="Throttle" value={m.throttle} />
              <Pedal label="Brake" value={m.brake} />
            </div>
            <p className="mt-4 flex flex-wrap gap-2">
              <Lamp on={m.handbrake} text="Handbrake" />
              <Lamp on={m.cruiseKmh !== undefined} text={`Cruise ${num(m.cruiseKmh) ?? ""}`} />
              <Lamp on={m.limiterKmh !== undefined} text={`Limiter ${num(m.limiterKmh) ?? ""}`} />
              <Lamp on={m.highBeam || m.headlight} text={m.highBeam ? "High beam" : "Lights"} />
              <Lamp on={!!m.turnSignal} text={m.turnSignal === "hazard" ? "Hazard lights" : `${words(m.turnSignal) ?? "Turn"} signal`} />
            </p>
          </Panel>
          <Panel title="Tyres and brakes">{m.wheels?.length ? <Wheels wheels={m.wheels} /> : <p className="text-soft">{UNAVAILABLE}</p>}</Panel>
        </div>
      )}
      {m.race && (
        <Panel title={`${words(m.race.kind)}: lap times`}>
          <Facts
            flush
            rows={[
              ["Position", m.race.position ? `${m.race.position}${m.race.racers ? ` of ${m.race.racers}` : ""}` : UNAVAILABLE],
              ["Lap", m.race.lap ? `${m.race.lap}${m.race.laps ? ` of ${m.race.laps}` : ""}` : UNAVAILABLE],
              ["This lap", lapTime(m.race.lapS) ?? UNAVAILABLE],
              ["Total", lapTime(m.race.elapsedS) ?? UNAVAILABLE],
              ["Last lap", lapTime(m.race.lastLapS) ?? "None yet"],
              ["Best lap", lapTime(m.race.bestLapS) ?? "None yet"],
            ]}
          />
        </Panel>
      )}
      {m.weather && (
        <Panel title="Surroundings">
          <Facts
            flush
            rows={[
              ["Weather", `${words(m.weather)}${m.rainStrength ? `, ${num(m.rainStrength * 100)} % strong` : ""}`],
              ["Air temperature", withUnit(m.airTempC, "°C")],
              ["Time in the game", clock(m.timeOfDayH) ?? UNAVAILABLE],
              ["Job", words(m.mission) ?? words(m.destination) ?? "None"],
            ]}
          />
        </Panel>
      )}
    </>
  );
}

function Facts({ rows, flush }: { rows: [string, string][]; flush?: boolean }) {
  return (
    <dl className={cx("grid grid-cols-2 gap-x-8 gap-y-3 sm:grid-cols-4 [&_dt]:text-sm [&_dt]:text-soft", !flush && "mt-6 border-t border-line pt-4")}>
      {rows.map(([k, v]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd className="font-semibold">{v}</dd>
        </div>
      ))}
    </dl>
  );
}

function Pedal({ label, value }: { label: string; value: number | null | undefined }) {
  const share = Math.min(1, Math.max(0, value ?? 0));
  return (
    <div className="grid grid-cols-[5rem_1fr_3rem] items-center gap-3 text-sm">
      <span>{label}</span>
      <span aria-hidden className="h-2 overflow-hidden rounded-full bg-sunken">
        <span className="block h-full bg-sign" style={{ width: `${share * 100}%` }} />
      </span>
      <span className="text-right">{value == null ? "–" : `${num(share * 100)} %`}</span>
    </div>
  );
}

function Lamp({ on, text }: { on: boolean | undefined; text: string }) {
  if (!on) return null;
  return <span className="rounded bg-sign-soft px-2 pt-1 pb-0.5 text-sm font-semibold">{text}</span>;
}

/** Groups wheels into axles, front first. Wheels of one axle differ by centimetres only. */
export function axles(wheels: Wheel[]): Wheel[][] {
  const out: Wheel[][] = [];
  for (const w of [...wheels].sort((a, b) => b.f - a.f || a.r - b.r)) {
    const last = out.at(-1);
    if (last?.[0] && Math.abs(last[0].f - w.f) < 0.3) last.push(w);
    else out.push([w]);
  }
  return out.map((a) => a.sort((x, y) => x.r - y.r));
}

/** The vehicle from above: each row is an axle, the front is at the top. */
export function Wheels({ wheels }: { wheels: Wheel[] }) {
  return (
    <ol className="grid gap-3" aria-label="Axles from front to rear">
      {axles(wheels).map((axle, i) => (
        <li key={i} className="grid grid-cols-[1fr_auto_1fr] items-center gap-2">
          <div className="flex justify-end gap-2">{axle.filter((w) => w.r < 0 || axle.length === 1).map((w) => <WheelTile key={w.r} w={w} />)}</div>
          <span aria-hidden className="h-1.5 w-8 rounded bg-line sm:w-14" />
          <div className="flex gap-2">{axle.length > 1 && axle.filter((w) => w.r >= 0).map((w) => <WheelTile key={w.r} w={w} />)}</div>
        </li>
      ))}
    </ol>
  );
}

function WheelTile({ w }: { w: Wheel }) {
  const worn = w.damage >= 0.5;
  return (
    <dl className={cx("grid min-w-28 grid-cols-[auto_1fr] gap-x-2 rounded-md bg-ground px-3 pt-2 pb-1.5 text-sm [&_dd]:text-right [&_dd]:font-semibold [&_dt]:text-soft", worn && "ring-2 ring-bad")}>
      <dt>Tyre</dt>
      <dd>{num(w.tire)} °C</dd>
      <dt>Brake</dt>
      <dd>{num(w.brake)} °C</dd>
      <dt>Wear</dt>
      <dd className={worn ? "text-bad" : ""}>{num(w.damage * 100)} %</dd>
    </dl>
  );
}

export interface HistoryPoint {
  at: string;
  sample: Metrics;
}

export function HistoryCharts({ points, title = "Last 10 minutes" }: { points: HistoryPoint[]; title?: string }) {
  const series = (pick: (s: Metrics) => number | null | undefined) => points.map((p) => ({ at: Date.parse(p.at), value: pick(p.sample) ?? null }));
  const hottest = (s: Metrics) => (s.wheels?.length ? Math.max(...s.wheels.map((w) => w.tire)) : null);
  return (
    <Panel title={title}>
      <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
        <TimeChart title="Speed" unit="km/h" points={series((s) => s.speedKmh)} />
        <TimeChart title="Engine speed" unit="rpm" points={series((s) => s.rpm)} />
        <TimeChart title="Coolant temperature" unit="°C" decimals={1} points={series((s) => s.coolantTempC)} />
        <TimeChart title="Fuel" unit="%" decimals={1} points={series((s) => s.fuelPercent)} />
        {points.some((p) => p.sample.powerKw !== undefined) && <TimeChart title="Power" unit="kW" points={series((s) => s.powerKw)} />}
        {points.some((p) => p.sample.wheels?.length) && <TimeChart title="Hottest tyre" unit="°C" points={series(hottest)} />}
      </div>
    </Panel>
  );
}
