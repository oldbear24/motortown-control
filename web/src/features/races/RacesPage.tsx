import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Dialog, Empty, Input, Loaded, Page, Panel, Select, Table, useFeedback } from "../../components/ui";
import { call, pb } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { dateTime, distance, lapTime, num, withUnit, words } from "../../lib/format";
import type { RaceLap, RaceTrack } from "../../types";
import { WorldMapView, useWorldMap } from "../map/WorldMapView";
import { useMapLayers } from "../map/useMapLayers";
import { GainLegend, type Gains, LapCompare } from "./LapCompare";

const shown = 50;
const kinds: Record<string, string> = { event: "Race", time_attack: "Time attack", autocross: "Autocross" };

/** Laps that the timer of the game has measured, by track. */
export default function RacesPage() {
  const { company } = useApp();
  const tracks = useCollection<RaceTrack>("race_tracks", company.id);
  const [chosen, setChosen] = useState("");
  const [map, setMap] = useWorldMap();
  useMapLayers(map, { places: false, roads: true }, false);
  const [gains, setGains] = useState<Gains | null>(null);
  const [name, setName] = useState("");
  useEffect(() => {
    map?.setGains(gains ?? []);
    const all = gains?.flatMap((g) => g.points) ?? [];
    if (all.length) map?.fit(all, 1);
  }, [map, gains]);
  const list = tracks.data ?? [];
  const track = list.find((t) => t.id === chosen) ?? list.at(-1);
  return (
    <Page title="Races" intro="Every lap of the game’s races, time attacks and autocross courses, and where you won or lost time.">
      <Loaded query={tracks}>
        {() =>
          !track ? (
            <Empty title="No laps yet">
              <p>Drive a race, a time attack or an autocross course in the game. Finished laps appear here by themselves. For any other road, create a challenge.</p>
            </Empty>
          ) : (
            <>
              <div className="grid grid-cols-[minmax(0,1fr)] gap-5 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]">
                <div className="grid content-start gap-2">
                  <div className="h-[24rem] overflow-hidden rounded-lg border border-line"><WorldMapView onReady={setMap} label="Map with the lap" /></div>
                  {gains && gains.length > 1 && <GainLegend name={name} />}
                </div>
                <Panel title="Tracks">
                  <ul className="grid gap-1">
                    {list.map((t) => (
                      <li key={t.id}>
                        <button type="button" aria-pressed={t === track} onClick={() => setChosen(t.id)} className={`w-full rounded-md px-3 py-2 text-left ${t === track ? "bg-sign text-sign-ink" : "hover:bg-sunken"}`}>
                          <strong className="block">{t.name}</strong>
                          <span className="text-sm">{kinds[t.kind] ?? words(t.kind)}, {distance(t.lengthM)}</span>
                        </button>
                      </li>
                    ))}
                  </ul>
                </Panel>
              </div>
              <Laps key={track.id} track={track} onGains={setGains} onName={setName} />
            </>
          )
        }
      </Loaded>
      <p className="text-sm text-soft">The times come from the timer of the game on the PC of the driver. They are not official results. The game does not name its tracks, so laps belong together when they lead the same way; give a track a better name yourself. Laps with missing data, a hidden position or a disqualification are left out.</p>
    </Page>
  );
}

