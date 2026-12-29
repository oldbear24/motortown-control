import { Link } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Empty, Notice as Box, Page, Panel, Status, Table, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, duration, parseTime, withUnit } from "../../lib/format";
import { ageSeconds, agentOnline, describe, freshness } from "../../lib/freshness";
import { GoalCard } from "../goals/GoalsPage";
import { useGoals } from "../goals/goals";
import type { Agent, LiveState, Notice, Trip, Vehicle } from "../../types";

export default function OverviewPage() {
  const { company, user, thresholds, memberName, members } = useApp();
  const now = useNow();
  const { fail } = useFeedback();
  const agents = useCollection<Agent>("agents", company.id);
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const trips = useCollection<Trip>("trips", company.id, { sort: "-startedAt" });
  const notices = useCollection<Notice>("notifications", company.id, { sort: "-created" });
  const goals = useGoals(company.id);
  const running = (goals.data ?? []).filter((g) => Date.parse(g.to) > now).slice(0, 3);
  const mine = (agents.data ?? []).filter((a) => a.registeredBy === user.id && !a.revokedAt);
  const online = mine.some((a) => agentOnline(a, now, thresholds));
  const ownLive = live.data?.find((s) => s.driver === user.id && freshness(s, now, thresholds) === "live");
  const lastSync = Math.max(0, ...mine.map((a) => parseTime(a.lastSeen) || 0));
  const unread = (notices.data ?? []).filter((n) => !n.readAt);
  const current = (live.data ?? []).filter((s) => freshness(s, now, thresholds) === "live");
  const recent = [...(trips.data ?? [])].sort((a, b) => parseTime(b.startedAt) - parseTime(a.startedAt)).slice(0, 5);
  const ai = (vehicles.data ?? []).filter((v) => v.driverType === "ai").length;

  return (
    <Page title={company.name}>
      <div className="grid gap-5 lg:grid-cols-[3fr_2fr]">
        <Panel title="Who is driving" actions={<Link to="/map" className="font-semibold text-sign underline">Open map</Link>}>
          {current.length ? (
            <ul className="divide-y divide-line">
              {current.map((s) => (
                <li key={s.id} className="flex flex-wrap items-baseline justify-between gap-x-4 py-2.5">
                  <span>
                    <strong>{memberName(s.driver)}</strong> <span className="text-soft">{vehicles.data?.find((v) => v.id === s.vehicle)?.label ?? s.vehicleRef?.name ?? "Unknown vehicle"}</span>
                  </span>
                  <span className="flex gap-4">
                    {withUnit(s.metrics.speedKmh, "km/h")}
                    <Status tone="good">{describe(s, now, thresholds)}</Status>
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <p className="text-soft">Nobody is driving right now.{live.data?.length ? ` The last data arrived ${age(Math.min(...live.data.map((s) => ageSeconds(s, now))))}.` : ""}</p>
          )}
          {members.length === 1 && !company.isDemo && (
            <p className="mt-3 border-t border-line pt-3">
              You are the only member. <Link to="/organization" className="font-semibold text-sign underline">Invite other players</Link> to see each other on the map.
            </p>
          )}
        </Panel>
        <Panel title="My connection">
          {!mine.length ? (
            <Empty title="Your PC is not connected">
              <p>Install the Windows app on the PC where you play.</p>
              <Link to="/agents" className="font-semibold text-sign underline">Connect my PC</Link>
            </Empty>
          ) : (
            <dl className="grid gap-2 [&>div]:flex [&>div]:justify-between [&>div]:gap-4">
              <div>
                <dt>Windows app</dt>
                <dd>{online ? <Status tone="good">Online</Status> : <Status tone="bad">Offline</Status>}</dd>
              </div>
              <div>
                <dt>Game telemetry</dt>
                <dd>{ownLive ? <Status tone="good">Live</Status> : <Status tone="idle">No current data</Status>}</dd>
              </div>
              <div>
                <dt>Last contact</dt>
                <dd>{lastSync ? age((now - lastSync) / 1000) : "Never"}</dd>
              </div>
            </dl>
          )}
        </Panel>
        <Panel title="Recent trips" actions={<Link to="/trips" className="font-semibold text-sign underline">All trips</Link>}>
          {recent.length ? (
            <Table caption="Recent trips" head={["Driver", "Started", "Distance", "Time"]}>
              {recent.map((t) => (
                <tr key={t.id}>
                  <td><Link to={`/trips/${t.id}`} className="font-semibold text-sign underline">{memberName(t.driver)}</Link></td>
                  <td>{age((now - parseTime(t.startedAt)) / 1000)}</td>
                  <td>{distance(t.distanceM)}</td>
                  <td>{duration(t.durationS)}</td>
                </tr>
              ))}
            </Table>
          ) : (
            <p className="text-soft">Trips appear here after somebody drives with the Windows app.</p>
          )}
        </Panel>
        <div className="grid content-start gap-5">
          {running.length > 0 && (
            <Panel title="Goals" actions={<Link to="/goals" className="font-semibold text-sign underline">All goals</Link>}>
              <div className="grid gap-5">{running.map((g) => <GoalCard key={g.id} goal={g} />)}</div>
            </Panel>
          )}
          <Panel title="Fleet">
            <p>
              Registered vehicles: {vehicles.data?.length ?? 0}. Drivers with live data: {current.length}.
            </p>
            {ai > 0 && <p className="mt-2 text-soft">Vehicles with company AI drivers: {ai}. The game does not provide live data for them.</p>}
          </Panel>
          <Panel title="Notifications" actions={unread.length > 0 && <Button onClick={() => void call("POST", "/notifications/read", { company: company.id }).catch(fail)}>Mark as read</Button>}>
            {notices.data?.length ? (
              <ul className="grid gap-2">
                {[...notices.data].sort((a, b) => parseTime(b.created) - parseTime(a.created)).slice(0, 5).map((n) => (
                  <li key={n.id}>
                    {n.readAt ? <p className="text-soft">{n.message} {age((now - parseTime(n.created)) / 1000)}</p> : <Box tone={n.severity === "info" ? "info" : "warn"}>{n.message} <span className="text-soft">{age((now - parseTime(n.created)) / 1000)}</span></Box>}
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-soft">Warnings, finished jobs and connection problems appear here.</p>
            )}
          </Panel>
        </div>
      </div>
    </Page>
  );
}
