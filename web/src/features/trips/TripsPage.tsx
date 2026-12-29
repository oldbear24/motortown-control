import { useState } from "react";
import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Empty, Input, Loaded, Page, Select, Status, Table, useFeedback } from "../../components/ui";
import { download, query } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { UNAVAILABLE, dateTime, distance, duration, num, parseTime, withUnit } from "../../lib/format";
import type { Trip, Vehicle } from "../../types";
import { Change, worst } from "../condition/ConditionView";

export function dayRange(from: string, to: string): { from: string; to: string } {
  const end = new Date(`${to}T00:00:00`);
  end.setDate(end.getDate() + 1); // the last day is included
  return { from: new Date(`${from}T00:00:00`).toISOString(), to: end.toISOString() };
}

export function localDay(daysAgo = 0): string {
  const d = new Date();
  d.setDate(d.getDate() - daysAgo);
  return new Date(d.getTime() - d.getTimezoneOffset() * 60_000).toISOString().slice(0, 10);
}

export default function TripsPage() {
  const { company, members, memberName } = useApp();
  const { fail } = useFeedback();
  const [filter, setFilter] = useState({ from: localDay(30), to: localDay(), driver: "" });
  const [limit, setLimit] = useState(50);
  const [busy, setBusy] = useState(false);
  const trips = useCollection<Trip>("trips", company.id, { sort: "-startedAt" });
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const range = filter.from && filter.to && filter.from <= filter.to ? dayRange(filter.from, filter.to) : null;
  const rows = (trips.data ?? [])
    .filter((t) => range && parseTime(t.startedAt) >= Date.parse(range.from) && parseTime(t.startedAt) < Date.parse(range.to) && (!filter.driver || t.driver === filter.driver))
    .sort((a, b) => parseTime(b.startedAt) - parseTime(a.startedAt));
  const save = async () => {
    if (!range) return;
    setBusy(true);
    await download(`/trips/export${query({ company: company.id, ...range, driver: filter.driver })}`, "trips.csv").catch(fail);
    setBusy(false);
  };
  return (
    <Page title="Trips" intro="Trips are recorded while a member drives with the Windows app, also without a connection." actions={<Button busy={busy} disabled={!rows.length} onClick={() => void save()}>Export CSV</Button>}>
      <div className="grid gap-3 sm:grid-cols-3">
        <Input label="From" type="date" value={filter.from} max={filter.to} onChange={(e) => setFilter({ ...filter, from: e.target.value })} />
        <Input label="To" type="date" value={filter.to} min={filter.from} onChange={(e) => setFilter({ ...filter, to: e.target.value })} />
        <Select label="Driver" value={filter.driver} onChange={(e) => setFilter({ ...filter, driver: e.target.value })} options={[["", "All drivers"], ...members.map((m): [string, string] => [m.user, memberName(m.user)])]} />
      </div>
      <Loaded query={trips}>
        {() =>
          !rows.length ? (
            <Empty title="No trips in this period">
              <p>A trip starts by itself once a vehicle has moved 100 metres.</p>
            </Empty>
          ) : (
            <>
              <Table caption="Trips" head={["Started", "Driver", "Vehicle", "Distance", "Time", "Fuel used", "Most worn tyre", "Income"]}>
                {rows.slice(0, limit).map((t) => (
                  <tr key={t.id}>
                    <td>
                      <Link to={`/trips/${t.id}`} className="font-semibold text-sign underline">{dateTime(t.startedAt.replace(" ", "T"), company.timezone)}</Link>
                      {t.state === "active" && <span className="block text-sm"><Status tone="good">In progress</Status></span>}
                    </td>
                    <td>{memberName(t.driver)}</td>
                    <td>{vehicles.data?.find((v) => v.id === t.vehicle)?.label ?? t.vehicleRef?.name ?? "Unknown"}</td>
                    <td>{t.distanceMethod === "speed_estimate" && "about "}{distance(t.distanceM)}</td>
                    <td>{duration(t.durationS)}</td>
                    <td>{t.energyUsedKwh !== null ? withUnit(t.energyUsedKwh, "kWh", 1) : withUnit(t.fuelUsedL, "L", 1)}</td>
                    <td><Change from={worst(t.condition, "start")} to={worst(t.condition, "end")} /></td>
                    <td>{t.earnings === null ? <span className="text-soft">{UNAVAILABLE}</span> : `${num(t.earnings)} ${company.currencyLabel}`}</td>
                  </tr>
                ))}
              </Table>
              {rows.length > limit && <Button className="justify-self-center" onClick={() => setLimit(limit + 50)}>Show more</Button>}
            </>
          )
        }
      </Loaded>
    </Page>
  );
}
