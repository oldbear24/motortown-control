import { type ReactNode, useState } from "react";
import { TimeChart } from "../../components/charts";
import { Empty, Panel, Select, Table } from "../../components/ui";
import { dateTime, distance, num, withUnit } from "../../lib/format";
import type { Condition, VehicleRef } from "../../types";
import { AxleCharts } from "../driving/History";
import { axles } from "../driving/values";

export interface ConditionTrip {
  id: string;
  startedAt: string;
  endedAt: string;
  distanceM: number | null;
  condition: Condition | null | undefined;
  vehicleRef: VehicleRef | null;
  /** Trips of the same vehicle have the same key. */
  vehicle: string;
  vehicleName: string;
}

export function worst(c: Condition | null | undefined, when: "start" | "end"): number | null {
  return c?.wheels?.length ? Math.max(...c.wheels.map((w) => w[when])) : null;
}
const percent = (v: number | null | undefined, decimals = 1) => (v == null ? null : `${num(v * 100, decimals)} %`);

/** How wear developed over all trips of a vehicle. */
export function ConditionView({ trips, link }: { trips: ConditionTrip[]; link: (t: ConditionTrip) => ReactNode }) {
  const known = trips.filter((t) => t.condition).sort((a, b) => Date.parse(a.startedAt) - Date.parse(b.startedAt));
  const vehicles = new Map<string, string>();
  for (const t of known) vehicles.set(t.vehicle, t.vehicleName);
  const [chosen, setChosen] = useState("");
  const vehicle = vehicles.has(chosen) ? chosen : (known.at(-1)?.vehicle ?? "");
  const list = known.filter((t) => t.vehicle === vehicle);
  if (!list.length)
    return (
      <Empty title="Nothing recorded yet">
        <p>Tyre wear, engine damage and the highest temperatures are kept for every trip from now on. Drive at least 100 metres.</p>
      </Empty>
    );
  // The start and the end of every trip: a drop between two trips is a repair.
  const both = (pick: (c: Condition, when: "start" | "end") => number | null) =>
    list.flatMap((t) => (t.condition ? [{ at: Date.parse(t.startedAt), value: pick(t.condition, "start") }, { at: Date.parse(t.endedAt), value: pick(t.condition, "end") }] : []));
  const once = (pick: (c: Condition) => number | null) => list.flatMap((t) => (t.condition ? [{ at: Date.parse(t.endedAt), value: pick(t.condition) }] : []));
  const wheels = list.findLast((t) => t.condition?.wheels?.length)?.condition?.wheels ?? [];
  const layout = axles(wheels.map((w, index) => ({ f: w.f, r: w.r, index })));
  const scaled = (v: number | null | undefined) => (v == null ? null : v * 100);
  return (
    <>
      <div className="max-w-md">
        <Select label="Vehicle" value={vehicle} onChange={(e) => setChosen(e.target.value)} options={[...vehicles]} hint="Vehicles that are not linked to a fleet vehicle are grouped by model, because the game does not say which one it is." />
      </div>
      {layout.length > 0 && (
        <Panel title="Tyre wear">
          <AxleCharts label="Wear" unit="%" decimals={1} dots axles={layout.map((axle) => axle.map((w) => both((c, when) => (c.wheels?.length === wheels.length ? scaled(c.wheels[w.index]?.[when]) : null))))} />
        </Panel>
      )}
      <Panel title="Engine and temperatures">
        <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
          <TimeChart dots title="Engine damage" unit="%" decimals={1} points={both((c, when) => scaled(when === "start" ? c.engineStart : c.engineEnd))} />
          <TimeChart dots title="Highest coolant temperature" unit="°C" points={once((c) => c.maxCoolantC)} />
          <TimeChart dots title="Hottest tyre" unit="°C" points={once((c) => c.maxTireC)} />
          <TimeChart dots title="Hottest brake" unit="°C" points={once((c) => c.maxBrakeC)} />
        </div>
      </Panel>
      <Panel title="Trips">
        <Table caption="Condition by trip" head={["Trip", "Distance", "Most worn tyre", "Engine damage", "Coolant", "Hottest brake"]}>
          {list.toReversed().map((t) => (
            <tr key={t.id}>
              <td>{link(t)}</td>
              <td>{distance(t.distanceM)}</td>
              <td><Change from={worst(t.condition, "start")} to={worst(t.condition, "end")} /></td>
              <td><Change from={t.condition?.engineStart ?? null} to={t.condition?.engineEnd ?? null} /></td>
              <td>{withUnit(t.condition?.maxCoolantC, "°C")}{!!t.condition?.overheatedS && <span className="block text-sm font-semibold text-bad">Overheated for {num(t.condition.overheatedS)} s</span>}</td>
              <td>{withUnit(t.condition?.maxBrakeC, "°C")}</td>
            </tr>
          ))}
        </Table>
      </Panel>
    </>
  );
}

export function Change({ from, to }: { from: number | null; to: number | null }) {
  const [a, b] = [percent(from), percent(to)];
  if (b === null) return <span className="text-soft">Not available</span>;
  return <>{a === b || a === null ? b : `${a} to ${b}`}</>;
}

export const tripDate = (t: { startedAt: string }, zone?: string) => dateTime(t.startedAt.replace(" ", "T"), zone);
