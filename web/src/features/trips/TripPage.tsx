import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Dialog, Input, Loaded, Notice, Page, Panel, TextArea, useFeedback } from "../../components/ui";
import { call, pb } from "../../lib/api";
import { UNAVAILABLE, dateTime, distance, duration, num, parseTime, withUnit } from "../../lib/format";
import { useCollection } from "../../lib/data";
import type { Handling, TrackPoint, Trip, Vehicle } from "../../types";
import { Change, worst } from "../condition/ConditionView";
import { History } from "../driving/History";
import { TripStatsPanel } from "../driving/TripStats";
import { LinkForm } from "../fleet/LinkForm";
import { WorldMapView, useWorldMap } from "../map/WorldMapView";
import type { XY } from "../map/worldMap";
import { useMapLayers } from "../map/useMapLayers";
import { parseOptional } from "../routes/stops";
import { methodText, segments } from "./track";

const none: TrackPoint[] = [];

export default function TripPage() {
  const { id = "" } = useParams();
  const trip = useQuery({ queryKey: ["trip", id], queryFn: () => pb.collection("trips").getOne<Trip>(id), refetchInterval: (q) => (q.state.data?.state === "active" ? 15_000 : false) });
  return <Loaded query={trip}>{(t) => <Details key={t.id} trip={t} />}</Loaded>;
}

