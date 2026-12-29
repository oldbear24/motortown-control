import { useMemo } from "react";
import { useCollection } from "../../lib/data";
import { duration, num } from "../../lib/format";
import type { Amount, Cargo, MapPlace, Recipe, Route, Site, Stop, World } from "../../types";

/** What an imported world says about cargo. Nothing here is measured in the game. */
export interface Economy {
  cargos: Map<string, Cargo>;
  sites: Map<string, Site>;
  stops: { name: string; x: number; y: number }[];
  places: MapPlace[];
}
export function economyOf(data: World["data"]): Economy {
  return { cargos: new Map((data.cargos ?? []).map((c) => [c.id, c])), sites: new Map((data.sites ?? []).map((s) => [s.id, s])), stops: data.stops ?? [], places: data.places ?? [] };
}

/** The newest imported world that describes production, or null. */
export function useEconomy(company: string): { economy: Economy | null; loading: boolean } {
  const worlds = useCollection<World>("worlds", company, { live: false });
  const economy = useMemo(() => {
    const world = worlds.data?.findLast((w) => w.siteCount > 0 || w.data.stops?.length || w.data.places?.length);
    return world ? economyOf(world.data) : null;
  }, [worlds.data]);
  return { economy, loading: worlds.isPending };
}

export const cargoName = (e: Economy | null, id: string) => e?.cargos.get(id)?.name ?? id;

export interface Maker {
  site: Site;
  recipe: Recipe;
}
/** Places that make a cargo. */
export function makers(e: Economy, cargo: string): Maker[] {
  return [...e.sites.values()].flatMap((site) => (site.recipes ?? []).filter((r) => r.out?.some((a) => a.of.includes(cargo))).map((recipe) => ({ site, recipe })));
}

/** Where cargo for a site has to be delivered. Large factories have separate ramps. */
export function ramps(e: Economy, site: Site, cargo: string): Site[] {
  const separate = [...e.sites.values()].filter((s) => s.feeds?.includes(site.id) && s.accepts?.includes(cargo));
  return separate.length ? separate : [site];
}

export interface Need {
  /** The place that receives the delivery. */
  at: Site;
  /** The place that uses the cargo. */
  user: Site;
  recipe: Recipe | null;
}
/** Places that take a cargo, and what they do with it. */
export function needs(e: Economy, cargo: string): Need[] {
  const out: Need[] = [];
  const done = new Set<string>();
  for (const user of e.sites.values())
    for (const recipe of user.recipes ?? []) {
      if (!recipe.in?.some((a) => a.of.includes(cargo))) continue;
      for (const at of ramps(e, user, cargo)) {
        out.push({ at, user, recipe });
        done.add(at.id);
      }
    }
  for (const at of e.sites.values()) if (at.accepts?.includes(cargo) && !done.has(at.id)) out.push({ at, user: at, recipe: null });
  return out;
}

export const straight = (a: { x: number; y: number }, b: { x: number; y: number }) => Math.hypot(a.x - b.x, a.y - b.y);

/** One transport. */
export interface Haul {
  cargo: string;
  amount: number;
  from: Site;
  to: Site;
  user: Site;
  metres: number;
  /** Under this key the user can choose another source. */
  key: string;
  /** Other places that make the same cargo. */
  sources: Site[];
}
export interface Plan {
  hauls: Haul[];
  /** Cargo that no place in the data makes. */
  missing: { cargo: string[]; amount: number; user: Site }[];
}
/**
 * Everything that has to be transported so that a site can run a recipe, from the raw
 * material to the site. Each cargo comes from the nearest place that makes it, unless the
 * user chose another one.
 */
export function plan(e: Economy, site: Site, recipe: Recipe, runs: number, choice: Record<string, string> = {}): Plan {
  const result: Plan = { hauls: [], missing: [] };
  const supply = (user: Site, r: Recipe, times: number, above: string[]) => {
    for (const a of r.in ?? []) {
      const amount = a.n * times;
      const options = a.of.flatMap((cargo) => makers(e, cargo).flatMap((m) => ramps(e, user, cargo).map((to) => ({ ...m, cargo, to, metres: straight(m.site, to) }))));
      const key = `${user.id}/${a.of.join(",")}`;
      const wanted = choice[key];
      // The nearest first. A place that needs nothing itself goes before the same place with supplies.
      options.sort((x, y) => Number(y.site.id === wanted) - Number(x.site.id === wanted) || x.metres - y.metres || (x.recipe.in?.length ?? 0) - (y.recipe.in?.length ?? 0));
      const best = options[0];
      if (!best) {
        result.missing.push({ cargo: a.of, amount, user });
        continue;
      }
      const made = best.recipe.out?.find((o) => o.of.includes(best.cargo))?.n ?? 1;
      // A cycle, such as a mine that needs wood from a mill that needs coal, is cut once.
      if (best.recipe.in?.length && !above.includes(best.site.id)) supply(best.site, best.recipe, Math.ceil(amount / made), [...above, best.site.id]);
      const same = result.hauls.find((h) => h.cargo === best.cargo && h.from === best.site && h.to === best.to);
      if (same) same.amount += amount;
      else result.hauls.push({ cargo: best.cargo, amount, from: best.site, to: best.to, user, metres: best.metres, key, sources: [...new Map(options.map((o) => [o.site.id, o.site])).values()] });
    }
  };
  supply(site, recipe, runs, [site.id]);
  return result;
}

export function amountText(e: Economy, a: Amount): string {
  const [first = "", ...more] = a.of;
  const name = more.length === 0 ? cargoName(e, first) : more.length === 1 ? `${cargoName(e, first)} or ${cargoName(e, more[0] as string)}` : `${cargoName(e, first)} or ${more.length} others`;
  return `${num(a.n)} × ${name}`;
}
const time = (seconds: number | undefined) => duration(seconds).replace(/ 0 (s|min)$/, "");
export function recipeText(e: Economy, r: Recipe): string {
  const list = (all: Amount[] | undefined) => (all ?? []).map((a) => amountText(e, a)).join(" + ");
  const every = r.seconds ? `, ${time(r.seconds)}` : "";
  if (!r.out?.length) return (r.speed ?? 0) > 1 ? `${list(r.in)}: production runs ${num(r.speed, Number.isInteger(r.speed) ? 0 : 1)} times as fast for ${time(r.seconds)}` : `Uses ${list(r.in)}${every}`;
  return `${r.in?.length ? list(r.in) : "No supplies needed"} → ${list(r.out)}${every}`;
}

const stop = (s: Site, action: Stop["action"], h: Pick<Haul, "cargo" | "amount">): Stop => ({ x: Math.round(s.x), y: Math.round(s.y), label: s.name, dwellSeconds: 0, action, point: "", cargo: h.cargo, amount: h.amount });
export interface RouteDraft {
  name: string;
  type: Route["type"];
  loop: boolean;
  stops: Stop[];
}
/** Load here, unload there, one transport after the other. */
export function routeFor(e: Economy, name: string, hauls: Haul[]): RouteDraft {
  const only = hauls.length === 1 ? hauls[0] : undefined;
  return {
    name: (only ? `${cargoName(e, only.cargo)}: ${only.from.name} to ${only.to.name}` : name).slice(0, 80),
    type: "cargo", loop: true,
    stops: hauls.flatMap((h) => [stop(h.from, "load", h), stop(h.to, "unload", h)]),
  };
}
