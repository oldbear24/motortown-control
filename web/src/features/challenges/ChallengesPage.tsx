import { useQuery } from "@tanstack/react-query";
import { type FormEvent, useCallback, useEffect, useMemo, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Check, Empty, Input, Loaded, Notice, Page, Panel, Select, Table, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { dateTime, distance, lapTime, num } from "../../lib/format";
import type { Challenge } from "../../types";
import { WorldMapView, useWorldMap } from "../map/WorldMapView";
import { useMapLayers } from "../map/useMapLayers";
import type { XY } from "../map/worldMap";
import { GainLegend, type Gains, LapCompare } from "../races/LapCompare";

interface Time {
  id: string;
  driver: string;
  session: string;
  model: string;
  at: string;
  seconds: number;
  lengthM: number;
  attempts?: number;
}
type Part = "start" | "via" | "end";
type Draft = Record<Part, XY | null>;
const empty: Draft = { start: null, via: null, end: null };
const radiusM = 25;
const courseOf = (c: Challenge) => ({ start: { x: c.startX, y: c.startY }, via: c.via, end: { x: c.endX, y: c.endY }, radiusM: c.radiusM });

/** What the next click on the map sets. */
export const nextPart = (d: Draft, withVia: boolean): Part | null => (!d.start ? "start" : withVia && !d.via ? "via" : !d.end ? "end" : null);
const prompts: Record<Part, string> = { start: "Click the start on the map.", via: "Click a place in between that everybody has to pass.", end: "Click the finish on the map." };

export default function ChallengesPage() {
  const { company, user, can } = useApp();
  const { say, fail, confirm } = useFeedback();
  const list = useCollection<Challenge>("challenges", company.id);
  const [map, setMap] = useWorldMap();
  const layers = useMapLayers(map, { places: false, roads: true });
  const [chosen, setChosen] = useState("");
  const [draft, setDraft] = useState<Draft | null>(null);
  const [withVia, setWithVia] = useState(false);
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [gains, setGains] = useState<{ name: string; parts: Gains } | null>(null);
  useEffect(() => map?.setGains(draft ? [] : (gains?.parts ?? [])), [map, gains, draft]);
  const current = list.data?.find((c) => c.id === chosen) ?? list.data?.[0];
  const next = draft && nextPart(draft, withVia);
  const course = useMemo(() => (draft ? { ...draft, via: withVia ? draft.via : null, radiusM } : current ? courseOf(current) : null), [draft, withVia, current]);
  useEffect(() => map?.setCourse(course ?? { ...empty, radiusM }), [map, course]);
  useEffect(() => {
    if (!map || !layers.ready || draft || !current) return;
    const c = courseOf(current);
    map.fit([c.start, c.end, ...(c.via ? [c.via] : [])], 0);
  }, [map, layers.ready, draft, current]);
  useEffect(() => {
    if (!map) return;
    map.onClick = next ? (p) => setDraft((d) => d && { ...d, [next]: p }) : null;
  }, [map, next]);
  const save = async (e: FormEvent) => {
    e.preventDefault();
    if (!draft?.start || !draft.end) return;
    setBusy(true);
    try {
      const { id } = await call<{ id: string }>("POST", "/challenges", { company: company.id, name, start: draft.start, end: draft.end, via: withVia ? draft.via : null });
      say("Challenge created. Everybody who drives it gets a time.");
      setDraft(null);
      setName("");
      setChosen(id);
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  const remove = async (c: Challenge) => {
    if (!(await confirm({ title: `Delete ${c.name}?`, body: "All its times are deleted as well.", action: "Delete challenge" }))) return;
    try {
      await call("DELETE", `/challenges/${c.id}`);
      say("Challenge deleted");
    } catch (error) {
      fail(error);
    }
  };
  return (
    <Page title="Challenges" intro="Choose a start and a finish. Every drive between them is timed by itself." actions={!draft && <Button tone="primary" onClick={() => setDraft(empty)}>New challenge</Button>}>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-5 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
        <div className="grid content-start gap-3">
          {next && <Notice tone="info">{prompts[next]}</Notice>}
          <div className="h-[26rem] overflow-hidden rounded-lg border border-line"><WorldMapView onReady={setMap} label="Map with the challenge" /></div>
          {gains && !draft && gains.parts.length > 1 && <GainLegend name={gains.name} />}
        </div>
        <div className="grid content-start gap-5">
          {draft ? (
            <Panel title="New challenge">
              <form className="grid gap-4" onSubmit={(e) => void save(e)}>
                <Input label="Name" required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
                <Check label="Add a point in between" hint="It keeps shortcuts out. A lap that ends at its start needs one." checked={withVia} onChange={setWithVia} />
                <div className="flex flex-wrap gap-2">
                  <Button tone="primary" type="submit" busy={busy} disabled={!!next}>Create challenge</Button>
                  <Button disabled={!draft.start} onClick={() => setDraft(empty)}>Choose places again</Button>
                  <Button tone="quiet" onClick={() => setDraft(null)}>Cancel</Button>
                </div>
              </form>
            </Panel>
          ) : (
            <Loaded query={list}>
              {(all) =>
                !all.length ? (
                  <Empty title="No challenges yet"><p>For example the fastest way up a mountain, or a lap around a town.</p></Empty>
                ) : (
                  <Panel title="All challenges">
                    <ul className="grid gap-1">
                      {all.map((c) => (
                        <li key={c.id}>
                          <button type="button" aria-pressed={c === current} onClick={() => setChosen(c.id)} className={`w-full rounded-md px-3 py-2 text-left font-semibold ${c === current ? "bg-sign text-sign-ink" : "hover:bg-sunken"}`}>{c.name}</button>
                        </li>
                      ))}
                    </ul>
                  </Panel>
                )
              }
            </Loaded>
          )}
        </div>
      </div>
      {!draft && current && <Times key={current.id} challenge={current} onGains={setGains} remove={(current.createdBy === user.id || can.plan) && <Button tone="remove" onClick={() => void remove(current)}>Delete challenge</Button>} />}
      <p className="text-sm text-soft">The clock runs from leaving the start circle to reaching the finish circle, each with a radius of {radiusM} m. A pause, the autopilot or a respawn makes a try invalid. Members who hide their position get no times. Drives of the last 24 hours count for a new challenge as well.</p>
    </Page>
  );
}

function Times({ challenge, remove, onGains }: { challenge: Challenge; remove: React.ReactNode; onGains: (g: { name: string; parts: Gains } | null) => void }) {
  const { company, memberName, user } = useApp();
  const [pair, setPair] = useState<[string, string]>(["", ""]);
  const times = useQuery({ queryKey: ["times", challenge.id], refetchInterval: 15_000, queryFn: () => call<{ best: Time[]; recent: Time[] }>("GET", `/challenges/${challenge.id}/times`) });
  const at = (t: Time) => dateTime(t.at.replace(" ", "T"), company.timezone);
  const list = times.data?.best ?? [];
  const mine = list.find((t) => t.id === pair[0]) ?? list.find((t) => t.driver === user.id) ?? list[0];
  const rival = list.find((t) => t.id === pair[1] && t !== mine) ?? list.find((t) => t !== mine);
  const name = mine ? memberName(mine.driver) : "";
  const show = useCallback((parts: Gains | null) => onGains(parts && { name, parts }), [onGains, name]);
  const options = (without?: Time) => list.filter((t) => t !== without).map((t): [string, string] => [t.id, `${memberName(t.driver)}, ${lapTime(t.seconds)}`]);
  const speed = (t: Time) => `${num((t.lengthM / t.seconds) * 3.6)} km/h`;
  return (
    <Loaded query={times}>
      {({ best, recent }) => (
        <Panel title={`Best times: ${challenge.name}`} actions={remove}>
          {!best.length ? (
            <p className="text-soft">Nobody has driven it yet.</p>
          ) : (
            <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
              <Table caption="Best times" head={["Place", "Driver", "Time", "Behind", "Vehicle", "Average", "Way", "Tries", "Date"]}>
                {best.map((t, i) => (
                  <tr key={t.driver}>
                    <td className="text-lg font-extrabold">{i + 1}</td>
                    <td><strong>{memberName(t.driver)}{t.driver === user.id ? " (you)" : ""}</strong></td>
                    <td className="font-bold">{lapTime(t.seconds)}</td>
                    <td>{i ? `+${num(t.seconds - (best[0]?.seconds ?? 0), 2)} s` : ""}</td>
                    <td>{t.model || "Unknown"}</td>
                    <td>{speed(t)}</td>
                    <td>{distance(t.lengthM)}</td>
                    <td>{t.attempts}</td>
                    <td>{at(t)}</td>
                  </tr>
                ))}
              </Table>
              {mine && rival && (
                <details>
                  <summary className="font-bold">Compare two drivers</summary>
                  <div className="mt-3 grid grid-cols-[minmax(0,1fr)] gap-5">
                    <div className="grid gap-3 sm:grid-cols-2">
                      <Select label="Driver" value={mine.id} onChange={(e) => setPair([e.target.value, rival.id])} options={options()} />
                      <Select label="Compared with" value={rival.id} onChange={(e) => setPair([mine.id, e.target.value])} options={options(mine)} />
                    </div>
                    <LapCompare a={{ id: mine.id, name, seconds: mine.seconds }} b={{ id: rival.id, name: memberName(rival.driver), seconds: rival.seconds }} onGains={show} />
                  </div>
                </details>
              )}
              <details>
                <summary className="font-bold">Latest tries</summary>
                <Table caption="Latest tries" head={["Date", "Driver", "Time", "Vehicle", "Average"]}>
                  {recent.map((t) => <tr key={`${t.session}${t.at}`}><td>{at(t)}</td><td>{memberName(t.driver)}</td><td className="font-bold">{lapTime(t.seconds)}</td><td>{t.model || "Unknown"}</td><td>{speed(t)}</td></tr>)}
                </Table>
              </details>
            </div>
          )}
        </Panel>
      )}
    </Loaded>
  );
}
