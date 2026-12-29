import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Empty, Loaded, Page, Select, Table, Tabs, cx } from "../../components/ui";
import { call, query } from "../../lib/api";
import { UNAVAILABLE, distance, duration, num } from "../../lib/format";
import type { Rank } from "../../types";

type Period = "week" | "last" | "month" | "year";
const periods: [Period, string][] = [["week", "This week"], ["last", "Last week"], ["month", "This month"], ["year", "This year"]];

/** Calendar periods in the time zone of this device. Weeks start on Monday. */
export function periodRange(p: Period, now = new Date()): { from: string; to: string } {
  const day = (offset: number) => new Date(now.getFullYear(), now.getMonth(), now.getDate() + offset);
  const monday = -((now.getDay() + 6) % 7);
  const [from, to] = p === "week" ? [day(monday), day(1)] : p === "last" ? [day(monday - 7), day(monday)] : p === "month" ? [new Date(now.getFullYear(), now.getMonth(), 1), day(1)] : [new Date(now.getFullYear(), 0, 1), day(1)];
  return { from: from.toISOString(), to: to.toISOString() };
}

interface Measure {
  key: keyof Rank;
  label: string;
  text: (r: Rank) => string | null;
  /** Fewer is better. */
  low?: boolean;
}
const per = (v: number | null, unit: string, decimals = 1) => (v === null ? null : `${num(v, decimals)} ${unit}`);
export const measures: Measure[] = [
  { key: "distanceM", label: "Distance", text: (r) => distance(r.distanceM) },
  { key: "deliveredKg", label: "Delivered cargo", text: (r) => (r.deliveries ? `${num(r.deliveredKg / 1000, 1)} t` : "None") },
  { key: "jobs", label: "Jobs done", text: (r) => String(r.jobs) },
  { key: "hardPer100Km", label: "Calmest driving", text: (r) => per(r.hardPer100Km, "hard moments per 100 km"), low: true },
  { key: "fuelPer100Km", label: "Least fuel", text: (r) => per(r.fuelPer100Km, "L per 100 km"), low: true },
  { key: "fuelPer100Tkm", label: "Least fuel for the cargo", text: (r) => per(r.fuelPer100Tkm, "L per 100 tonne-km"), low: true },
  { key: "speedingShare", label: "Keeps the speed limit", text: (r) => (r.speedingShare === null ? null : `${num(r.speedingShare * 100)} % over the limit`), low: true },
];

/** Best first. Drivers without a value come last and get no place. */
export function rank(list: Rank[], m: Measure): { r: Rank; place: number | null }[] {
  const value = (r: Rank) => r[m.key] as number | null;
  const known = list.filter((r) => value(r) !== null).sort((a, b) => ((value(a) as number) - (value(b) as number)) * (m.low ? 1 : -1));
  return [...known.map((r) => ({ r, place: known.findIndex((x) => value(x) === value(r)) + 1 })), ...list.filter((r) => value(r) === null).map((r) => ({ r, place: null }))];
}

export default function RankingPage() {
  const { company, user, memberName } = useApp();
  const [period, setPeriod] = useState<Period>("week");
  const [key, setKey] = useState<keyof Rank>("distanceM");
  const m = measures.find((x) => x.key === key) ?? (measures[0] as Measure);
  const ranking = useQuery({
    queryKey: ["ranking", company.id, period],
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
    queryFn: async () => (await call<{ drivers: Rank[] }>("GET", `/ranking${query({ company: company.id, ...periodRange(period) })}`)).drivers,
  });
  return (
    <Page title="Ranking">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <Tabs label="Period" value={period} options={periods} onChange={setPeriod} />
        <div className="w-64"><Select label="Ranked by" value={key} onChange={(e) => setKey(e.target.value as keyof Rank)} options={measures.map((x) => [x.key, x.label])} /></div>
      </div>
      <Loaded query={ranking}>
        {(list) =>
          !list.length ? (
            <Empty title="Nobody has driven in this period"><p>Choose a longer period.</p></Empty>
          ) : (
            <>
              <ol className="grid gap-2">
                {rank(list, m).map(({ r, place }) => (
                  <li key={r.driver} className={cx("grid grid-cols-[2.5rem_1fr_auto] items-center gap-3 rounded-lg border px-4 py-3", r.driver === user.id ? "border-sign bg-sign-soft" : "border-line bg-surface")}>
                    <span className="text-2xl font-extrabold">{place ?? "–"}</span>
                    <strong className="truncate text-lg">{memberName(r.driver)}</strong>
                    <span className={cx("text-right", place === null && "text-soft")}>{m.text(r) ?? UNAVAILABLE}</span>
                  </li>
                ))}
              </ol>
              <Table caption="All values" head={["Driver", "Trips", "Distance", "Driving time", "Delivered", "Jobs", "Fuel per 100 km", "Hard moments per 100 km", "Over the limit"]}>
                {list.map((r) => (
                  <tr key={r.driver}>
                    <td><strong>{memberName(r.driver)}</strong></td>
                    <td>{r.trips}</td>
                    <td>{distance(r.distanceM)}</td>
                    <td>{duration(r.movingS)}</td>
                    <td>{num(r.deliveredKg / 1000, 1)} t</td>
                    <td>{r.jobs}</td>
                    <td>{per(r.fuelPer100Km, "L") ?? UNAVAILABLE}</td>
                    <td>{num(r.hardPer100Km, 1) ?? UNAVAILABLE}</td>
                    <td>{r.speedingShare === null ? UNAVAILABLE : `${num(r.speedingShare * 100)} %`}</td>
                  </tr>
                ))}
              </Table>
              <p className="text-sm text-soft">Hard moments are braking and turns with more than 0.4 g. Style and speed limit count only while the player drives, not the autopilot, and the style needs at least 5 km.</p>
            </>
          )
        }
      </Loaded>
    </Page>
  );
}
