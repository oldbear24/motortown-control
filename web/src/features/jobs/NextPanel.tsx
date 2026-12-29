import { useMemo, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Panel, Select, Tabs, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { distance, minutes, num, parseTime } from "../../lib/format";
import type { LiveState, Order } from "../../types";
import { useEarnings } from "../analytics/earnings";
import { useEconomy } from "../production/economy";
import { dayRange, localDay } from "../trips/TripsPage";
import { createJobs, useDistances } from "./JobsPage";
import { type By, type Suggestion, candidates, onward, rate } from "./next";

/** Suggests a transport from where the driver is. */
export function NextPanel({ open }: { open: Order[] }) {
  const { company, user, can } = useApp();
  const { say, fail } = useFeedback();
  const { economy } = useEconomy(company.id);
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const [start, setStart] = useState("");
  const [by, setBy] = useState<By>("share");
  const [busy, setBusy] = useState("");
  const [all, setAll] = useState(false);
  const own = useMemo(() => (live.data ?? []).filter((s) => s.driver === user.id && s.position).sort((a, b) => parseTime(b.observedAt) - parseTime(a.observedAt))[0]?.position ?? null, [live.data, user.id]);
  const towns = useMemo(() => (economy?.places ?? []).filter((p) => p.kind === "town"), [economy]);
  const place = towns.find((t) => t.name === start) ?? own ?? towns[0];
  // Rounded, so that a moving vehicle does not ask for new distances every second.
  const x = place && Math.round(place.x / 200) * 200;
  const y = place && Math.round(place.y / 200) * 200;
  const list = useMemo(() => (x === undefined || y === undefined ? [] : candidates({ x, y }, open, economy)), [x, y, open, economy]);
  const ways = useDistances(company.id, x === undefined || y === undefined ? [] : list.flatMap((c): [number, number, number, number][] => [[x, y, c.from.x, c.from.y], [c.from.x, c.from.y, c.to.x, c.to.y]]), list.flatMap(() => [false, true]));
  const period = useMemo(() => dayRange(localDay(89), localDay()), []);
  const earned = useEarnings(company.id, period.from, period.to).data ?? [];
  const best = ways.data?.length === list.length * 2 ? rate(list, ways.data, earned, by) : [];
  const money = best.some((s) => s.paidPerKm !== null);
  if (!place || !list.length) return null;
  const take = async (s: Suggestion) => {
    setBusy(s.key);
    try {
      let id = s.order?.id;
      if (!id && s.sites) id = (await createJobs(company.id, [{ cargo: s.cargo, cargoName: s.cargoName, amount: null, massKg: null, from: s.sites.from, to: s.sites.to, chain: "", note: "" }])).ids[0];
      if (id) await call("POST", `/orders/${id}/take`);
      say("The job is yours");
    } catch (e) {
      fail(e);
    }
    setBusy("");
  };
  return (
    <Panel title="What next?">
      <div className="mb-4 flex flex-wrap items-end justify-between gap-4">
        {towns.length > 0 && <div className="w-60"><Select label="Start from" value={towns.some((t) => t.name === start) ? start : own ? "" : (towns[0]?.name ?? "")} onChange={(e) => setStart(e.target.value)} options={[...(own ? [["", "My vehicle"] as [string, string]] : []), ...towns.map((t): [string, string] => [t.name, t.name])]} /></div>}
        {money && <Tabs label="Best by" value={by} onChange={setBy} options={[["share", "Least empty driving"], ["money", "Most money"]] as const} />}
      </div>
      <ol className="divide-y divide-line">
        {best.slice(0, all ? 12 : 4).map((s) => {
          const back = onward(economy, s.to);
          return (
            <li key={s.key} className="flex flex-wrap items-start justify-between gap-x-6 gap-y-2 py-3 first:pt-0">
              <div className="min-w-0">
                <p className="font-semibold">{s.cargoName}, {s.from.name} to {s.to.name}</p>
                <p className="text-soft">
                  {distance(s.emptyM)} empty, then {distance(s.loadedM)} with cargo{s.road ? "" : ", partly in a straight line"}. {num(s.loadedShare * 100)} % of the way is loaded.{s.seconds !== null && ` It takes about ${minutes(s.seconds)}.`}
                  {s.paid !== null && <> Paid about <strong className="text-ink">{num(s.paid)} {company.currencyLabel}</strong> before, {s.paidPerHour !== null ? `${num(s.paidPerHour)} for an hour of driving` : `${num(s.paidPerKm)} for each kilometre`}.</>}
                </p>
                {back.length > 0 && <p className="text-sm text-soft">You can load {back.join(" or ")} there afterwards.</p>}
              </div>
              {(s.order || can.plan) && <Button tone={s.order ? "primary" : "plain"} busy={busy === s.key} onClick={() => void take(s)}>{s.order ? "Take job" : "Create and take"}</Button>}
            </li>
          );
        })}
      </ol>
      {best.length > 4 && <Button tone="quiet" onClick={() => setAll(!all)}>{all ? "Show fewer" : "Show more"}</Button>}
      {!best.length && <p className="text-soft">{ways.error ? "The distances are not available at the moment." : "Measuring the ways…"}</p>}
    </Panel>
  );
}
