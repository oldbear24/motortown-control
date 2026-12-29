import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Check, Panel, Table } from "../../components/ui";
import { call, query } from "../../lib/api";
import { UNAVAILABLE, dateTime, distance, num } from "../../lib/format";
import { type Account, type Accounts, income, kindText, profit, profitPerHour } from "./accounts";

interface Props {
  from: string;
  to: string;
  driver: string;
  vehicle: string;
  vehicleName: (id: string) => string;
}

/** What every vehicle earned and cost, fuel prices, and the changes of the balance behind it. */
export function AccountsPanel({ from, to, driver, vehicle, vehicleName }: Props) {
  const { company, memberName } = useApp();
  const [all, setAll] = useState(false);
  const data = useQuery({
    queryKey: ["accounts", company.id, from, to, driver, vehicle],
    enabled: !!from && !!to,
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
    queryFn: () => call<Accounts>("GET", `/accounts${query({ company: company.id, from, to, driver, vehicle })}`),
  }).data;
  if (!data?.vehicles.length) return null;
  const money = (v: number | null | undefined, decimals = 0) => (v == null ? UNAVAILABLE : `${num(v, decimals)} ${company.currencyLabel}`.trim());
  const nameOf = (a: Pick<Account, "vehicle" | "model">) => (a.vehicle ? vehicleName(a.vehicle) : a.model || "Unknown vehicle");
  const known = data.vehicles.filter((a) => a.money);
  const rows = [...data.vehicles].sort((a, b) => (profit(b, all) ?? Number.NEGATIVE_INFINITY) - (profit(a, all) ?? Number.NEGATIVE_INFINITY) || b.distanceM - a.distanceM);
  const other = known.some((a) => (a.money?.other ?? 0) > 0);
  return (
    <>
      <Panel title="Profit by vehicle">
        {!known.length ? (
          <p className="max-w-prose text-soft">The balance of the drivers is not known in this period. Turn on <strong>Send my money balance too</strong> in the Windows app, under Connection, and restart the app.</p>
        ) : (
          <>
            <Table caption="Profit by vehicle" head={["Vehicle", "Distance", "Income", "Fuel", "Tolls and fines", "Repairs", ...(other ? ["Other purchases"] : []), "Profit", "Per hour"]}>
              {rows.map((a) => {
                const left = profit(a, all);
                return (
                  <tr key={a.vehicle || a.model}>
                    <td><strong className="block">{nameOf(a)}</strong>{!a.vehicle && <span className="text-sm text-soft">Not linked to the fleet</span>}</td>
                    <td>{distance(a.distanceM)}{a.money && a.moneyTrips < a.trips && <span className="block text-sm text-soft">Money known for {a.moneyTrips} of {a.trips} trips</span>}</td>
                    {!a.money ? <td colSpan={other ? 7 : 6} className="text-soft">The balance was not visible</td> : (
                      <>
                        <td>{money(income(a))}</td>
                        <td>{money(a.money.fuel)}</td>
                        <td>{money(a.money.road)}</td>
                        <td>{money(a.money.repair)}</td>
                        {other && <td>{money(a.money.other)}</td>}
                        <td className={left !== null && left < 0 ? "font-bold text-bad" : "font-bold"}>{money(left)}</td>
                        <td>{money(profitPerHour(a, all))}</td>
                      </>
                    )}
                  </tr>
                );
              })}
            </Table>
            {other && <div className="mt-4"><Check label="Also subtract other purchases" hint="They could be parts for this vehicle, but also a new vehicle or a house. The game does not say." checked={all} onChange={setAll} /></div>}
            <p className="mt-3 text-sm text-soft">Estimated: the game reports no payments, so this follows from the balance. A drop counts as fuel when the tank was filled at that moment, as a repair when damage or wear went down, and as a toll or fine when the vehicle was driving.</p>
          </>
        )}
      </Panel>
      {data.stations.length > 0 && (
        <Panel title="Fuel prices">
          <Table caption="Fuel prices" head={["Where", "Average price", "Last price", "Filled up", "Visits", "Last visit"]}>
            {data.stations.map((s) => {
              const unit = s.electric ? "kWh" : "L";
              return (
                <tr key={`${s.place}${s.electric}`}>
                  <td><strong>{s.place || "Unknown place"}</strong></td>
                  <td className="font-bold">{money(s.paid / s.amount, 2)} per {unit}</td>
                  <td>{money(s.last, 2)}</td>
                  <td>{num(s.amount)} {unit}</td>
                  <td>{s.visits}</td>
                  <td>{dateTime(s.lastAt.replace(" ", "T"), company.timezone)}</td>
                </tr>
              );
            })}
          </Table>
        </Panel>
      )}
      {data.latest.length > 0 && (
        <Panel>
          <details>
            <summary className="font-bold">Latest changes of the balance</summary>
            <Table caption="Latest changes of the balance" head={["Date", "Driver", "Vehicle", "What for", "Amount"]}>
              {data.latest.map((x) => {
                const [text, sign] = kindText[x.kind];
                return (
                  <tr key={x.id}>
                    <td>{dateTime(x.at.replace(" ", "T"), company.timezone)}</td>
                    <td>{memberName(x.driver)}</td>
                    <td>{nameOf(x)}</td>
                    <td>{text}{x.fuelL !== null && `, ${num(x.fuelL)} L`}{x.energyKwh !== null && `, ${num(x.energyKwh)} kWh`}{x.place && <span className="block text-sm text-soft">{x.place}</span>}</td>
                    <td className="font-bold">{sign}{money(x.amount)}</td>
                  </tr>
                );
              })}
            </Table>
          </details>
        </Panel>
      )}
    </>
  );
}
