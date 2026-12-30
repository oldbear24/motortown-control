import type { ReactNode } from "react";
import { Panel, cx } from "../../components/ui";
import { UNAVAILABLE, clock, distance, gear, lapTime, num, withUnit, words } from "../../lib/format";
import type { Position, VehicleRef, Wheel } from "../../types";
import { AllValues } from "./AllValues";
import { AxlePicture } from "./AxlePicture";
import { Rig } from "./Rig";
import { WeightPanel } from "./WeightPanel";
import { CoolantMeter, LimitSign, Meter } from "./gauges";
import type { Values } from "./values";
import { useReadings, weightFacts, weights } from "./weight";

/** The current values of one vehicle. Used by the website and by the Windows app. */
export function Dashboard({ title, subtitle, status, m, vehicle, position, rangeM, cargoName }: { title: ReactNode; subtitle: ReactNode; status: ReactNode; m: Values; vehicle?: VehicleRef | null; position?: Position | null; rangeM?: number | null; /** What the driver has loaded for a job. */ cargoName?: string | undefined }) {
  const electric = m.energyKwh != null;
  const w = weights(useReadings(m));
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
            <Meter label={electric ? "Battery" : "Fuel"} value={m.energyKwh ?? m.fuelL ?? m.fuelPercent ?? null} unit={electric ? "kWh" : m.fuelL != null ? "L" : "%"} share={m.fuelPercent == null ? null : m.fuelPercent / 100} alert={m.fuelPercent != null && m.fuelPercent < 15} note={m.fuelPercent == null ? undefined : `${num(m.fuelPercent)} %${rangeM == null ? "" : `, lasts about ${distance(rangeM)}`}`} />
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
      {!!m.wheels?.length && m.grossWeightKg != null && (
        <Panel title="Vehicle and cargo">
          <Rig m={m} vehicle={vehicle} cargoName={cargoName} />
          <Facts rows={weightFacts(m, w)} />
          {(m.trailerCount ?? 0) > 1 && !!m.trailerCargoWeightKg && <p className="mt-3 text-sm text-soft">The game only tells the cargo of all trailers together.</p>}
        </Panel>
      )}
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
              <Lamp on={m.brakeLights} text="Brake lights" />
              <Lamp on={m.horn} text="Horn" />
              <Lamp on={m.abs} text="ABS" />
              <Lamp on={m.tractionControl} text="Traction control" />
              <Lamp on={m.revLimiter} text="Rev limiter" />
              <Lamp on={m.wrongWay} text="Wrong way" />
              <Lamp on={m.ignition === false} text="Ignition off" />
            </p>
          </Panel>
          <Panel title="Tyres and brakes">
            {m.wheels?.length ? <AxlePicture label="Axles from front to rear" wheels={m.wheels} tile={(w) => <WheelTile w={w} />} /> : <p className="text-soft">{UNAVAILABLE}</p>}
            {(!!m.trailerCount || m.trailerAttached) && <p className="mt-4 border-t border-line pt-3 text-sm text-soft">Motor Town only sends the wheels of the vehicle that you drive. It does not say how worn or how hot the tyres of a trailer are.</p>}
          </Panel>
        </div>
      )}
      <WeightPanel m={m} w={w} />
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
      <details className="rounded-lg border border-line bg-surface">
        <summary className="px-4 py-3 text-lg font-bold sm:px-5">All values from the game</summary>
        <div className="border-t border-line p-4 sm:p-5">
          <AllValues m={m} vehicle={vehicle} position={position} />
        </div>
      </details>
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
