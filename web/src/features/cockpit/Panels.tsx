import { useEffect, useMemo, useState } from "react";
import { cx } from "../../components/ui";
import { distance, minutes, num } from "../../lib/format";
import { WorldMapView, useMapGo, useWorldMap } from "../map/WorldMapView";
import type { VehicleMarker, WorldMap } from "../map/worldMap";
import { type Gap, type Guide, type Mate, type XY, angle, arrival } from "./guide";

const arrows = {
  left: "M15 20v-7a3 3 0 0 0-3-3H5M9 5l-5 5 5 5",
  right: "M9 20v-7a3 3 0 0 1 3-3h7M15 5l5 5-5 5",
  back: "M17 20V9a5 5 0 0 0-10 0v7M3 12l4 4 4-4",
  on: "M12 21V4M6 10l6-6 6 6",
};
const words = { left: "Turn left", right: "Turn right", back: "Turn around", on: "Straight on" };

function Arrow({ to, rotate }: { to: keyof typeof arrows; rotate?: number }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden className="size-[11vmin] shrink-0" style={rotate === undefined ? undefined : { rotate: `${rotate}deg` }} fill="none" stroke="currentColor" strokeWidth="2.6" strokeLinecap="round" strokeLinejoin="round">
      <path d={arrows[to]} />
    </svg>
  );
}

const roundM = (m: number) => (m >= 1000 ? distance(m) : `${num(Math.round(m / (m > 200 ? 50 : 10)) * (m > 200 ? 50 : 10))} m`);
const thereM = 250;

/** The next turn and the place to go to, like a sign above a motorway. */
export function GuideSign({ guide, headingDeg, driving, onCancel }: { guide: Guide; headingDeg: number | null; /** Without a position there is no way. */ driving: boolean; onCancel: () => void }) {
  const { target, way, progress } = guide;
  const name = way?.name || target.to?.label || "";
  let content;
  if (way === null) content = <p className="text-[3.6vmin]">{target.nearest === "charger" ? "No charger is known." : "No fuel station is known."} Import a world file with points of interest, or add your own place of the type fuel.</p>;
  else if (!driving) content = <p className="text-[3.6vmin]">{name ? <>{target.what} <strong>{name}</strong>.</> : target.nearest === "charger" ? "To the nearest charger." : "To the nearest fuel."} The way appears while you drive.</p>;
  else if (!way || !progress) content = <p className="text-[3.6vmin]">Looking for the way…</p>;
  else {
    const straight = Math.hypot(way.x - (progress.ahead[0]?.[0] ?? way.x), way.y - (progress.ahead[0]?.[1] ?? way.y));
    const there = progress.leftM < thereM && straight < thereM;
    const turned = way.road && headingDeg !== null && Math.abs(angle(headingDeg, progress.directionDeg)) > 130 && !there;
    const next = turned ? "back" : (progress.next?.to ?? "on");
    content = (
      <>
        {way.road ? <Arrow to={there ? "on" : next} /> : <Arrow to="on" rotate={headingDeg === null ? 0 : angle(headingDeg, progress.directionDeg)} />}
        <div className="min-w-0">
          <p className="text-[6.5vmin] leading-none font-extrabold">
            {there ? "You are there" : !way.road ? "Straight line" : turned ? "Turn around" : progress.next ? <>{roundM(progress.next.inM)}<span className="sr-only">: {words[next]}</span></> : "Follow the road"}
          </p>
          <p className="truncate text-[3.6vmin]">{target.what} <strong>{name}</strong>, {roundM(progress.leftM)}{!way.road && ". No road is known here."}</p>
          {progress.leftS !== null && !there && <p className="text-[3.6vmin]">{minutes(progress.leftS)}, arrival about <strong>{arrival(progress.leftS)}</strong></p>}
        </div>
      </>
    );
  }
  return (
    <div className="flex min-h-[15vmin] items-stretch rounded-lg border-2 border-white bg-[#0b5cad] text-white">
      <div role="status" aria-label="Navigation" className="flex min-w-0 flex-1 items-center gap-[3vmin] px-[3vmin] py-[1.5vmin]">{content}</div>
      <button type="button" aria-label={target.nearest ? (target.nearest === "charger" ? "Cancel charging" : "Cancel fuel") : target.what === "Drive to" ? "Cancel destination" : "Cancel directions"} onClick={onCancel}
        className="min-w-12 shrink-0 border-l-2 border-white/40 px-[2.5vmin] text-[3.4vmin] font-bold hover:bg-white/12">Cancel</button>
    </div>
  );
}

