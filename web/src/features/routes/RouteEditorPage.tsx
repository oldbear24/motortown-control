import { keepPreviousData, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Check, Copy, Input, Loaded, Notice, Select, TextArea, cx, useFeedback } from "../../components/ui";
import { call, errorText, pb, query } from "../../lib/api";
import { UNAVAILABLE, distance, duration, minutes, num } from "../../lib/format";
import type { Assumptions, MapPoint, Preview, Route, RouteStop, Stop } from "../../types";
import { WorldMapView, useWorldMap } from "../map/WorldMapView";
import { useMapLayers } from "../map/useMapLayers";
import { type RouteDraft, cargoName, recipeText, useEconomy } from "../production/economy";
import { cleanStop } from "./RoutesPage";
import { move, parseOptional, stopList } from "./stops";

export const routeTypes: Record<Route["type"], string> = { bus: "Bus", cargo: "Cargo", taxi: "Taxi", other: "Other" };
export const statusNames: Record<Route["status"], string> = { draft: "Draft", active: "Active", archived: "Archived" };
const actions: [Stop["action"], string][] = [["stop", "Stop"], ["load", "Load"], ["unload", "Unload"], ["refuel", "Refuel"], ["waypoint", "Pass through"]];
const assumptionFields: [keyof Assumptions, string, string][] = [
  ["averageSpeedKmh", "Average speed (km/h)", "Leave empty to use the times of earlier drives."],
  ["loadingMinutes", "Loading per round (min)", ""],
  ["turnaroundMinutes", "Turnaround per round (min)", ""],
  ["revenuePerCycle", "Income per round", "Your own experience in the game."],
  ["costPerHour", "Costs per hour", ""],
];

interface Draft {
  name: string;
  type: Route["type"];
  status: Route["status"];
  loop: boolean;
  notes: string;
  graph: string;
  assumptions: Record<string, string>;
  stops: Stop[];
}

export default function RouteEditorPage() {
  const { id = "new" } = useParams();
  // The production page hands over a prepared route.
  const prepared = (useLocation().state as { draft?: RouteDraft } | null)?.draft;
  const saved = useQuery({
    queryKey: ["route", id],
    enabled: id !== "new",
    staleTime: 0,
    refetchOnWindowFocus: false,
    queryFn: async () => ({
      route: await pb.collection("routes").getOne<Route>(id),
      stops: await pb.collection("route_stops").getFullList<RouteStop>({ filter: pb.filter("route = {:id}", { id }), sort: "order" }),
    }),
  });
  if (id === "new") return <Editor key="new" initial={prepared?.stops} prepared={prepared} />;
  return <Loaded query={saved}>{(d) => <Editor key={d.route.updated} route={d.route} initial={d.stops.map(cleanStop)} />}</Loaded>;
}

const none: Stop[] = [];
/** The roads that members have driven, instead of an imported network. */
const DRIVEN = "driven";
const NONE = "none";

