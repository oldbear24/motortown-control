import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Dialog, Empty, Page, Panel, Select, Status } from "../../components/ui";
import { call, query } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, duration, num, parseTime } from "../../lib/format";
import { ageSeconds, describe, freshness } from "../../lib/freshness";
import type { LiveState, Metrics, Order, Position, Trip, Vehicle } from "../../types";
import { LinkForm } from "../fleet/LinkForm";
import { Dashboard } from "./Dashboard";
import { jobText, progress } from "../jobs/jobs";
import { History } from "./History";
import { Warnings } from "./Warnings";

const blank = {} as Partial<Metrics>;

export default function DrivingPage() {
  const { company, user, members, thresholds, memberName, can } = useApp();
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const now = useNow();
  const [driver, setDriver] = useState(user.id);
  const [linking, setLinking] = useState(false);
  const navigate = useNavigate();
  const orders = useCollection<Order>("orders", company.id);
  const job = orders.data?.find((o) => o.status === "taken" && o.assignee === driver);
  const trips = useCollection<Trip>("trips", company.id, { filter: 'state = "active"' });
  // Somebody may run several agents: show the one with the newest data.
  const state = useMemo(() => (live.data ?? []).filter((s) => s.driver === driver).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0], [live.data, driver]);
  const history = useQuery({
    queryKey: ["history", state?.agent],
    enabled: !!state,
    refetchInterval: 5000,
    queryFn: async () => (await call<{ points: { at: string; sample: Metrics & { position: Position | null } }[] }>("GET", `/live/history${query({ agent: state?.agent, minutes: 10 })}`)).points.map((p) => ({ at: p.at, metrics: p.sample, position: p.sample.position })),
  });
  const fresh = state ? freshness(state, now, thresholds) : "lost";
  // Old readings are not shown as if they were current.
  const m: Partial<Metrics> = state && (fresh === "live" || fresh === "stale") ? state.metrics : blank;
  const vehicle = vehicles.data?.find((v) => v.id === state?.vehicle);
  const trip = trips.data?.find((t) => t.session === state?.session);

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
          <Warnings list={m === blank ? null : state.warnings} />
          {job && (
            <Panel title={driver === user.id ? "My job" : "Job"} actions={<Link to="/jobs" className="font-semibold text-sign underline">All jobs</Link>}>
              <p className="font-semibold">{jobText(job)}</p>
              <p className="text-soft">{progress(job)}</p>
            </Panel>
          )}
          <Dashboard
            rangeM={m === blank ? null : state.rangeM}
            cargoName={job?.loadedAt ? job.cargoName : undefined}
            title={vehicle?.label ?? state.vehicleRef?.name ?? "Unknown vehicle"}
            subtitle={`${state.vehicleRef?.name ?? "Model not available"}${vehicle ? "" : ", not linked to a fleet vehicle"}`}
            m={m}
            vehicle={state.vehicleRef}
            position={m === blank ? null : state.position}
            status={
              <>
                <Status tone={fresh === "live" ? "good" : fresh === "stale" ? "warn" : "idle"}>{describe(state, now, thresholds)}</Status>
                {fresh !== "live" && <span className="text-soft">Last data {age(ageSeconds(state, now))}</span>}
                <Button onClick={() => navigate(`/cockpit${driver === user.id ? "" : `?driver=${driver}`}`)}>Second screen</Button>
                {(driver === user.id || can.plan) && <Button onClick={() => setLinking(true)}>{vehicle ? "Change vehicle" : "Link vehicle"}</Button>}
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
          <History title="Last 10 minutes" points={history.data ?? []} />
          <Dialog title="Which fleet vehicle is this?" open={linking} onClose={() => setLinking(false)}>
            <LinkForm onClose={() => setLinking(false)} drive={state} vehicles={vehicles.data ?? []} />
          </Dialog>
        </>
      )}
    </Page>
  );
}
