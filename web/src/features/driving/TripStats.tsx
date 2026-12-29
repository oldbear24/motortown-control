import type { ReactNode } from "react";
import { UNAVAILABLE, duration, num, withUnit } from "../../lib/format";
import type { Trip } from "../../types";

type Facts = Pick<Trip, "distanceM" | "fuelUsedL" | "energyUsedKwh"> & { stats?: Trip["stats"] | undefined; balanceChange?: number | null };

export const per100Km = (amount: number | null, metres: number | null) => (amount === null || !metres || metres < 1000 ? null : (amount / metres) * 100_000);

/** Consumption, driving style and performance of one trip. */
export function TripStatsPanel({ trip, currency = "" }: { trip: Facts; currency?: string }) {
  const s = trip.stats;
  const electric = trip.energyUsedKwh !== null;
  const used = electric ? trip.energyUsedKwh : trip.fuelUsedL;
  const unit = electric ? "kWh" : "L";
  const rows: [string, string, ReactNode?][] = [[`${electric ? "Energy" : "Fuel"} for 100 km`, withUnit(per100Km(used, trip.distanceM), unit, 1)]];
  if (s) {
    rows.push(
      [`${electric ? "Energy" : "Fuel"} for 100 tonne-km`, s.tonneKm && used !== null ? withUnit((used / s.tonneKm) * 100, unit, 1) : UNAVAILABLE, s.tonneKm === 0 ? "Without cargo" : s.tonneKm ? `${num(s.tonneKm, 1)} tonne-km` : undefined],
      ["Hard braking", `${s.hardBrakes} times`],
      ["Sharp turns", s.sharpTurns === null ? UNAVAILABLE : `${s.sharpTurns} times`],
      ["Over the speed limit", s.limitS ? `${num((s.speedingS / s.limitS) * 100)} % of the time` : UNAVAILABLE],
      ["Engine running while standing", duration(s.idleS)],
      ["Autopilot", s.autopilotS ? duration(s.autopilotS) : "Not used", s.autopilotS && s.styleM < 1 ? "The driving style is not rated" : undefined],
      ["0 to 100 km/h", s.zeroTo100S === null ? "Not reached from a stop" : `about ${num(s.zeroTo100S, 1)} s`],
      ["Braking from 100 km/h", s.brake100M === null ? "Not braked to a stop" : `about ${num(s.brake100M)} m`],
    );
  }
  if (s?.earned != null) rows.push(["Income", `${num(s.earned)} ${currency}`.trim(), `From the balance. Spent: ${num(s.spent ?? 0)}`]);
  else if (trip.balanceChange != null) rows.push(["Change of your money", `${trip.balanceChange > 0 ? "+" : ""}${num(trip.balanceChange)} ${currency}`.trim(), "Includes purchases"]);
  return (
    <dl className="grid grid-cols-2 gap-x-8 gap-y-4 sm:grid-cols-3 lg:grid-cols-4 [&_dd]:font-semibold [&_dt]:text-sm [&_dt]:text-soft">
      {rows.map(([k, v, note]) => (
        <div key={k}>
          <dt>{k}</dt>
          <dd>{v}</dd>
          {note && <p className="text-sm text-soft">{note}</p>}
        </div>
      ))}
    </dl>
  );
}
