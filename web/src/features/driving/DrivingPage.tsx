import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { TimeChart } from "../../components/charts";
import { Button, Check, Dialog, Empty, Notice, Page, Panel, Select, Status, useFeedback } from "../../components/ui";
import { call, query } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, gear, num, parseTime, withUnit } from "../../lib/format";
import { ageSeconds, describe, freshness } from "../../lib/freshness";
import type { LiveState, Metrics, Trip, Vehicle } from "../../types";
import { CoolantMeter, LimitSign, Meter } from "./gauges";

const blank = {} as Partial<Metrics>;

export default function DrivingPage() {
  const { company, user, members, thresholds, memberName } = useApp();
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const now = useNow();
  const [driver, setDriver] = useState(user.id);
  const [linking, setLinking] = useState(false);
  const trips = useCollection<Trip>("trips", company.id, { filter: 'state = "active"' });
  // Somebody may run several agents: show the one with the newest data.
  const state = useMemo(() => (live.data ?? []).filter((s) => s.driver === driver).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0], [live.data, driver]);
  const history = useQuery({
    queryKey: ["history", state?.agent],
    enabled: !!state,
    refetchInterval: 5000,
    queryFn: () => call<{ points: { at: string; sample: Metrics }[] }>("GET", `/live/history${query({ agent: state?.agent, minutes: 10 })}`),
  });
  const fresh = state ? freshness(state, now, thresholds) : "lost";
  // Old readings are not shown as if they were current.
  const m: Partial<Metrics> = state && (fresh === "live" || fresh === "stale") ? state.metrics : blank;
  const series = (pick: (s: Metrics) => number | null | undefined) => (history.data?.points ?? []).map((p) => ({ at: Date.parse(p.at), value: pick(p.sample) ?? null }));
  const vehicle = vehicles.data?.find((v) => v.id === state?.vehicle);
  const trip = trips.data?.find((t) => t.session === state?.session);
  const suggestion = vehicles.data?.find((v) => v.gameVehicleKey && v.gameVehicleKey === state?.vehicleRef?.key);

  return (
    <Page
      title={driver === user.id ? "My driving" : `${memberName(driver)} driving`}
      actions={
        members.length > 1 && (
          <div className="w-56">
            <Select label="Driver" value={driver} onChange={(e) => setDriver(e.target.value)} options={members.map((x) => [x.user, memberName(x.user)])} />
          </div>
        )
      }
    >
      {!state ? (
        <Empty title="No driving data yet">
          <p>{driver === user.id ? "Connect the agent on your gaming PC, turn on telemetry in the game and take the driver's seat." : "This member has not sent any driving data yet."}</p>
          {driver === user.id && <Link to="/agents" className="font-semibold text-sign underline">Connect my PC</Link>}
        </Empty>
      ) : (
        <>
          <Panel>
            <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
              <div>
                <h2>{vehicle?.label ?? state.vehicleRef?.name ?? "Unknown vehicle"}</h2>
                <p className="text-soft">
                  {state.vehicleRef?.name ?? "Model not available"}
                  {vehicle ? "" : ", not linked to a fleet vehicle"}
                </p>
              </div>
              <div className="flex items-center gap-4">
                <Status tone={fresh === "live" ? "good" : fresh === "stale" ? "warn" : "idle"}>{describe(state, now, thresholds)}</Status>
                {fresh !== "live" && <span className="text-soft">Last data {age(ageSeconds(state, now))}</span>}
                <Button onClick={() => setLinking(true)}>{vehicle ? "Change vehicle" : "Link vehicle"}</Button>
              </div>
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
                <Meter label={m.energyKwh != null ? "Battery" : "Fuel"} value={m.energyKwh ?? m.fuelL ?? m.fuelPercent ?? null} unit={m.energyKwh != null ? "kWh" : m.fuelL != null ? "L" : "%"} share={m.fuelPercent == null ? null : m.fuelPercent / 100} alert={m.fuelPercent != null && m.fuelPercent < 15} note={m.fuelPercent == null ? undefined : `${num(m.fuelPercent)} %`} />
              </div>
            </div>
            <dl className="mt-6 grid grid-cols-2 gap-x-8 gap-y-3 border-t border-line pt-4 sm:grid-cols-4 [&_dt]:text-sm [&_dt]:text-soft">
              {(
                [
                  ["Gear", gear(m.gear)],
                  ["Total weight", withUnit(m.grossWeightKg, "kg")],
                  ["Cargo in vehicle", withUnit(m.cargoWeightKg, "kg")],
                  ["Cargo in trailers", m.trailerCount === 0 ? "No trailer" : withUnit(m.trailerCargoWeightKg, "kg")],
                  ["Odometer", withUnit(m.odometerKm, "km", 1)],
                  ["To destination", distance(m.destinationDistanceM)],
                  ["Engine damage", m.engineDamage == null ? "Not available" : `${num(m.engineDamage * 100)} %`],
                  ["Driven by", m.aiDriving == null ? "Not available" : m.aiDriving ? "Autopilot" : "Player"],
                ] as const
              ).map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd className="font-semibold">{v}</dd>
                </div>
              ))}
            </dl>
          </Panel>
          <Panel title="Current trip">
            {trip ? (
              <p>
                {distance(trip.distanceM)} in {Math.round(trip.durationS / 60)} minutes{trip.fuelUsedL !== null && `, ${num(trip.fuelUsedL, 1)} L of fuel used`}. <Link to={`/trips/${trip.id}`} className="font-semibold text-sign underline">Show trip</Link>
              </p>
            ) : (
              <p className="text-soft">A trip is recorded automatically after the first 100 metres.</p>
            )}
          </Panel>
          <Panel title="Last 10 minutes">
            <div className="grid gap-x-8 gap-y-6 md:grid-cols-2">
              <TimeChart title="Speed" unit="km/h" points={series((s) => s.speedKmh)} />
              <TimeChart title="Engine speed" unit="rpm" points={series((s) => s.rpm)} />
              <TimeChart title="Coolant temperature" unit="°C" decimals={1} points={series((s) => s.coolantTempC)} />
              <TimeChart title="Fuel" unit="%" decimals={1} points={series((s) => s.fuelPercent)} />
            </div>
          </Panel>
          <LinkDialog open={linking} onClose={() => setLinking(false)} state={state} vehicles={vehicles.data ?? []} suggestion={suggestion} />
        </>
      )}
    </Page>
  );
}

