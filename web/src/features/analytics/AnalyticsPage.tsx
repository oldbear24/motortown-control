import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { DayBars } from "../../components/charts";
import { Empty, Input, Loaded, Page, Panel, Select, Table } from "../../components/ui";
import { call, query } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { UNAVAILABLE, distance, duration, num, withUnit } from "../../lib/format";
import type { Vehicle } from "../../types";
import { dayRange, localDay } from "../trips/TripsPage";
import { AccountsPanel } from "./AccountsPanel";
import { EarningsPanel } from "./EarningsPanel";

interface Known {
  total: number | null;
  trips: number;
}
interface Rollup {
  key: string;
  trips: number;
  durationS: number;
  movingS: number;
  distanceM: Known;
  estimatedDistanceTrips: number;
  fuelUsedL: Known;
  energyUsedKwh: Known;
  earnings: Known;
  costs: Known;
  earningsPerHour: number | null;
}
interface Summary {
  total: Rollup;
  days: Rollup[];
  drivers: Rollup[];
  vehicles: Rollup[];
  timezone: string;
  truncated: boolean;
}

export default function AnalyticsPage() {
  const { company, members, memberName } = useApp();
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const [f, setF] = useState({ from: localDay(29), to: localDay(), driver: "", vehicle: "" });
  const valid = !!f.from && !!f.to && f.from <= f.to;
  const summary = useQuery({
    queryKey: ["analytics", company.id, f],
    enabled: valid,
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
    queryFn: () => call<Summary>("GET", `/analytics/summary${query({ company: company.id, ...dayRange(f.from, f.to), driver: f.driver, vehicle: f.vehicle })}`),
  });
  const vehicleName = (id: string) => (id ? (vehicles.data?.find((v) => v.id === id)?.label ?? "Deleted vehicle") : "Not linked");
  const money = (v: number | null) => (v === null ? UNAVAILABLE : `${num(v)} ${company.currencyLabel}`);
  const coverage = (k: Known, n: number) => (k.trips === n ? "All trips" : `${k.trips} of ${n} trips`);
  return (
    <Page title="Analytics">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Input label="From" type="date" value={f.from} max={f.to} onChange={(e) => setF({ ...f, from: e.target.value })} />
        <Input label="To" type="date" value={f.to} min={f.from} onChange={(e) => setF({ ...f, to: e.target.value })} />
        <Select label="Driver" value={f.driver} onChange={(e) => setF({ ...f, driver: e.target.value })} options={[["", "All drivers"], ...members.map((m): [string, string] => [m.user, memberName(m.user)])]} />
        <Select label="Vehicle" value={f.vehicle} onChange={(e) => setF({ ...f, vehicle: e.target.value })} options={[["", "All vehicles"], ...(vehicles.data ?? []).map((v): [string, string] => [v.id, v.label])]} />
      </div>
      <Loaded query={summary}>
        {(s) =>
          !s.total.trips ? (
            <Empty title="No trips in this period">
              <p>Choose a longer period or another driver.</p>
            </Empty>
          ) : (
            <>
              <Panel>
                <dl className="grid grid-cols-2 gap-x-8 gap-y-5 lg:grid-cols-4 [&_dd]:text-2xl [&_dd]:font-bold [&_dt]:text-soft">
                  <div><dt>Distance</dt><dd>{distance(s.total.distanceM.total)}</dd><p className="text-sm text-soft">{s.total.estimatedDistanceTrips ? `${s.total.estimatedDistanceTrips} trips estimated from speed` : coverage(s.total.distanceM, s.total.trips)}</p></div>
                  <div><dt>Driving time</dt><dd>{duration(s.total.movingS)}</dd><p className="text-sm text-soft">{s.total.trips} trips</p></div>
                  <div><dt>Fuel used</dt><dd>{withUnit(s.total.fuelUsedL.total, "L", 1)}</dd><p className="text-sm text-soft">{coverage(s.total.fuelUsedL, s.total.trips)}</p></div>
                  <div><dt>Income per hour</dt><dd>{money(s.total.earningsPerHour)}</dd><p className="text-sm text-soft">Income known for {s.total.earnings.trips} of {s.total.trips} trips</p></div>
                </dl>
              </Panel>
              <Panel>
                <DayBars title="Distance per day" unit="km" decimals={1} days={s.days.map((d) => ({ day: d.key, value: d.distanceM.total === null ? null : d.distanceM.total / 1000 }))} />
              </Panel>
              {(
                [
                  ["By driver", s.drivers, memberName],
                  ["By vehicle", s.vehicles, vehicleName],
                ] as const
              ).map(([title, list, name]) => (
                <Panel key={title} title={title}>
                  <Table caption={title} head={["Name", "Trips", "Distance", "Driving time", "Fuel used", "Income"]}>
                    {[...list].sort((a, b) => (b.distanceM.total ?? 0) - (a.distanceM.total ?? 0)).map((r) => (
                      <tr key={r.key}>
                        <td><strong>{name(r.key)}</strong></td>
                        <td>{r.trips}</td>
                        <td>{distance(r.distanceM.total)}</td>
                        <td>{duration(r.movingS)}</td>
                        <td>{withUnit(r.fuelUsedL.total, "L", 1)}</td>
                        <td>{money(r.earnings.total)}</td>
                      </tr>
                    ))}
                  </Table>
                </Panel>
              ))}
              <AccountsPanel {...dayRange(f.from, f.to)} driver={f.driver} vehicle={f.vehicle} vehicleName={vehicleName} />
              <EarningsPanel {...dayRange(f.from, f.to)} />
              <p className="text-sm text-soft">Days follow the time zone {s.timezone}. Income and costs are amounts your members entered; trips without an amount are left out instead of counting as zero.{s.truncated && " Only the first 20,000 trips are included. Choose a shorter period."}</p>
            </>
          )
        }
      </Loaded>
    </Page>
  );
}
