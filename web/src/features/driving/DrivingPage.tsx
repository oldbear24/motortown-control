import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Check, Dialog, Empty, Notice, Page, Panel, Select, Status, useFeedback } from "../../components/ui";
import { call, query } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, duration, num, parseTime } from "../../lib/format";
import { ageSeconds, describe, freshness } from "../../lib/freshness";
import type { LiveState, Metrics, Trip, Vehicle } from "../../types";
import { Dashboard, HistoryCharts, type HistoryPoint } from "./Dashboard";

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
    queryFn: () => call<{ points: HistoryPoint[] }>("GET", `/live/history${query({ agent: state?.agent, minutes: 10 })}`),
  });
  const fresh = state ? freshness(state, now, thresholds) : "lost";
  // Old readings are not shown as if they were current.
  const m: Partial<Metrics> = state && (fresh === "live" || fresh === "stale") ? state.metrics : blank;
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
          <p>{driver === user.id ? "Connect the Windows app on your gaming PC, turn on telemetry in the game and take the driver's seat." : "This member has not sent any driving data yet."}</p>
          {driver === user.id && <Link to="/agents" className="font-semibold text-sign underline">Connect my PC</Link>}
        </Empty>
      ) : (
        <>
          <Dashboard
            title={vehicle?.label ?? state.vehicleRef?.name ?? "Unknown vehicle"}
            subtitle={`${state.vehicleRef?.name ?? "Model not available"}${vehicle ? "" : ", not linked to a fleet vehicle"}`}
            m={m}
            status={
              <>
                <Status tone={fresh === "live" ? "good" : fresh === "stale" ? "warn" : "idle"}>{describe(state, now, thresholds)}</Status>
                {fresh !== "live" && <span className="text-soft">Last data {age(ageSeconds(state, now))}</span>}
                <Button onClick={() => setLinking(true)}>{vehicle ? "Change vehicle" : "Link vehicle"}</Button>
              </>
            }
          />
          <Panel title="Current trip">
            {trip ? (
              <p>
                {distance(trip.distanceM)} in {duration(trip.durationS)}{trip.fuelUsedL !== null && `, ${num(trip.fuelUsedL, 1)} L of fuel used`}. <Link to={`/trips/${trip.id}`} className="font-semibold text-sign underline">Show trip</Link>
              </p>
            ) : (
              <p className="text-soft">A trip is recorded automatically after the first 100 metres.</p>
            )}
          </Panel>
          <HistoryCharts points={history.data?.points ?? []} />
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