function LinkDialog({ open, onClose, state, vehicles, suggestion }: { open: boolean; onClose: () => void; state: LiveState; vehicles: Vehicle[]; suggestion: Vehicle | undefined }) {
  const { can } = useApp();
  const { say, fail } = useFeedback();
  const [vehicle, setVehicle] = useState("");
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState(false);
  const identifiable = Number(state.vehicleRef?.gameId ?? 0) > 0 && !!state.vehicleRef?.key;
  const chosen = vehicle || state.vehicle || suggestion?.id || "";
  const save = async (id: string) => {
    setBusy(true);
    try {
      await call("POST", `/sessions/${state.session}/vehicle`, { vehicleId: id, remember: !!id && remember });
      say(id ? "Vehicle linked" : "Link removed");
      onClose();
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  return (
    <Dialog title="Which fleet vehicle is this?" open={open} onClose={onClose}>
      <div className="grid gap-4">
        <p>The game reports the model {state.vehicleRef?.name ?? "without a name"}, but not which of your vehicles it is.</p>
        {!vehicles.length ? (
          <Notice tone="info">Add your vehicles under Fleet first.</Notice>
        ) : (
          <Select label="Fleet vehicle" value={chosen} onChange={(e) => setVehicle(e.target.value)} options={[["", "Not linked"], ...vehicles.map((v): [string, string] => [v.id, v.model ? `${v.label} (${v.model})` : v.label])]} hint={suggestion && !state.vehicle ? `${suggestion.label} was the same model before.` : undefined} />
        )}
        {can.plan && <Check label="Link it automatically next time" hint={identifiable ? "Applies only when the game reports exactly the same vehicle ID and model." : "The game gives this vehicle no unique ID, so it cannot be recognized."} checked={remember && identifiable} disabled={!identifiable} onChange={setRemember} />}
        <div className="flex justify-end gap-2">
          <Button onClick={onClose}>Cancel</Button>
          <Button tone="primary" busy={busy} onClick={() => void save(chosen)}>
            Save
          </Button>
        </div>
      </div>
    </Dialog>
  );
}