function Editor({ route, initial = none, prepared }: { route?: Route; initial?: Stop[]; prepared?: RouteDraft }) {
  const { company, can } = useApp();
  const { say, fail } = useFeedback();
  const navigate = useNavigate();
  const client = useQueryClient();
  const [map, setMap] = useWorldMap();
  const layers = useMapLayers(map, { places: true, roads: true }, !initial.length);
  const [selected, setSelected] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [dirty, setDirty] = useState(!!prepared);
  const { economy } = useEconomy(company.id);
  const [draft, setDraft] = useState<Draft>(() => ({
    name: route?.name ?? prepared?.name ?? "", type: route?.type ?? prepared?.type ?? "bus", status: route?.status ?? "draft", loop: route?.loop ?? prepared?.loop ?? true, notes: route?.notes ?? "", graph: route?.driven ? DRIVEN : (route?.graph ?? ""),
    assumptions: Object.fromEntries(assumptionFields.map(([k]) => [k, route?.assumptions?.[k] == null ? "" : String(route.assumptions[k])])),
    stops: initial,
  }));
  const update = (change: Partial<Draft>) => {
    setDraft((d) => ({ ...d, ...change }));
    setDirty(true);
  };
  const setStop = (i: number, change: Partial<Stop>) => {
    setDraft((d) => ({ ...d, stops: d.stops.map((s, n) => (n === i ? { ...s, ...change } : s)) }));
    setDirty(true);
  };
  // Imported roads are better than driven ones, because they are complete.
  const defaultGraph = layers.graphs.at(-1)?.id ?? (layers.hasRoads ? DRIVEN : "");
  const graph = draft.graph === NONE ? "" : draft.graph || (route ? "" : defaultGraph);
  const assumptions = useMemo(() => Object.fromEntries(Object.entries(draft.assumptions).map(([k, v]) => [k, parseOptional(v)])), [draft.assumptions]);
  const { stops, loop } = draft;
  const preview = useQuery({
    queryKey: ["preview", company.id, stops.map((s) => [s.x, s.y, s.dwellSeconds]), loop, graph, assumptions],
    enabled: stops.length > 1,
    placeholderData: keepPreviousData,
    retry: false,
    queryFn: () => call<Preview>("POST", "/routes/preview", { company: company.id, stops, loop, graph, assumptions }),
  });
  const legs = stops.length > 1 ? preview.data?.legs : undefined;
  const average = useQuery({
    queryKey: ["average-speed", company.id],
    staleTime: 600_000,
    queryFn: async () => (await call<{ total: { distanceM: { total: number | null }; movingS: number } }>("GET", `/analytics/summary${query({ company: company.id, from: new Date(Date.now() - 30 * 86_400_000).toISOString(), to: new Date().toISOString() })}`)).total,
  });
  const speed = average.data?.distanceM.total && average.data.movingS > 600 ? (average.data.distanceM.total / average.data.movingS) * 3.6 : null;

  // The imported places that fit to the kind of route.
  const places = useMemo(() => {
    if (!economy) return [];
    if (draft.type === "bus") return economy.stops.map((s) => ({ ...s, lines: [] as string[] }));
    if (draft.type === "cargo") return [...economy.sites.values()].map((s) => ({ name: s.name, x: s.x, y: s.y, lines: (s.recipes ?? []).slice(0, 5).map((r) => recipeText(economy, r)) }));
    return [];
  }, [economy, draft.type]);
  const cargos = useMemo(() => (economy ? [...economy.cargos.values()].sort((a, b) => a.name.localeCompare(b.name, "en")) : []), [economy]);
  useEffect(() => {
    document.title = `${route?.name ?? "New route"} – Motor Town Fleet`;
  }, [route]);
  useEffect(() => {
    if (map && initial.length) map.fit(initial);
    // Only when the route is opened, not after every edit.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [map]);
  useEffect(() => {
    if (!map) return;
    const add = (at: { x: number; y: number }, place?: Pick<MapPoint, "label" | "id">) => {
      setDraft((d) => ({ ...d, stops: [...d.stops, newStop(at, place, d.type === "cargo" ? (d.stops.at(-1)?.action === "load" ? "unload" : "load") : "stop")] }));
      setDirty(true);
    };
    map.setSites(places.map((p) => ({ x: p.x, y: p.y, title: p.name, lines: p.lines })), can.plan ? (s) => add(s, { label: s.title.slice(0, 80), id: "" }) : undefined);
    map.onPlace = can.plan ? (p) => add(p, p) : null;
    map.onClick = !can.plan ? null : (at) => {
      // A click close to a known place means that place. "Close" is measured on the screen.
      const near = layers.points.map((p) => ({ p, d: map.pixels(p, at) })).sort((a, b) => a.d - b.d)[0];
      if (near && near.d < 24) add(near.p, near.p);
      else add(at);
    };
  }, [map, layers.points, places, can.plan]);
  useEffect(() => {
    map?.setRoute(stops, legs ?? [], selected, setSelected, can.plan ? (i, p) => setStop(i, { x: Math.round(p.x), y: Math.round(p.y), point: "" }) : undefined);
  }, [map, stops, legs, selected, can.plan]);
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  const save = async () => {
    setBusy(true);
    try {
      const res = await call<{ id: string }>("POST", "/routes/save", { ...draft, graph, assumptions, company: company.id, id: route?.id ?? "", updated: route?.updated ?? "" });
      setDirty(false);
      say("Route saved");
      await client.invalidateQueries({ queryKey: ["route", res.id] });
      if (!route) navigate(`/routes/${res.id}`, { replace: true });
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  const p = stops.length > 1 ? preview.data : undefined;
  const money = (v: number | null | undefined) => (v == null ? UNAVAILABLE : `${num(v)} ${company.currencyLabel}`);

  return (
    <div className="flex h-full flex-col pb-14 lg:flex-row lg:pb-0">
      <div className="relative min-h-[42dvh] flex-1">
        <WorldMapView onReady={setMap} label="Map for placing stops. Stops can also be entered in the list." />
        {can.plan && !stops.length && <p className="pointer-events-none absolute top-3 left-1/2 z-[500] -translate-x-1/2 rounded-md bg-surface px-4 py-2 font-semibold shadow">Click the map to place the first stop</p>}
      </div>
      <form className="w-full shrink-0 overflow-y-auto border-line bg-surface lg:w-[26rem] lg:border-l" onSubmit={(e) => { e.preventDefault(); void save(); }}>
        <div className="grid gap-5 p-4">
          <div className="flex items-center justify-between gap-2">
            <Link to="/routes" className="font-semibold text-sign underline">All routes</Link>
            {can.plan && <Button tone="primary" type="submit" busy={busy} disabled={!dirty}>Save route</Button>}
          </div>
          <h1 className="sr-only">{route?.name ?? "New route"}</h1>
          <fieldset disabled={!can.plan} className="grid gap-4">
            <Input label="Name" required maxLength={80} value={draft.name} onChange={(e) => update({ name: e.target.value })} />
            <div className="grid grid-cols-2 gap-3">
              <Select label="Type" value={draft.type} onChange={(e) => update({ type: e.target.value as Route["type"] })} options={Object.entries(routeTypes)} />
              <Select label="Status" value={draft.status} onChange={(e) => update({ status: e.target.value as Route["status"] })} options={Object.entries(statusNames)} />
            </div>
            <Check label="Loop" hint="Return from the last stop to the first." checked={loop} onChange={(on) => update({ loop: on })} />
          </fieldset>

          <section aria-label="Estimate" className="rounded-lg bg-ground p-4">
            {stops.length < 2 ? (
              <p className="text-soft">Place two stops to see the distance.</p>
            ) : preview.error ? (
              <p className="text-bad">{errorText(preview.error)}</p>
            ) : (
              p && (
                <dl className="grid grid-cols-2 gap-3 [&_dd]:text-lg [&_dd]:font-bold [&_dt]:text-sm [&_dt]:text-soft">
                  <div><dt>{!graph ? "Straight-line distance" : p.roadRoute ? "Distance by road" : "Distance, partly straight"}</dt><dd>{distance(p.lengthM)}</dd></div>
                  <div><dt>Time per round, estimated</dt><dd>{p.cycleMinutes == null ? UNAVAILABLE : duration(p.cycleMinutes * 60)}</dd></div>
                  <div><dt>Income per hour, estimated</dt><dd>{money(p.grossPerHour)}</dd></div>
                  <div><dt>After costs, estimated</dt><dd>{money(p.netPerHour)}</dd></div>
                </dl>
              )
            )}
            {p && !graph && p.lengthM !== null && <p className="mt-3 text-sm text-soft">Dotted lines show the direction only. Real roads are longer.</p>}
          </section>

          <section aria-label="Stops">
            <div className="mb-2 flex items-center justify-between">
              <h2>Stops</h2>
              {can.plan && <Button onClick={() => update({ stops: [...stops, newStop({ x: 0, y: 0 })] })}>Add stop</Button>}
            </div>
            {can.plan && places.length > 0 && (
              <select aria-label="Add a known place" value="" onChange={(e) => { const p = places[Number(e.target.value)]; if (p) { update({ stops: [...stops, newStop(p, { label: p.name.slice(0, 80), id: "" }, draft.type === "cargo" ? (stops.at(-1)?.action === "load" ? "unload" : "load") : "stop")] }); map?.panTo(p); } }} className="mb-3 min-h-10 w-full rounded-md border border-line bg-surface px-3 pt-0.5">
                <option value="">{draft.type === "bus" ? "Add a bus stop…" : "Add a production site…"}</option>
                {places.map((p, n) => ({ p, n })).sort((a, b) => a.p.name.localeCompare(b.p.name, "en")).map(({ p, n }) => <option key={n} value={n}>{p.name}</option>)}
              </select>
            )}
            {/* The list reads like a line diagram: one line, one dot per stop. */}
            <ol>
              {stops.map((s, i) => {
                const leg = legs?.[i];
                const last = i === stops.length - 1;
                return (
                  <li key={i} className="grid grid-cols-[2rem_1fr] gap-3">
                    <div className="flex flex-col items-center">
                      <button type="button" aria-label={`Select stop ${i + 1}`} aria-pressed={selected === i} onClick={() => { setSelected(selected === i ? null : i); map?.panTo(s); }} className={cx("grid size-8 shrink-0 place-items-center rounded-full border-[3px] border-[#0b5cad] pt-0.5 font-bold text-[#17232d]", selected === i ? "bg-marker" : "bg-white")}>
                        {i + 1}
                      </button>
                      {(!last || loop) && <span aria-hidden className={cx("w-1 flex-1", last ? "border-l-4 border-dotted border-sign/50" : "bg-sign")} />}
                    </div>
                    <div className="min-w-0 pb-4">
                      <div className="flex items-center gap-1">
                        <input aria-label={`Name of stop ${i + 1}`} placeholder="Name this stop" maxLength={80} disabled={!can.plan} value={s.label} onChange={(e) => setStop(i, { label: e.target.value })} className="min-h-8 min-w-0 flex-1 rounded border border-transparent bg-transparent px-1.5 pt-0.5 font-semibold hover:border-line focus:border-line" />
                        {can.plan && (
                          <>
                            <Mini label={`Move stop ${i + 1} up`} disabled={i === 0} onClick={() => { update({ stops: move(stops, i, i - 1) }); setSelected(i - 1); }}>↑</Mini>
                            <Mini label={`Move stop ${i + 1} down`} disabled={last} onClick={() => { update({ stops: move(stops, i, i + 1) }); setSelected(i + 1); }}>↓</Mini>
                            <Mini label={`Delete stop ${i + 1}`} onClick={() => { update({ stops: stops.filter((_, n) => n !== i) }); setSelected(null); }}>×</Mini>
                          </>
                        )}
                      </div>
                      {s.cargo && (s.action === "load" || s.action === "unload") && (
                        <p className="px-1.5 text-sm font-semibold">{s.action === "load" ? "Load" : "Unload"} {s.amount ? `${num(s.amount)} × ` : ""}{cargoName(economy, s.cargo)}</p>
                      )}
                      {selected === i && (
                        <fieldset disabled={!can.plan} className="my-2 grid grid-cols-2 gap-3 rounded-md bg-ground p-3">
                          <Input label="X (m)" type="number" value={s.x} onChange={(e) => setStop(i, { x: Number(e.target.value), point: "" })} />
                          <Input label="Y (m)" type="number" value={s.y} onChange={(e) => setStop(i, { y: Number(e.target.value), point: "" })} />
                          <Select label="Action" value={s.action || "stop"} onChange={(e) => setStop(i, { action: e.target.value as Stop["action"] })} options={actions} />
                          <Input label="Wait (s)" type="number" min={0} max={86400} value={s.dwellSeconds} onChange={(e) => setStop(i, { dwellSeconds: Math.max(0, Number(e.target.value)) })} />
                          {(s.action === "load" || s.action === "unload") && (
                            <>
                              {cargos.length ? (
                                <Select label="Cargo" value={s.cargo} onChange={(e) => setStop(i, { cargo: e.target.value })} options={[["", "Not chosen"], ...(s.cargo && !cargos.some((c) => c.id === s.cargo) ? [[s.cargo, s.cargo] as [string, string]] : []), ...cargos.map((c): [string, string] => [c.id, c.name])]} />
                              ) : (
                                <Input label="Cargo" maxLength={64} value={s.cargo} onChange={(e) => setStop(i, { cargo: e.target.value })} />
                              )}
                              <Input label="Amount" type="number" min={1} value={s.amount ?? ""} onChange={(e) => setStop(i, { amount: Number(e.target.value) > 0 ? Number(e.target.value) : null })} />
                            </>
                          )}
                        </fieldset>
                      )}
                      {leg && (
                        <p className={cx("px-1.5 text-sm", leg.problem && leg.problem !== "not_driven_yet" ? "font-semibold text-bad" : "text-soft")}>
                          {leg.problem === "not_driven_yet" ? `${distance(leg.lengthM)} straight, nobody has driven this way yet` : leg.problem === "no_road_connection" ? "No road connection to the next stop" : leg.problem === "stop_too_far_from_road" ? `Too far from a known road (${distance(Math.max(leg.snapFromM ?? 0, leg.snapToM ?? 0))})` : `${distance(leg.lengthM)}${last ? " back to stop 1" : ""}${leg.method === "road_graph" ? "" : " straight"}${leg.measured !== undefined && leg.seconds !== null ? `, about ${minutes(leg.seconds)} in earlier drives` : ""}`}
                        </p>
                      )}
                    </div>
                  </li>
                );
              })}
            </ol>
          </section>

          <fieldset disabled={!can.plan} className="grid gap-4">
            <h2>Assumptions</h2>
            {(layers.graphs.length > 0 || layers.hasRoads) && <Select label="Roads" value={graph || NONE} onChange={(e) => update({ graph: e.target.value })} options={[[NONE, "None, straight lines"], ...(layers.hasRoads ? [[DRIVEN, "Roads that members have driven"] as [string, string]] : []), ...layers.graphs.map((g): [string, string] => [g.id, g.name])]} />}
            <div className="grid grid-cols-2 gap-3">
              {assumptionFields.map(([k, label, hint]) => (
                <Input key={k} label={label} hint={hint} inputMode="decimal" value={draft.assumptions[k] ?? ""} onChange={(e) => update({ assumptions: { ...draft.assumptions, [k]: e.target.value } })} />
              ))}
            </div>
            {speed !== null && draft.assumptions.averageSpeedKmh === "" && (
              <p className="text-sm text-soft">
                Your trips of the last 30 days average {num(speed)} km/h. <Button tone="quiet" className="min-h-0 px-0" onClick={() => update({ assumptions: { ...draft.assumptions, averageSpeedKmh: String(Math.round(speed)) } })}>Use this speed</Button>
              </p>
            )}
            <TextArea label="Notes" maxLength={2000} value={draft.notes} onChange={(e) => update({ notes: e.target.value })} />
          </fieldset>
          {stops.length > 0 && <Copy text={stopList(draft.name, stops, loop, (c) => cargoName(economy, c))} label="Copy stop list for the game" />}
          {!layers.graphs.length && !layers.hasRoads && <Notice tone="info">Only straight lines are possible so far. Real distances appear for roads that your members have driven.</Notice>}
        </div>
      </form>
    </div>
  );
}

function newStop(at: { x: number; y: number }, place?: Pick<MapPoint, "label" | "id">, action: Stop["action"] = "stop"): Stop {
  return { x: Math.round(at.x), y: Math.round(at.y), label: place?.label ?? "", dwellSeconds: 0, action, point: place?.id ?? "", cargo: "", amount: null };
}

function Mini({ label, children, ...rest }: { label: string; children: string; disabled?: boolean; onClick: () => void }) {
  return (
    <button type="button" aria-label={label} title={label} {...rest} className="grid size-8 place-items-center rounded text-lg leading-none text-soft hover:bg-sunken hover:text-ink disabled:opacity-30">
      {children}
    </button>
  );
}
