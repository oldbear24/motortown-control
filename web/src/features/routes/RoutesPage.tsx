import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useQueries } from "@tanstack/react-query";
import { useApp } from "../../app/context";
import { Button, Check, Empty, Loaded, Page, Panel, Table, useFeedback } from "../../components/ui";
import { call, pb } from "../../lib/api";
import { useCollection } from "../../lib/data";
import { UNAVAILABLE, distance, num } from "../../lib/format";
import type { Preview, Route, RouteStop, Stop, Vehicle } from "../../types";
import { routeTypes, statusNames } from "./RouteEditorPage";

export const cleanStop = ({ x, y, label, dwellSeconds, action, point, cargo, amount }: RouteStop): Stop => ({ x, y, label, dwellSeconds, action, point, cargo, amount });

export default function RoutesPage() {
  const { company, can } = useApp();
  const { say, fail, confirm } = useFeedback();
  const navigate = useNavigate();
  const routes = useCollection<Route>("routes", company.id);
  const stops = useCollection<RouteStop>("route_stops", company.id, { sort: "order" });
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const [compare, setCompare] = useState<string[]>([]);
  const stopsOf = (id: string) => (stops.data ?? []).filter((s) => s.route === id).sort((a, b) => a.order - b.order).map(cleanStop);

  const duplicate = async (r: Route) => {
    try {
      const { id } = await call<{ id: string }>("POST", "/routes/save", { company: company.id, name: `${r.name} copy`.slice(0, 80), type: r.type, status: "draft", loop: r.loop, notes: r.notes, graph: r.driven ? "driven" : r.graph, assumptions: r.assumptions ?? {}, stops: stopsOf(r.id) });
      say("Route duplicated");
      navigate(`/routes/${id}`);
    } catch (e) {
      fail(e);
    }
  };
  const remove = async (r: Route) => {
    if (!(await confirm({ title: `Delete ${r.name}?`, body: "Vehicles on this route become unassigned.", action: "Delete route" }))) return;
    try {
      await pb.collection("routes").delete(r.id);
      say("Route deleted");
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Page title="Routes" intro="Plan lines and deliveries here, then set them up in the game yourself. The app never controls the game." actions={can.plan && <Button tone="primary" onClick={() => navigate("/routes/new")}>Plan route</Button>}>
      <Loaded query={routes}>
        {(list) =>
          !list.length ? (
            <Empty title="No routes yet">
              <p>Plan a bus line or a delivery run by placing stops on the map.</p>
            </Empty>
          ) : (
            <Table caption="Routes" head={["Compare", "Route", "Type", "Stops", "Vehicles", ""]}>
              {list.map((r) => (
                <tr key={r.id} className={r.status === "archived" ? "text-soft" : ""}>
                  <td><Check label={`Compare ${r.name}`} checked={compare.includes(r.id)} onChange={(on) => setCompare(on ? [...compare, r.id].slice(-4) : compare.filter((x) => x !== r.id))} /></td>
                  <td>
                    <Link to={`/routes/${r.id}`} className="font-semibold text-sign underline">{r.name}</Link>
                    <span className="block text-sm text-soft">{statusNames[r.status]}{r.loop ? ", loop" : ""}</span>
                  </td>
                  <td>{routeTypes[r.type]}</td>
                  <td>{r.stopCount}</td>
                  <td>{(vehicles.data ?? []).filter((v) => v.assignedRoute === r.id).map((v) => v.label).join(", ") || "None"}</td>
                  <td className="text-right whitespace-nowrap">
                    {can.plan && (
                      <>
                        <Button tone="quiet" onClick={() => void duplicate(r)}>Duplicate</Button>
                        <Button tone="remove" onClick={() => void remove(r)}>Delete</Button>
                      </>
                    )}
                  </td>
                </tr>
              ))}
            </Table>
          )
        }
      </Loaded>
      {compare.length > 1 && <Comparison routes={(routes.data ?? []).filter((r) => compare.includes(r.id))} stopsOf={stopsOf} />}
    </Page>
  );
}

function Comparison({ routes, stopsOf }: { routes: Route[]; stopsOf: (id: string) => ReturnType<typeof cleanStop>[] }) {
  const { company } = useApp();
  const results = useQueries({
    queries: routes.map((r) => ({
      queryKey: ["compare", r.id, r.updated, stopsOf(r.id)],
      queryFn: () => call<Preview>("POST", "/routes/preview", { company: company.id, stops: stopsOf(r.id), loop: r.loop, graph: r.driven ? "driven" : r.graph, assumptions: r.assumptions ?? {} }),
    })),
  });
  const money = (v: number | null | undefined) => (v == null ? UNAVAILABLE : `${num(v)} ${company.currencyLabel}`);
  return (
    <Panel title="Comparison">
      <Table caption="Route comparison" head={["Route", "Distance", "Based on", "Time per round", "Income per hour", "After costs"]}>
        {routes.map((r, i) => {
          const p = results[i]?.data;
          return (
            <tr key={r.id}>
              <td><strong>{r.name}</strong></td>
              <td>{distance(p?.lengthM)}</td>
              <td>{!p ? "" : p.lengthM === null ? "Not connected by road" : p.roadRoute ? "Roads" : "Straight lines"}</td>
              <td>{p?.cycleMinutes == null ? UNAVAILABLE : `${num(p.cycleMinutes, 1)} min`}</td>
              <td>{money(p?.grossPerHour)}</td>
              <td>{money(p?.netPerHour)}</td>
            </tr>
          );
        })}
      </Table>
      <p className="mt-3 text-sm text-soft">Times and income are estimates from the values you entered for each route. Straight lines are shorter than any real road.</p>
    </Panel>
  );
}