/** The members who drive at the moment. */
export function ConvoyList({ list, trends }: { list: Gap[]; trends: Map<string, "growing" | "closing"> }) {
  if (!list.length) return <p className="rounded-lg bg-[#16202a] p-[3vmin] text-[3.6vmin] text-[#a5b3bd]">Nobody else is driving with a visible position.</p>;
  return (
    <ul className="grid gap-[1.5vmin]">
      {list.slice(0, 6).map(({ mate, m, road, side }) => {
        const lost = side === "behind" && trends.get(mate.id) === "growing";
        return (
          <li key={mate.id} className={cx("flex items-center justify-between gap-[3vmin] rounded-lg px-[2.5vmin] py-[1.4vmin]", lost ? "bg-[#4a2523]" : "bg-[#16202a]")}>
            <div className="min-w-0">
              <p className="truncate text-[4.4vmin] leading-tight font-bold">{mate.name}</p>
              <p className="text-[3vmin] text-[#a5b3bd]">
                {num(mate.speedKmh) ?? "–"} km/h{mate.fuelPercent !== null && `, fuel ${num(mate.fuelPercent)} %`}
                {lost && <strong className="text-[#ff8d83]">, falling behind</strong>}
                {side !== "here" && trends.get(mate.id) === "closing" && ", getting closer"}
              </p>
            </div>
            <p className="shrink-0 text-right leading-tight">
              <span className="block text-[6vmin] font-extrabold">{side === "here" ? "Here" : distance(m)}</span>
              {side !== "here" && <span className="text-[3vmin] text-[#a5b3bd]">{side}{road ? "" : ", straight"}</span>}
            </p>
          </li>
        );
      })}
    </ul>
  );
}

/** A map that follows the vehicle and shows the way and the convoy. */
export function CockpitMap({ me, mates, guide, onMap, onGo }: { me: (XY & { headingDeg: number | null }) | null; mates: Mate[]; guide: Guide | null; onMap: (map: WorldMap | null) => void; onGo?: ((p: XY, name: string | null) => void) | undefined }) {
  const [map, setMap] = useWorldMap();
  const [following, setFollowing] = useState(true);
  useMapGo(map, onGo && ((p, name) => {
    setFollowing(true);
    onGo(p, name);
  }));
  const markers = useMemo<VehicleMarker[]>(() => {
    const list = mates.map((m): VehicleMarker => ({ id: m.id, name: m.name, detail: `${num(m.speedKmh) ?? "–"} km/h`, position: { x: m.x, y: m.y, z: 0 }, headingDeg: m.headingDeg, current: true, own: false }));
    if (me) list.push({ id: "me", name: "You", detail: "", position: { ...me, z: 0 }, headingDeg: me.headingDeg, current: true, own: true });
    return list;
  }, [mates, me]);
  useEffect(() => {
    if (!map) return;
    onMap(map);
    map.setZoom(-1);
    map.onDrag = () => setFollowing(false);
    return () => onMap(null); // nobody may draw on a map that is gone
  }, [map, onMap]);
  useEffect(() => map?.setVehicles(markers), [map, markers]);
  useEffect(() => {
    const ahead = guide?.progress?.ahead;
    map?.setRoute([], ahead ? [{ method: guide.way?.road ? "road_graph" : "straight_line", coordinates: ahead }] : [], null);
  }, [map, guide?.progress, guide?.way?.road]);
  const [x, y] = [me?.x, me?.y];
  useEffect(() => {
    if (map && following && x !== undefined && y !== undefined) map.panTo({ x, y });
  }, [map, following, x, y]);
  return (
    <div className="relative min-h-[45vmin] flex-1 overflow-hidden rounded-lg">
      <WorldMapView onReady={setMap} label="Map with your way" className="absolute inset-0" />
      {!following && <button type="button" onClick={() => setFollowing(true)} className="absolute top-[2vmin] left-[2vmin] z-[1000] min-h-12 rounded-md bg-[#ffb81c] px-4 text-[3.4vmin] font-bold text-[#1f1500]">Follow me</button>}
    </div>
  );
}