function Laps({ track, onGains, onName }: { track: RaceTrack; onGains: (g: Gains | null) => void; onName: (name: string) => void }) {
  const { company, user, memberName, can } = useApp();
  const { say, fail } = useFeedback();
  const [naming, setNaming] = useState(false);
  const [title, setTitle] = useState(track.name);
  const [pair, setPair] = useState<[string, string]>(["", ""]);
  const [by, setBy] = useState<"seconds" | "-startedAt">("seconds");
  const laps = useQuery({
    queryKey: ["laps", track.id], refetchInterval: 15_000,
    queryFn: () => pb.collection("race_laps").getFullList<RaceLap>({ filter: pb.filter("track = {:t}", { t: track.id }), sort: "seconds" }),
  });
  const list = useMemo(() => laps.data ?? [], [laps.data]);
  const mine = list.find((l) => l.driver === user.id) ?? list[0];
  const rival = list.find((l) => l.driver !== mine?.driver) ?? list.find((l) => l !== mine);
  const a = list.find((l) => l.id === pair[0]) ?? mine;
  const b = list.find((l) => l.id === pair[1] && l !== a) ?? (rival === a ? list.find((l) => l !== a) : rival);
  const at = (l: RaceLap) => dateTime(l.startedAt.replace(" ", "T"), company.timezone);
  const label = (l: RaceLap) => `${memberName(l.driver)}, ${lapTime(l.seconds)}, ${at(l)}`;
  const nameA = a ? memberName(a.driver) : "";
  const nameB = b ? (b.driver === a?.driver ? `${memberName(b.driver)}, ${lapTime(b.seconds)}` : memberName(b.driver)) : "";
  useEffect(() => onName(nameA), [onName, nameA]);
  const best = list[0]?.seconds ?? 0;
  const rows = [...list].sort((x, y) => (by === "seconds" ? x.seconds - y.seconds : y.startedAt.localeCompare(x.startedAt))).slice(0, shown);
  const drove = list.some((l) => l.driver === user.id);
  const rename = async () => {
    try {
      await call("PATCH", `/race-tracks/${track.id}`, { name: title });
      say("Track renamed");
      setNaming(false);
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Loaded query={laps}>
      {() => (
        <>
          {a && b && (
            <Panel title="Compare two laps">
              <div className="grid grid-cols-[minmax(0,1fr)] gap-5">
                <div className="grid gap-3 sm:grid-cols-2">
                  <Select label="Lap" value={a.id} onChange={(e) => setPair([e.target.value, b.id])} options={list.slice(0, 200).map((l): [string, string] => [l.id, label(l)])} />
                  <Select label="Compared with" value={b.id} onChange={(e) => setPair([a.id, e.target.value])} options={list.slice(0, 200).filter((l) => l !== a).map((l): [string, string] => [l.id, label(l)])} />
                </div>
                <LapCompare a={{ id: a.id, name: nameA, seconds: a.seconds }} b={{ id: b.id, name: nameB, seconds: b.seconds }} onGains={onGains} />
              </div>
            </Panel>
          )}
          <Panel title={`Laps: ${track.name}`} actions={<div className="flex flex-wrap items-end gap-3">{(can.plan || drove) && <Button onClick={() => { setTitle(track.name); setNaming(true); }}>Rename track</Button>}<Select label="Order" value={by} onChange={(e) => setBy(e.target.value as typeof by)} options={[["seconds", "Fastest first"], ["-startedAt", "Latest first"]]} /></div>}>
            <Table caption="Laps" head={["Driver", "Time", "Behind", "Lap", "Vehicle", "Top speed", "Date"]}>
              {rows.map((l) => (
                <tr key={l.id}>
                  <td><strong>{memberName(l.driver)}{l.driver === user.id ? " (you)" : ""}</strong></td>
                  <td className="font-bold">{lapTime(l.seconds)}</td>
                  <td>{l.seconds > best ? `+${num(l.seconds - best, 2)} s` : "Best"}</td>
                  <td>{l.number ?? ""}</td>
                  <td>{l.model || "Unknown"}</td>
                  <td>{withUnit(l.maxSpeedKmh, "km/h")}</td>
                  <td>{at(l)}</td>
                </tr>
              ))}
            </Table>
            {list.length > shown && <p className="mt-2 text-sm text-soft">The first {shown} of {list.length} laps.</p>}
          </Panel>
          <Dialog title="Rename track" open={naming} onClose={() => setNaming(false)}>
            <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void rename(); }}>
              <Input label="Name" required maxLength={60} value={title} onChange={(e) => setTitle(e.target.value)} />
              <Button tone="primary" type="submit">Save name</Button>
            </form>
          </Dialog>
        </>
      )}
    </Loaded>
  );
}
