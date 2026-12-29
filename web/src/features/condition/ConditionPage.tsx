import { useState } from "react";
import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { Input, Loaded, Page } from "../../components/ui";
import { useCollection } from "../../lib/data";
import { parseTime } from "../../lib/format";
import type { Trip, Vehicle } from "../../types";
import { dayRange, localDay } from "../trips/TripsPage";
import { type ConditionTrip, ConditionView, tripDate } from "./ConditionView";

const iso = (t: string) => t.replace(" ", "T");

export default function ConditionPage() {
  const { company, memberName } = useApp();
  const trips = useCollection<Trip>("trips", company.id, { sort: "-startedAt" });
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const [days, setDays] = useState({ from: localDay(90), to: localDay() });
  const range = days.from && days.to && days.from <= days.to ? dayRange(days.from, days.to) : null;
  const list = (trips.data ?? [])
    .filter((t) => range && parseTime(t.startedAt) >= Date.parse(range.from) && parseTime(t.startedAt) < Date.parse(range.to))
    .map((t): ConditionTrip => {
      const linked = vehicles.data?.find((v) => v.id === t.vehicle);
      const model = t.vehicleRef?.name || "Unknown vehicle";
      return {
        id: t.id, startedAt: iso(t.startedAt), endedAt: iso(t.endedAt), distanceM: t.distanceM, condition: t.condition, vehicleRef: t.vehicleRef,
        vehicle: linked ? linked.id : `${t.vehicleRef?.key ?? model}/${t.driver}`, vehicleName: linked ? linked.label : `${model} of ${memberName(t.driver)}`,
      };
    });
  return (
    <Page title="Vehicle condition" intro="Tyre wear, engine damage and temperatures of every trip.">
      <div className="grid gap-3 sm:grid-cols-3">
        <Input label="From" type="date" value={days.from} max={days.to} onChange={(e) => setDays({ ...days, from: e.target.value })} />
        <Input label="To" type="date" value={days.to} min={days.from} onChange={(e) => setDays({ ...days, to: e.target.value })} />
      </div>
      <Loaded query={trips}>{() => <ConditionView trips={list} link={(t) => <Link to={`/trips/${t.id}`} className="font-semibold text-sign underline">{tripDate(t, company.timezone)}</Link>} />}</Loaded>
    </Page>
  );
}
