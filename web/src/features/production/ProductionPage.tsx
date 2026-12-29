import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Empty, Input, Page, Panel, Select, Table, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { distance, num, withUnit } from "../../lib/format";
import type { Preview, Site } from "../../types";
import { createJobs, useDistances, wayText } from "../jobs/JobsPage";
import { WorldMapView, useWorldMap } from "../map/WorldMapView";
import { useMapLayers } from "../map/useMapLayers";
import { type Economy, type Haul, type Maker, cargoName, makers, needs, plan, recipeText, routeFor, straight, useEconomy } from "./economy";

const byName = (a: { name: string }, b: { name: string }) => a.name.localeCompare(b.name, "en");
const place = (s: Site) => (s.area && !s.name.includes(s.area) ? `${s.name}, ${s.area}` : s.name);

export default function ProductionPage() {
  const { company, can } = useApp();
  const { economy, loading } = useEconomy(company.id);
  return (
    <Page title="Production" intro="What is made from what, where to load it and where to deliver it.">
      {loading ? (
        <p role="status" className="py-6 text-soft">Loading…</p>
      ) : !economy?.sites.size ? (
        <Empty title="No production data yet">
          <p>Production chains come from a world file, which also contains the map. {can.manage ? "Import it once for your organization." : "An administrator of your organization can import it."}</p>
          {can.manage && <Link to="/agents#maps" className="font-semibold text-sign underline">Import a world file</Link>}
        </Empty>
      ) : (
        <Chains e={economy} />
      )}
    </Page>
  );
}

function Chains({ e }: { e: Economy }) {
  const [params, setParams] = useSearchParams();
  const cargos = useMemo(() => [...e.cargos.values()].filter((c) => makers(e, c.id).length || needs(e, c.id).length).sort(byName), [e]);
  // Start with something that has a chain worth looking at.
  const fallback = useMemo(() => [...cargos].sort((a, b) => complexity(e, b.id) - complexity(e, a.id))[0]?.id ?? "", [cargos, e]);
  const asked = params.get("cargo") ?? "";
  const cargo = e.cargos.has(asked) ? asked : fallback;
  const made = makers(e, cargo);
  const info = e.cargos.get(cargo);
  return (
    <>
      <div className="max-w-md">
        <Select label="Cargo" value={cargo} onChange={(x) => setParams({ cargo: x.target.value }, { replace: true })} options={cargos.map((c) => [c.id, c.name])} hint={info?.massKg ? `About ${withUnit(info.massKg, "kg")} per piece` : undefined} />
      </div>
      <Panel title={`How ${info?.name ?? cargo} is made`}>
        {made.length ? <Makers e={e} list={made} /> : <p className="text-soft">No place in the imported data makes this cargo.</p>}
      </Panel>
      <Supply key={cargo} e={e} cargo={cargo} made={made} />
      <Needs e={e} cargo={cargo} made={made} />
      <p className="text-sm text-soft">This comes from the imported world file. The game does not report stocks or prices, so they are not shown here.</p>
    </>
  );
}

const complexity = (e: Economy, cargo: string) => Math.max(0, ...makers(e, cargo).map((m) => (m.recipe.in ?? []).length));

/** The same recipe at several places is said once. */
function Makers({ e, list }: { e: Economy; list: Maker[] }) {
  const recipes = new Map<string, Site[]>();
  for (const m of list) {
    const key = recipeText(e, m.recipe);
    recipes.set(key, [...(recipes.get(key) ?? []), m.site]);
  }
  return (
    <ul className="divide-y divide-line">
      {[...recipes].map(([text, sites]) => (
        <li key={text} className="py-3 first:pt-0 last:pb-0">
          <p className="font-semibold">{text}</p>
          <p className="text-soft">{[...new Set(sites.map(place))].join("; ")}</p>
        </li>
      ))}
    </ul>
  );
}

