import { describe, expect, it } from "vitest";
import { stopList } from "../routes/stops";
import { cargoName, economyOf, makers, needs, plan, recipeText, routeFor } from "./economy";

// Fictional: two mines, one with a supply cycle, and a mill with a separate ramp.
const e = economyOf({
  cargos: [{ id: "Ore", name: "Iron Ore" }, { id: "Coal", name: "Coal" }, { id: "Wood", name: "Wood" }, { id: "Coil", name: "Steel Coil" }, { id: "BoxA", name: "Box A" }, { id: "BoxB", name: "Box B" }],
  sites: [
    { id: "far", name: "Far Mine", kind: "Mine", x: 5000, y: 0, recipes: [{ out: [{ of: ["Ore"], n: 1 }], seconds: 60 }] },
    { id: "near", name: "Near Mine", kind: "Mine", x: 1000, y: 0, recipes: [{ in: [{ of: ["Wood"], n: 1 }], out: [{ of: ["Ore"], n: 10 }], seconds: 30 }, { out: [{ of: ["Ore"], n: 1 }], seconds: 300 }] },
    { id: "coal", name: "Coal Mine", kind: "Mine", x: 0, y: 3000, recipes: [{ in: [{ of: ["Wood"], n: 1 }], out: [{ of: ["Coal"], n: 30 }] }] },
    { id: "saw", name: "Sawmill", kind: "Mill", x: 0, y: 4000, recipes: [{ in: [{ of: ["Coal"], n: 2 }], out: [{ of: ["Wood"], n: 5 }] }] },
    { id: "ramp", name: "Ore Ramp", kind: "Drop", x: 10, y: 0, accepts: ["Ore"], feeds: ["mill"] },
    { id: "mill", name: "Steel Mill", kind: "Mill", x: 0, y: 0, recipes: [{ in: [{ of: ["Ore"], n: 20 }, { of: ["Coal"], n: 30 }], out: [{ of: ["Coil"], n: 1 }], seconds: 120 }, { in: [{ of: ["BoxA", "BoxB"], n: 1 }], speed: 2, seconds: 600 }] },
    { id: "shop", name: "Shop", kind: "Shop", x: 1, y: 1, accepts: ["Coil"] },
  ],
  stops: null,
});
const mill = e.sites.get("mill");
const coil = mill?.recipes?.[0];
if (!mill || !coil) throw new Error("test data");

describe("production chains", () => {
  it("finds makers and the ramp of a factory", () => {
    expect(makers(e, "Ore").map((m) => m.site.id)).toEqual(["far", "near", "near"]);
    expect(needs(e, "Ore").map((n) => [n.at.id, n.user.id])).toEqual([["ramp", "mill"]]);
    expect(needs(e, "Coil").map((n) => [n.at.id, n.recipe])).toEqual([["shop", null]]);
  });
  it("starts with the raw material and cuts cycles", () => {
    const p = plan(e, mill, coil, 2);
    expect(p.hauls.map((h) => `${h.amount} ${h.cargo} ${h.from.id}>${h.to.id}`)).toEqual(["40 Ore near>ramp", "2 Coal coal>saw", "2 Wood saw>coal", "60 Coal coal>mill"]);
    expect(p.missing).toEqual([]);
  });
  it("uses the source that the user chose", () => {
    const first = plan(e, mill, coil, 1).hauls[0];
    expect(first?.sources.map((s) => s.id)).toEqual(["near", "far"]);
    expect(plan(e, mill, coil, 1, { [first?.key ?? ""]: "far" }).hauls[0]?.from.id).toBe("far");
  });
  it("reports cargo without a source", () => {
    const p = plan(e, mill, { in: [{ of: ["BoxA", "BoxB"], n: 3 }] }, 1);
    expect(p.hauls).toEqual([]);
    expect(p.missing[0]).toMatchObject({ cargo: ["BoxA", "BoxB"], amount: 3 });
  });
  it("describes recipes", () => {
    expect(recipeText(e, coil)).toBe("20 × Iron Ore + 30 × Coal → 1 × Steel Coil, 2 min");
    expect(recipeText(e, { in: [{ of: ["BoxA", "BoxB"], n: 1 }], speed: 2, seconds: 600 })).toBe("1 × Box A or Box B: production runs 2 times as fast for 10 min");
    expect(cargoName(e, "Unknown")).toBe("Unknown");
  });
  it("becomes a cargo route", () => {
    const route = routeFor(e, "Coil chain", plan(e, mill, coil, 1).hauls.slice(0, 1));
    expect(route.name).toBe("Iron Ore: Near Mine to Ore Ramp");
    expect(stopList(route.name, route.stops, route.loop, (c) => cargoName(e, c)).split("\n")).toEqual(["Iron Ore: Near Mine to Ore Ramp", "1. Near Mine: load 20 × Iron Ore (X 1000 m, Y 0 m)", "2. Ore Ramp: unload 20 × Iron Ore (X 10 m, Y 0 m)", "Then back to stop 1."]);
  });
});