function Details({ trip }: { trip: Trip }) {
  const { company, user, can, memberName } = useApp();
  const { say, fail, confirm } = useFeedback();
  const navigate = useNavigate();
  const client = useQueryClient();
  const [map, setMap] = useWorldMap();
  useMapLayers(map, { places: true, roads: true }, false);
  const track = useQuery({ queryKey: ["track", trip.id, trip.updated], placeholderData: (old) => old, queryFn: () => call<{ points: TrackPoint[]; pointsExpired: boolean }>("GET", `/trips/${trip.id}/track`) });
  // Loading takes place before the vehicle moves, so the time before the trip counts too.
  const cargo = useQuery({
    queryKey: ["handlings", trip.id, trip.updated],
    placeholderData: (old) => old,
    queryFn: () => {
      const from = new Date(parseTime(trip.startedAt) - 1_800_000).toISOString().replace("T", " ");
      const to = new Date(parseTime(trip.endedAt) + 600_000).toISOString().replace("T", " ");
      return pb.collection("handlings").getFullList<Handling>({ filter: pb.filter("session = {:s} && at >= {:from} && at <= {:to}", { s: trip.session, from, to }), sort: "at" });
    },
  });
  const parts = useMemo(() => segments(track.data?.points ?? []), [track.data]);
  useEffect(() => {
    map?.setTrail(parts);
    if (parts.length) map?.fit(parts.flat(), 0);
  }, [map, parts]);
  const onMoment = useCallback((p: XY | null, other: XY | null) => {
    map?.setCursor(p, other);
    if (p) map?.reveal(p);
  }, [map]);
  const recent = useQuery({ queryKey: ["compare-with", company.id], staleTime: 60_000, queryFn: async () => (await pb.collection("trips").getList<Trip>(1, 100, { filter: pb.filter("company = {:c} && distanceM > 500", { c: company.id }), sort: "-startedAt", fields: "id,driver,startedAt,distanceM,vehicleRef" })).items });
  const others = useMemo(() => ({
    options: (recent.data ?? []).filter((t) => t.id !== trip.id).map((t): [string, string] => [t.id, `${memberName(t.driver)}, ${dateTime(t.startedAt.replace(" ", "T"), company.timezone)}, ${distance(t.distanceM)}`]),
    load: async (other: string) => (await call<{ points: TrackPoint[] }>("GET", `/trips/${other}/track`)).points,
  }), [recent.data, trip.id, memberName, company.timezone]);
  const [form, setForm] = useState({ earnings: trip.earnings === null ? "" : String(trip.earnings), costs: trip.costs === null ? "" : String(trip.costs), notes: trip.notes });
  const [busy, setBusy] = useState(false);
  const mine = trip.driver === user.id;
  const [linking, setLinking] = useState(false);
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const vehicle = vehicles.data?.find((v) => v.id === trip.vehicle);
  const save = async () => {
    setBusy(true);
    try {
      await call("PATCH", `/trips/${trip.id}`, { earnings: parseOptional(form.earnings), costs: parseOptional(form.costs), notes: form.notes });
      await client.invalidateQueries({ queryKey: ["trip", trip.id] });
      say("Trip saved");
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  const remove = async () => {
    if (!(await confirm({ title: "Delete this trip?", body: "The summary and the recorded track are deleted for everybody. This cannot be undone.", action: "Delete trip" }))) return;
    try {
      await pb.collection("trips").delete(trip.id);
      say("Trip deleted");
      navigate("/trips");
    } catch (e) {
      fail(e);
    }
  };
  const q = trip.quality;
  const remarks = [
    trip.distanceMethod === "speed_estimate" && "The distance is estimated from the speed, because no positions were available.",
    q && q.gapSeconds > 0 && `Data is missing for ${duration(q.gapSeconds)}.`,
    q && q.positionJumps > 0 && `${q.positionJumps} position jumps, such as a respawn or tow, were not counted as distance.`,
    q && q.refuels > 0 && `Refuelled ${q.refuels} times. This is not counted as negative consumption.`,
    q && q.fuelAnomalies > 0 && "A sudden drop of the fuel level was not counted as consumption.",
  ].filter(Boolean);

  return (
    <Page title={`Trip of ${memberName(trip.driver)}`} intro={`${dateTime(trip.startedAt.replace(" ", "T"), company.timezone)}, ${vehicle?.label ?? trip.vehicleRef?.name ?? "unknown vehicle"}`} actions={<>{(mine || can.plan) && <Button onClick={() => setLinking(true)}>{vehicle ? "Change vehicle" : "Link vehicle"}</Button>}<Link to="/trips" className="font-semibold text-sign underline">All trips</Link></>}>
      <div className="h-80 overflow-hidden rounded-lg border border-line sm:h-96">
        <WorldMapView onReady={setMap} label="Map with the recorded track" />
      </div>
      {track.data?.pointsExpired && <Notice tone="info">The detailed track was removed after the retention period. The summary is kept.</Notice>}
      <Panel>
        <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-4 [&_dd]:text-xl [&_dd]:font-bold [&_dt]:text-sm [&_dt]:text-soft">
          <div><dt>Distance</dt><dd>{distance(trip.distanceM)}</dd><p className="text-sm text-soft">{methodText[trip.distanceMethod]}</p></div>
          <div><dt>Duration</dt><dd>{duration(trip.durationS)}</dd><p className="text-sm text-soft">{duration(trip.movingS)} moving</p></div>
          <div><dt>Average while moving</dt><dd>{withUnit(trip.avgMovingSpeedKmh, "km/h")}</dd><p className="text-sm text-soft">Highest {withUnit(trip.maxSpeedKmh, "km/h")}</p></div>
          <div><dt>{trip.energyUsedKwh !== null ? "Energy used" : "Fuel used"}</dt><dd>{trip.energyUsedKwh !== null ? withUnit(trip.energyUsedKwh, "kWh", 1) : withUnit(trip.fuelUsedL, "L", 1)}</dd></div>
          <div><dt>Most worn tyre</dt><dd><Change from={worst(trip.condition, "start")} to={worst(trip.condition, "end")} /></dd></div>
          <div><dt>Engine damage</dt><dd><Change from={trip.condition?.engineStart ?? null} to={trip.condition?.engineEnd ?? null} /></dd></div>
          <div><dt>Highest coolant temperature</dt><dd>{withUnit(trip.condition?.maxCoolantC, "°C")}</dd></div>
          <div><dt>Hottest brake</dt><dd>{withUnit(trip.condition?.maxBrakeC, "°C")}</dd><p className="text-sm text-soft">Hottest tyre {withUnit(trip.condition?.maxTireC, "°C")}</p></div>
        </dl>
        {remarks.length > 0 && <ul className="mt-4 grid gap-1 border-t border-line pt-3 text-sm text-soft">{remarks.map((r) => <li key={String(r)}>{r}</li>)}</ul>}
      </Panel>
      <Panel title="Consumption and driving style">
        <TripStatsPanel trip={trip} currency={company.currencyLabel} />
        {!!cargo.data?.length && (
          <ul className="mt-4 grid gap-1 border-t border-line pt-3">
            {cargo.data.map((h) => <li key={h.id}><strong>{h.kg > 0 ? "Loaded" : "Unloaded"} {num(Math.abs(h.kg) / 1000, 2)} t</strong>{h.siteName && ` at ${h.siteName}`}{!!h.paid && `, your balance rose by ${num(h.paid)} ${company.currencyLabel}`.trimEnd()} <span className="text-soft">{new Date(h.at.replace(" ", "T")).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" })}</span></li>)}
          </ul>
        )}
      </Panel>
      <History title="During the trip" points={track.data?.points ?? none} vehicle={trip.vehicleRef} onMoment={onMoment} others={others} />
      <Panel title="Income and notes">
        {mine || can.plan ? (
          <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
            <p className="text-soft">The game does not report what a trip earned. Enter the amount yourself, or leave it empty.{trip.balanceChange !== null && ` Your balance changed by ${num(trip.balanceChange)} during the trip, which includes all other income and purchases.`}</p>
            <div className="grid gap-4 sm:grid-cols-2">
              <Input label={`Income${company.currencyLabel ? ` (${company.currencyLabel})` : ""}`} inputMode="decimal" value={form.earnings} onChange={(e) => setForm({ ...form, earnings: e.target.value })} />
              <Input label={`Costs${company.currencyLabel ? ` (${company.currencyLabel})` : ""}`} inputMode="decimal" value={form.costs} onChange={(e) => setForm({ ...form, costs: e.target.value })} />
            </div>
            <TextArea label="Notes" maxLength={2000} value={form.notes} onChange={(e) => setForm({ ...form, notes: e.target.value })} />
            <div className="flex flex-wrap justify-between gap-2">
              {mine || can.manage ? <Button tone="remove" onClick={() => void remove()}>Delete trip</Button> : <span />}
              <Button tone="primary" type="submit" busy={busy}>Save trip</Button>
            </div>
          </form>
        ) : (
          <p>{trip.earnings === null ? `Income: ${UNAVAILABLE.toLowerCase()}` : `Income: ${num(trip.earnings)} ${company.currencyLabel}`}{trip.notes && `. ${trip.notes}`}</p>
        )}
      </Panel>
      <Dialog title="Which fleet vehicle was this?" open={linking} onClose={() => setLinking(false)}>
        <LinkForm drive={trip} vehicles={vehicles.data ?? []} onClose={() => { setLinking(false); void client.invalidateQueries({ queryKey: ["trip", trip.id] }); }} />
      </Dialog>
    </Page>
  );
}
