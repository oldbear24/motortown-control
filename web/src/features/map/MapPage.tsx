import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Check, Status, cx } from "../../components/ui";
import { useCollection, useNow } from "../../lib/data";
import { age, distance, withUnit } from "../../lib/format";
import { ageSeconds, describe, freshness } from "../../lib/freshness";
import type { LiveState, Vehicle } from "../../types";
import { destination, driveTo, storeChoice, storedChoice } from "../cockpit/guide";
import { recipeText, useEconomy } from "../production/economy";
import { WorldMapView, useMapGo, useWorldMap } from "./WorldMapView";
import { PlaceToggles, usePlaces } from "./places";
import { Problems } from "./Problems";
import { useMapLayers } from "./useMapLayers";
import type { VehicleMarker, XY } from "./worldMap";

export default function MapPage() {
  const { company, user, members, thresholds, memberName, membership } = useApp();
  const [map, setMap] = useWorldMap();
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const [show, setShow] = useState({ places: true, roads: true, old: true, sites: false });
  const [follow, setFollow] = useState("");
  const now = useNow();
  const layers = useMapLayers(map, show);
  const { economy } = useEconomy(company.id);
  const sites = useMemo(() => (economy ? [...economy.sites.values()].map((s) => ({ x: s.x, y: s.y, title: s.name, lines: (s.recipes ?? []).slice(0, 6).map((r) => recipeText(economy, r)) })) : []), [economy]);
  const places = usePlaces(map, economy?.places);
  useEffect(() => map?.setSites(show.sites ? sites : []), [map, sites, show.sites]);
  useEffect(() => {
    document.title = "Map – Motor Town Fleet";
  }, []);

  const rows = useMemo(() => {
    return (live.data ?? [])
      .map((s) => {
        const state = freshness(s, now, thresholds);
        const vehicle = vehicles.data?.find((v) => v.id === s.vehicle);
        return { s, current: state === "live", state, name: memberName(s.driver), vehicle: vehicle?.label ?? s.vehicleRef?.name ?? "Unknown vehicle" };
      })
      .sort((a, b) => Number(b.current) - Number(a.current) || a.name.localeCompare(b.name));
  }, [live.data, vehicles.data, now, thresholds, memberName]);
  const markers = useMemo<VehicleMarker[]>(
    () =>
      rows.flatMap(({ s, current, name }) =>
        s.position && (current || show.old)
          ? [{ id: s.id, name, position: s.position, headingDeg: s.metrics.headingDeg, current, own: s.driver === user.id, detail: current ? withUnit(s.metrics.speedKmh, "km/h") : `Last seen ${age(ageSeconds(s, now))}` }]
          : [],
      ),
    [rows, show.old, user.id, now],
  );
  useEffect(() => map?.setVehicles(markers, setFollow), [map, markers]);
  const followed = markers.find((m) => m.id === follow);
  useEffect(() => {
    if (map && followed) map.panTo(followed.position);
  }, [map, followed]);
  // The second screen leads to a place that is chosen here.
  const navigate = useNavigate();
  const warnings = rows.find((r) => r.current && r.s.driver === user.id)?.s.warnings;
  const go = useCallback((p: XY, name: string | null) => {
    storeChoice(company.id, driveTo(storedChoice(company.id), destination(p, name), warnings));
    navigate("/cockpit");
  }, [company.id, navigate, warnings]);
  useMapGo(map, go);
  const withoutAgent = members.filter((m) => !rows.some((r) => r.s.driver === m.user));

  return (
    <div className="flex h-full flex-col pb-14 lg:flex-row lg:pb-0">
      <h1 className="sr-only">Map</h1>
      <div className="relative min-h-[45dvh] flex-1">
        <WorldMapView onReady={setMap} label="Map of the game world with the vehicles of your organization" />
        {layers.ready && !layers.hasImages && !layers.hasRoads && (
          <p className="absolute top-3 left-3 z-[500] max-w-80 rounded-md bg-surface px-3 py-2 text-sm shadow">
            This map draws itself: roads appear as your members drive them. You can also <Link to="/agents#maps" className="text-sign underline">add map images</Link>.
          </p>
        )}
      </div>
      <section aria-label="Drivers" className="max-h-[45dvh] w-full shrink-0 overflow-y-auto border-line bg-surface lg:max-h-none lg:w-80 lg:border-l">
        <div className="flex items-baseline justify-between px-4 pt-4 pb-2">
          <h2>Drivers</h2>
          <span className="text-sm text-soft">{rows.filter((r) => r.current).length} live now</span>
        </div>
        <ul>
          {rows.map(({ s, state, current, name, vehicle }) => (
            <li key={s.id} className={cx("border-t border-line", follow === s.id && "bg-sign-soft")}>
              <button type="button" disabled={!s.position} aria-pressed={follow === s.id} onClick={() => setFollow(follow === s.id ? "" : s.id)} className="grid w-full gap-0.5 px-4 py-3 text-left">
                <span className="flex items-baseline justify-between gap-2">
                  <strong className="truncate">{name}{s.driver === user.id ? " (you)" : ""}</strong>
                  <Status tone={current ? "good" : state === "stale" ? "warn" : "idle"}>{describe(s, now, thresholds)}</Status>
                </span>
                <span className="truncate text-soft">{vehicle}</span>
                {current ? (
                  <span className="flex flex-wrap gap-x-4 text-sm">
                    <span>{withUnit(s.metrics.speedKmh, "km/h")}</span>
                    <span>Fuel {s.metrics.fuelPercent === null ? "not available" : withUnit(s.metrics.fuelPercent, "%")}</span>
                    {s.metrics.destinationDistanceM !== null && <span>{distance(s.metrics.destinationDistanceM)} to go</span>}
                  </span>
                ) : (
                  <span className="text-sm text-soft">Last seen {age(ageSeconds(s, now))}</span>
                )}
                {!s.position && <span className="text-sm text-soft">{s.positionWithheld ? "Does not share the position" : "No position received"}</span>}
              </button>
            </li>
          ))}
          {withoutAgent.map((m) => (
            <li key={m.id} className="flex items-baseline justify-between gap-2 border-t border-line px-4 py-3">
              <span className="truncate">{memberName(m.user)}</span>
              <span className="text-sm text-soft">No data yet</span>
            </li>
          ))}
        </ul>
        <div className="grid gap-3 border-t border-line p-4">
          {follow && <Button onClick={() => setFollow("")}>Stop following</Button>}
          <div className="grid grid-cols-2 gap-2">
            <Button disabled={!layers.vehicles.length} onClick={() => { setFollow(""); map?.fit(layers.vehicles); }}>Vehicles</Button>
            <Button disabled={!layers.known.length} onClick={() => { setFollow(""); map?.fit([...layers.known, ...layers.vehicles]); }}>Whole map</Button>
          </div>
          <Check label="Own places" checked={show.places} onChange={(places) => setShow({ ...show, places })} />
          <Check label="Roads" checked={show.roads} onChange={(roads) => setShow({ ...show, roads })} />
          {sites.length > 0 && <Check label={`Production sites (${sites.length})`} checked={show.sites} onChange={(on) => setShow({ ...show, sites: on })} />}
          <Check label="Last known positions" checked={show.old} onChange={(old) => setShow({ ...show, old })} />
          <Problems map={map} places={economy?.places} />
          <PlaceToggles places={places} />
          {!membership.shareLocation && <p className="text-sm text-soft">Your own position is hidden. Change this under Organization.</p>}
          <p className="text-sm text-soft">Company AI drivers are not on the map: the game does not provide their position. They are listed under Fleet.</p>
        </div>
      </section>
    </div>
  );
}