function Supply({ e, cargo, made }: { e: Economy; cargo: string; made: Maker[] }) {
  const { company, can } = useApp();
  const { say, fail } = useFeedback();
  const navigate = useNavigate();
  const options = made.filter((m) => m.recipe.in?.length);
  const [chosen, setChosen] = useState(0);
  const [runs, setRuns] = useState(1);
  const [choice, setChoice] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const [map, setMap] = useWorldMap();
  const layers = useMapLayers(map, { places: false, roads: true }, false);
  const target = options[chosen] ?? options[0];
  const result = useMemo(() => (target ? plan(e, target.site, target.recipe, runs, choice) : { hauls: [], missing: [] }), [e, target, runs, choice]);
  const { hauls, missing } = result;
  // The way by road, as far as roads are known.
  const graph = layers.graphs.at(-1)?.id ?? "driven";
  const stops = hauls.flatMap((h) => [h.from, h.to]).map((s) => ({ x: s.x, y: s.y, label: "", dwellSeconds: 0, action: "stop", point: "", cargo: "", amount: null }));
  const lines = useQuery({
    queryKey: ["chain-lines", company.id, graph, stops.map((s) => [s.x, s.y])],
    enabled: layers.ready && stops.length > 0 && stops.length <= 100,
    staleTime: 60_000,
    queryFn: () => call<Preview>("POST", "/routes/preview", { company: company.id, stops, loop: false, graph, assumptions: {} }),
  });
  const found = lines.data?.legs;
  useEffect(() => {
    if (!map) return;
    const legs = hauls.map((h, i) => {
      const leg = found?.[i * 2]; // every second leg is a transport, the others lead to the next one
      return leg?.coordinates ? leg : { method: "straight_line", coordinates: [[h.from.x, h.from.y], [h.to.x, h.to.y]] as [number, number][] };
    });
    // The factory comes first, because its name is the most important one.
    const places = [...new Map([target?.site, ...hauls.flatMap((h) => [h.from, h.to])].flatMap((s) => (s ? [[s.id, s] as const] : []))).values()];
    map.setRoute([], legs, null);
    map.setSites(places.map((s) => ({ x: s.x, y: s.y, title: s.name, lines: [s.kind], strong: true })));
    if (places.length) map.fit([...places, ...legs.flatMap((l) => (l.coordinates ?? []).map(([x, y]) => ({ x, y })))]);
  }, [map, hauls, target, found]);
  const ways = useDistances(company.id, hauls.map((h) => [h.from.x, h.from.y, h.to.x, h.to.y]));
  if (!target) return null;
  const name = `${cargoName(e, cargo)} chain`;
  const jobs = async () => {
    setBusy(true);
    try {
      await createJobs(company.id, hauls.map((h) => ({ cargo: h.cargo, cargoName: cargoName(e, h.cargo), amount: h.amount, massKg: e.cargos.get(h.cargo)?.massKg ?? null, from: h.from, to: h.to, chain: `${name} for ${target.site.name}`.slice(0, 80), note: "" })));
      say(`${hauls.length} jobs created`);
      navigate("/jobs");
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  const separate = async () => {
    setBusy(true);
    try {
      for (const h of hauls) await call("POST", "/routes/save", { ...routeFor(e, name, [h]), company: company.id, status: "draft", notes: `Part of: ${name} for ${target.site.name}`, graph: "", assumptions: {} });
      say(`${hauls.length} routes created`);
      navigate("/routes");
    } catch (error) {
      fail(error);
    }
    setBusy(false);
  };
  return (
    <Panel title="Production chain">
      <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_10rem]">
        <Select label="Factory" value={chosen} onChange={(x) => setChosen(Number(x.target.value))} options={options.map((m, i) => [String(i), `${place(m.site)}: ${recipeText(e, m.recipe)}`])} />
        <Input label="Times" type="number" min={1} max={1000} value={runs} onChange={(x) => setRuns(Math.min(1000, Math.max(1, Math.round(Number(x.target.value)) || 1)))} hint="How often it produces." />
      </div>
      <div className="my-4 h-80 overflow-hidden rounded-lg border border-line">
        <WorldMapView onReady={setMap} label="Map of the production chain" />
      </div>
      <Table caption="Transports of this production chain, raw material first" head={["", "Cargo", "Load at", "Deliver to", "Distance"]}>
        {hauls.map((h, i) => (
          <tr key={`${h.cargo}/${h.from.id}/${h.to.id}`}>
            <td className="font-bold">{i + 1}</td>
            <td><strong>{num(h.amount)} × {cargoName(e, h.cargo)}</strong></td>
            <td><Source e={e} haul={h} onChoose={(id) => setChoice({ ...choice, [h.key]: id })} /></td>
            <td>{place(h.to)}{h.to !== h.user && <span className="block text-sm text-soft">for {h.user.name}</span>}</td>
            <td>{wayText(ways.data?.[i] ?? { m: h.metres, road: false })}</td>
          </tr>
        ))}
      </Table>
      {missing.length > 0 && <p className="mt-3 text-soft">Not made anywhere in the data: {missing.map((m) => `${num(m.amount)} × ${m.cargo.map((c) => cargoName(e, c)).slice(0, 3).join(" or ")}`).join(", ")}.</p>}
      {can.plan && hauls.length > 0 && (
        <div className="mt-4 flex flex-wrap gap-2">
          <Button tone="primary" busy={busy} onClick={() => void jobs()}>Create {hauls.length === 1 ? "a job" : `${hauls.length} jobs`} for members</Button>
          <Button onClick={() => navigate("/routes/new", { state: { draft: routeFor(e, name, hauls) } })}>Plan as one cargo route</Button>
          {hauls.length > 1 && <Button busy={busy} onClick={() => void separate()}>Create {hauls.length} routes, one per transport</Button>}
        </div>
      )}
    </Panel>
  );
}

function Source({ e, haul, onChoose }: { e: Economy; haul: Haul; onChoose: (id: string) => void }) {
  if (haul.sources.length < 2) return <>{place(haul.from)}</>;
  const others = [...haul.sources].sort((a, b) => straight(a, haul.to) - straight(b, haul.to));
  return (
    <select aria-label={`Where to load ${cargoName(e, haul.cargo)}`} value={haul.from.id} onChange={(x) => onChoose(x.target.value)} className="min-h-9 max-w-72 rounded-md border border-line bg-surface px-2 pt-0.5">
      {others.map((s) => <option key={s.id} value={s.id}>{place(s)} ({distance(straight(s, haul.to))} straight)</option>)}
    </select>
  );
}

function Needs({ e, cargo, made }: { e: Economy; cargo: string; made: Maker[] }) {
  const { can } = useApp();
  const navigate = useNavigate();
  const list = needs(e, cargo).sort((a, b) => byName(a.at, b.at));
  const [all, setAll] = useState(false);
  return (
    <Panel title="Where it is needed">
      {!list.length ? (
        <p className="text-soft">No place in the imported data takes this cargo.</p>
      ) : (
        <>
          <Table caption={`Places that need ${cargoName(e, cargo)}`} head={["Deliver to", "Used for", "Nearest source", ""]}>
            {(all ? list : list.slice(0, 15)).map((n, i) => {
              const from = made.map((m) => m.site).sort((a, b) => straight(a, n.at) - straight(b, n.at))[0];
              return (
                <tr key={i}>
                  <td>{place(n.at)}</td>
                  <td className="max-w-md">{n.recipe ? recipeText(e, n.recipe) : "Stored or sold"}{n.user !== n.at && <span className="block text-sm text-soft">at {n.user.name}</span>}</td>
                  <td>{from ? <>{place(from)}<span className="block text-sm text-soft">{distance(straight(from, n.at))} straight</span></> : <span className="text-soft">Unknown</span>}</td>
                  <td className="text-right">{can.plan && from && from !== n.at && <Button tone="quiet" onClick={() => navigate("/routes/new", { state: { draft: routeFor(e, "", [{ cargo, amount: n.recipe?.in?.find((a) => a.of.includes(cargo))?.n ?? 1, from, to: n.at, user: n.user, metres: 0, key: "", sources: [] }]) } })}>Plan route</Button>}</td>
                </tr>
              );
            })}
          </Table>
          {list.length > 15 && !all && <Button className="mt-3" onClick={() => setAll(true)}>Show all {list.length}</Button>}
        </>
      )}
    </Panel>
  );
}
