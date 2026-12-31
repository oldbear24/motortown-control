import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { type ComponentProps, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Order } from "../types";
import { type Earning, perHour } from "./analytics/earnings";
import { nextPart } from "./challenges/ChallengesPage";
import { Cockpit } from "./cockpit/Cockpit";
import { findPlaces } from "./cockpit/Destinations";
import type { Cb, CbMessage } from "./cockpit/CbRadio";
import { type AskWay, type Choice, type History, type Way, Upkeep, angle, cancel, chooseTarget, destination, driveTo, follow, gaps, noChoice, trend } from "./cockpit/guide";
import { History as DriveHistory } from "./driving/History";
import { type Recorded, compare, dots, placeAt } from "./driving/replay";
import { candidates, onward, rate } from "./jobs/next";
import type { WorldMap } from "./map/worldMap";
import { economyOf } from "./production/economy";

const job = { id: "j1", loadedAt: "", fromName: "Mine", fromX: 0, fromY: 0, toName: "Mill", toX: 1000, toY: 0, cargoName: "Coal", amount: 30 };
const way: Way = { name: "Mine", x: 200, y: -300, lengthM: 500, road: true, path: [[0, 0], [100, 0], [200, 0], [200, -300]], turns: [{ atM: 200, x: 200, y: 0, to: "left" }] };

const low = [{ kind: "low_fuel" }];
const bridge = { x: 10.4, y: -20, label: "Bridge" };

/** The second screen with its choice, as both pages keep it. */
function Screen(props: Partial<ComponentProps<typeof Cockpit>>) {
  const [choice, setChoice] = useState<Choice>(noChoice);
  return <Cockpit m={{}} me={null} mates={[]} rangeM={null} warnings={null} status="Live" onMap={() => undefined} onClose={() => undefined} choice={choice} onChoice={setChoice} {...props} />;
}

describe("navigation", () => {
  // The same cases test the app (internal/agent/voice/voice_test.go).
  it("leads to fuel, to a chosen place and to the job", () => {
    const key = (c: Partial<Choice>, j: typeof job | undefined, warnings: { kind: string }[] | null, electric = false) => chooseTarget({ ...noChoice, ...c }, j, warnings, electric)?.key ?? "";
    expect([key({}, undefined, null), key({}, job, null), key({}, job, low), key({ fuel: "no" }, job, low), key({ fuel: "now" }, job, null, true), key({ fuel: "no" }, undefined, low), key({ off: "j1" }, job, null), key({ off: "earlier" }, job, null)])
      .toEqual(["", "j1-from", "fuel", "j1-from", "charger", "", "", "j1-from"]);
    expect([key({ to: bridge }, undefined, null), key({ to: bridge }, job, null), key({ to: bridge }, job, low), key({ to: bridge, off: "j1" }, job, null)]).toEqual(["to-10,-20", "to-10,-20", "fuel", "to-10,-20"]);
  });
  it("cancels what is shown and returns to what was behind it", () => {
    const next = (c: Choice) => {
      const target = chooseTarget(c, job, low, false);
      return target && { what: target.what, after: cancel(c, target, low, job) };
    };
    const chosen = driveTo(noChoice, bridge, low);
    expect(next({ ...chosen, fuel: "now" })).toEqual({ what: "Refuel at", after: chosen });
    expect(next(chosen)?.what).toBe("Drive to");
    const toJob = next(chosen)?.after ?? noChoice;
    expect(next(toJob)?.what).toBe("Load at");
    expect(next(next(toJob)?.after ?? noChoice)).toBeNull();
    expect(cancel({ ...noChoice, fuel: "now" }, { key: "fuel", what: "Refuel at", nearest: "fuel" }, [], undefined)).toEqual(noChoice); // it may still warn later
  });
  it("ends a choice when it is fulfilled", () => {
    const u = new Upkeep();
    let c: Choice = { ...noChoice, fuel: "no" };
    expect([14, 12, null, 16, 17, 80].map((f) => (c = u.next(c, f, { x: 0, y: 0 })).fuel)).toEqual(["no", "no", "no", "no", "auto", "auto"]);
    c = { ...noChoice, to: { x: 1000, y: 0, label: "Bridge" } };
    expect([0, 900, 1300, 1501].map((x) => !!(c = u.next(c, null, { x, y: 0 })).to)).toEqual([true, true, true, false]);
    c = { ...noChoice, to: { x: 1000, y: 0, label: "Bridge" } };
    expect(u.next(c, null, { x: 1600, y: 0 })).toBe(c);
  });
  it("gives every destination a name that the server accepts", () => {
    expect(destination({ x: 1, y: 2 }, null)).toEqual({ x: 1, y: 2, label: "the chosen point" });
    expect(new TextEncoder().encode(destination({ x: 1, y: 2 }, "ř".repeat(80)).label).length).toBe(80);
  });
  it("finds places by name and kind, the nearest first", () => {
    const places = [{ kind: "town", name: "Železná Ruda", x: 900, y: 0 }, { kind: "fuel", name: "Ruda pump", x: 100, y: 0 }, { kind: "fuel", name: "Harbour", x: 50, y: 0 }];
    const names = (text: string, kind = "") => findPlaces(places, text, kind, { x: 0, y: 0 }).map((p) => p.name);
    expect([names(""), names("ruda"), names("zelezna"), names("fuel ruda"), names("", "fuel"), names("nowhere")])
      .toEqual([["Harbour", "Ruda pump", "Železná Ruda"], ["Ruda pump", "Železná Ruda"], ["Železná Ruda"], ["Ruda pump"], ["Harbour", "Ruda pump"], []]);
  });
  it("leads to a place that was searched, and fuel can be cancelled without a job", async () => {
    localStorage.clear();
    const ask = vi.fn<AskWay>(({ to }) => Promise.resolve({ way: { ...way, name: to?.label ?? "Pump 7" } }));
    const places = [{ kind: "town", name: "Northtown", x: 900, y: 0 }, { kind: "garage", name: "Our yard", x: 100, y: 0 }];
    render(<QueryClientProvider client={new QueryClient()}><Screen me={{ x: 50, y: 0, headingDeg: 0 }} ask={ask} places={places} measure={() => Promise.resolve({ distances: [{ m: 1400, road: true }, { m: 2000, road: false }] })} /></QueryClientProvider>);
    expect(screen.queryByRole("status", { name: "Navigation" })).toBeNull();
    fireEvent.click(screen.getByText("Nearest fuel"));
    await waitFor(() => expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("Refuel at Pump 7"));
    fireEvent.click(screen.getByRole("button", { name: "Cancel fuel" }));
    expect(screen.queryByRole("status", { name: "Navigation" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Destination" }));
    await waitFor(() => expect(screen.getByRole("button", { name: /Our yard/ }).textContent).toContain("1.4 km"));
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "north" } });
    expect(screen.queryByRole("button", { name: /Our yard/ })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /Northtown/ }));
    await waitFor(() => expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("Drive to Northtown"));
    expect(ask.mock.lastCall?.[0]).toMatchObject({ to: { x: 900, y: 0, label: "Northtown" } });
    expect(screen.queryByRole("searchbox")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Cancel destination" }));
    expect(screen.queryByRole("status", { name: "Navigation" })).toBeNull();
  });
  it("lets go of the map when another view is chosen", () => {
    localStorage.setItem("fleet.cockpit", "map");
    vi.stubGlobal("ResizeObserver", class { observe() {} disconnect() {} });
    const canvas = vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    const maps: (WorldMap | null)[] = [];
    const onMap = (map: WorldMap | null) => void maps.push(map);
    render(<QueryClientProvider client={new QueryClient()}><Screen ask={() => Promise.resolve({ way })} onMap={onMap} /></QueryClientProvider>);
    const map = maps.at(-1);
    expect(map).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Destination" }));
    expect(maps.at(-1)).toBeNull();
    expect(() => map?.setPlaces([{ kind: "town", name: "Northtown", x: 0, y: 0, label: "Towns" }])).not.toThrow();
    canvas.mockRestore();
    vi.unstubAllGlobals();
    localStorage.clear();
  });
  it("says that a way needs a drive", () => {
    localStorage.clear();
    render(<QueryClientProvider client={new QueryClient()}><Screen job={job} ask={() => Promise.resolve({ way })} /></QueryClientProvider>);
    expect(screen.getByRole("status", { name: "Navigation" }).textContent).toBe("Load at Mine. The way appears while you drive.");
  });
  it("names what the job needs", () => {
    expect(chooseTarget(noChoice, job, [], false)).toMatchObject({ what: "Load at", to: { label: "Mine" } });
    expect(chooseTarget(noChoice, { ...job, loadedAt: "2026-12-29 10:00:00.000Z" }, [{ kind: "tire_worn" }], false)).toMatchObject({ what: "Deliver to", to: { label: "Mill" } });
  });
  it("knows the place on the way and the next turn", () => {
    const p = follow(way, { x: 60, y: 8 });
    expect(p).toMatchObject({ offM: 8, leftM: 440, next: { to: "left", inM: 140, x: 200, y: 0 }, then: null, leftS: null, directionDeg: 0 });
    expect(p.ahead[0]).toEqual([60, 0]);
    const after = follow(way, { x: 201, y: -100 });
    expect(after.next).toBeNull();
    expect(after.leftM).toBe(200);
    expect(after.directionDeg).toBe(-90); // Y grows to the south
    expect(follow(way, { x: 60, y: 300 }).offM).toBeGreaterThan(60);
  });
  it("measures angles the short way", () => {
    expect([angle(350, 10), angle(10, 350), angle(0, 180), angle(-90, 90)]).toEqual([20, -20, -180, -180]);
  });
  it("shows turns, and asks again after leaving the way", async () => {
    localStorage.clear();
    const ask = vi.fn<AskWay>(() => Promise.resolve({ way }));
    const client = new QueryClient();
    const at = (x: number, y: number, headingDeg = 0) => (
      <QueryClientProvider client={client}><Screen me={{ x, y, headingDeg }} job={job} ask={ask} /></QueryClientProvider>
    );
    const view = render(at(50, 0));
    await waitFor(() => expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("150 m: Turn left"));
    expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("Load at Mine, 450 m");
    view.rerender(at(50, 0, 180));
    expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("Turn around");
    expect(ask).toHaveBeenCalledTimes(1);
    vi.useFakeTimers({ now: Date.now() + 10_000, toFake: ["Date"] });
    view.rerender(at(50, 200));
    await waitFor(() => expect(ask).toHaveBeenCalledTimes(2));
    vi.useRealTimers();
    expect(ask.mock.lastCall?.[0]).toEqual({ from: { x: 50, y: 200 }, to: { x: 0, y: 0, label: "Mine" } });
    fireEvent.click(screen.getByText("Nearest fuel"));
    await waitFor(() => expect(ask.mock.lastCall?.[0]).toMatchObject({ nearest: "fuel" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel fuel" }));
    await waitFor(() => expect(screen.getByRole("status", { name: "Navigation" }).textContent).toContain("Load at"));
    fireEvent.click(screen.getByRole("button", { name: "Cancel directions" }));
    expect(screen.queryByRole("status", { name: "Navigation" })).toBeNull();
    fireEvent.click(screen.getByText("Way to the job"));
    expect(screen.getByRole("status", { name: "Navigation" })).toBeTruthy();
  });
});

describe("CB radio", () => {
  const said = (id: string, text: string, more: Partial<CbMessage> = {}): CbMessage => ({ id, channel: 19, from: "Anna", own: false, text, signal: 7, at: "2026-12-31T10:00:00Z", ...more });
  const old = said("a", "An old message");
  it("shows and reads what is heard on the tuned channel", async () => {
    localStorage.clear();
    const say = vi.fn<(text: string) => void>();
    const talk = vi.fn<Cb["talk"]>(() => Promise.resolve({ inRange: 0 }));
    const set = vi.fn();
    const at = (messages: CbMessage[] | undefined, channel = 19) => (
      <QueryClientProvider client={client}><Screen me={{ x: 0, y: 0, headingDeg: 0 }} cb={{ on: true, channel, set, messages, talk }} voice={{ on: true, set: () => undefined, say }} /></QueryClientProvider>
    );
    const client = new QueryClient();
    const view = render(at(undefined));
    act(() => view.rerender(at([old])));
    expect(say).not.toHaveBeenCalled();
    act(() => view.rerender(at([old, said("b", "10-4 … buddy", { signal: 3 }), said("c", "Elsewhere", { channel: 7 }), said("d", "My words", { own: true, signal: null }), said("e", "…")])));
    expect(say.mock.calls.flat()).toEqual(["Anna on the CB: ten 4 … buddy"]);
    expect(screen.getByRole("status", { name: "Heard on the CB" }).textContent).toContain("Anna");
    fireEvent.click(screen.getByRole("button", { name: "CB" }));
    expect(screen.queryByRole("status", { name: "Heard on the CB" })).toBeNull();
    const log = screen.getByRole("list", { name: "Heard on this channel" }).textContent;
    expect(log).toContain("An old message");
    expect(log).toContain("lost in the noise");
    expect(log).not.toContain("Elsewhere");
    fireEvent.click(screen.getByRole("button", { name: /^10-4/ }));
    await waitFor(() => expect(screen.getByRole("status", { name: "Transmission" }).textContent).toBe("Nobody is in range."));
    expect(talk).toHaveBeenCalledWith(19, "10-4");
    fireEvent.click(screen.getByRole("button", { name: "Channel up" }));
    expect(set).toHaveBeenCalledWith({ channel: 20 });
    act(() => view.rerender(at([old], 40)));
    fireEvent.click(screen.getByRole("button", { name: "Channel up" }));
    expect(set).toHaveBeenLastCalledWith({ channel: 1 });
  });
  it("is not on the screen of somebody else", () => {
    localStorage.setItem("fleet.cockpit", "cb");
    render(<QueryClientProvider client={new QueryClient()}><Screen /></QueryClientProvider>);
    expect(screen.queryByRole("button", { name: "CB" })).toBeNull();
    expect(screen.getByText("Coolant")).toBeTruthy();
    localStorage.clear();
  });
});

describe("convoy", () => {
  const mate = (id: string, x: number, y: number) => ({ id, name: id, x, y, headingDeg: 0, speedKmh: 80, fuelPercent: 50 });
  it("tells who is ahead and who is behind", () => {
    const list = gaps({ x: 0, y: 0, headingDeg: 0 }, [mate("behind", -500, 20), mate("ahead", 300, 0), mate("here", 10, 5)], [{ m: 620, road: true }, undefined, { m: 900, road: true }]);
    expect(list.map((g) => [g.mate.id, g.side, Math.round(g.m), g.road])).toEqual([["here", "here", 11, true], ["ahead", "ahead", 300, false], ["behind", "behind", 620, true]]);
  });
  it("notices a gap that grows", () => {
    const history: History = new Map();
    const gap = (m: number) => gaps({ x: 0, y: 0, headingDeg: 0 }, [mate("a", -m, 0)], []);
    expect(trend(history, 0, gap(400)).size).toBe(0);
    expect(trend(history, 5000, gap(700)).size).toBe(0); // too early to tell
    expect(trend(history, 15_000, gap(700)).get("a")).toBe("growing");
    expect(trend(history, 60_000, gap(700)).size).toBe(0);
    expect(trend(history, 80_000, gap(300)).get("a")).toBe("closing");
    trend(history, 81_000, []);
    expect(history.size).toBe(0);
  });
});

const t0 = Date.parse("2026-12-29T10:00:00Z");
/** A drive at a constant speed with a point every 5 seconds and the way in between. */
function drive(way: [number, number][], ms: number, start = t0, shift = 0): Recorded[] {
  const places: [number, number][] = [];
  for (let i = 1; i < way.length; i++) {
    const [[ax, ay], [bx, by]] = [way[i - 1] as [number, number], way[i] as [number, number]];
    const n = Math.round(Math.hypot(bx - ax, by - ay) / ms);
    for (let k = 0; k < n; k++) places.push([ax + ((bx - ax) * k) / n, ay + ((by - ay) * k) / n + shift]);
  }
  const out: Recorded[] = [];
  for (let i = 0; i < places.length; i += 5) out.push({ at: new Date(start + i * 1000).toISOString(), metrics: { speedKmh: ms * 3.6, gear: 5 }, position: { x: places[i]?.[0] ?? 0, y: places[i]?.[1] ?? 0, z: 0 }, via: i ? places.slice(i - 4, i) : [] });
  return out;
}

describe("replay", () => {
  it("knows the place between two points, but not in a hole of the data", () => {
    const list = dots([{ at: "2026-12-29T10:00:00Z", metrics: {}, position: { x: 0, y: 0, z: 0 } }, { at: "2026-12-29T10:00:10Z", metrics: {}, via: [[100, 0]], position: { x: 100, y: 100, z: 0 } }, { at: "2026-12-29T10:05:00Z", metrics: {}, break: true, position: { x: 900, y: 0, z: 0 } }]);
    expect(placeAt(list, t0 + 5000)).toEqual({ x: 100, y: 0 });
    expect(placeAt(list, t0 + 7500)).toEqual({ x: 100, y: 50 });
    expect(placeAt(list, t0 + 60_000)).toBeNull();
    expect(placeAt(list, t0 - 1)).toBeNull();
    expect(placeAt(list, t0 + 300_000)).toEqual({ x: 900, y: 0 });
    expect(list.at(-1)?.m).toBe(200); // the jump is no distance
  });
  it("compares two drives on the road they have in common", () => {
    const slow = dots(drive([[0, 0], [3000, 0], [3000, 2000]], 20));
    const fast = dots(drive([[-1000, -1000], [0, 0], [3000, 0], [5000, -2000]], 25, t0 + 1_000_000, 5));
    const c = compare(slow, fast);
    expect(c?.lengthM).toBeGreaterThan(2900);
    expect(c?.lengthM).toBeLessThan(3150);
    expect((c?.secondsA ?? 0) / (c?.secondsB ?? 1)).toBeCloseTo(1.25, 1);
    expect(c?.rows.at(-1)?.lead).toBeLessThan(-28);
    expect(c?.rows[10]?.b).toBeCloseTo(90);
    expect(compare(fast, slow)?.rows.at(-1)?.lead).toBeGreaterThan(28);
  });
  it("does not compare the other direction, other roads or short stretches", () => {
    const a = dots(drive([[0, 0], [3000, 0]], 20));
    expect(compare(a, dots(drive([[3000, 0], [0, 0]], 20)))).toBeNull();
    expect(compare(a, dots(drive([[0, 100], [3000, 100]], 20)))).toBeNull();
    expect(compare(a, dots(drive([[0, -900], [0, 0], [300, 0], [300, 900]], 20)))).toBeNull();
    expect(compare(a, [])).toBeNull();
  });
  it("counts laps once", () => {
    const lap: [number, number][] = [[0, 0], [600, 0], [600, 600], [0, 600]];
    const two = dots(drive([...lap, ...lap, [0, 0]], 20));
    const one = dots(drive([...lap, [0, 0]], 24));
    const c = compare(two, one);
    expect(c?.lengthM).toBeGreaterThan(2200);
    expect(c?.lengthM).toBeLessThan(2450);
  });
  it("plays the drive and stops at its end", () => {
    const frames: FrameRequestCallback[] = [];
    vi.stubGlobal("requestAnimationFrame", (f: FrameRequestCallback) => frames.push(f));
    vi.stubGlobal("cancelAnimationFrame", () => undefined);
    const seen: ({ x: number } | null)[] = [];
    const onMoment = (p: { x: number; y: number } | null) => void seen.push(p);
    render(<QueryClientProvider client={new QueryClient()}><DriveHistory title="Trip" points={points} onMoment={onMoment} /></QueryClientProvider>);
    expect(seen.at(-1)?.x).toBe(950);
    fireEvent.click(screen.getByRole("button", { name: "Play" }));
    const start = performance.now();
    act(() => frames.shift()?.(start + 1000)); // 5 seconds of the drive
    const x = seen.at(-1)?.x ?? 0;
    expect(x).toBeGreaterThan(20);
    expect(x).toBeLessThan(200);
    for (let i = 2; frames.length && i < 40; i++) act(() => frames.shift()?.(start + i * 1000));
    expect(screen.getByRole("button", { name: "Play" })).toBeTruthy();
    expect(seen.at(-1)?.x).toBe(950);
  });
  const points = drive([[0, 0], [1000, 0]], 10);
  afterEach(() => vi.unstubAllGlobals());
});

describe("what next", () => {
  const site = (id: string, x: number, out: string[], into: string[] = []) => ({ id, name: id, kind: "factory", x, y: 0, recipes: [{ in: into.map((c) => ({ of: [c], n: 1 })), out: out.map((c) => ({ of: [c], n: 1 })) }] });
  const economy = economyOf({ cargos: [{ id: "ore", name: "Ore" }, { id: "steel", name: "Steel" }], sites: [site("Mine", 1000, ["ore"]), site("Mill", 9000, ["steel"], ["ore"]), site("Shop", 2500, [], ["steel"])], stops: null });
  const open = [{ ...job, status: "open", cargo: "steel", cargoName: "Steel", fromName: "Mill", fromX: 9000, toName: "Shop", toX: 2500 } as Order];
  const earned = (paid: number): Earning => ({ fromName: "Mine", toName: "Mill", cargo: "ore", cargoName: "Ore", deliveries: 3, kg: 30_000, paidTimes: 2, paid, paidKg: 20_000, seconds: 1200 });
  it("offers jobs and cargo that is made close by", () => {
    const list = candidates({ x: 0, y: 0 }, open, economy);
    expect(list.map((c) => [c.cargoName, c.from.name, c.to.name, !!c.order])).toEqual([["Steel", "Mill", "Shop", true], ["Ore", "Mine", "Mill", false]]);
    expect(onward(economy, { x: 9000, y: 0 })).toEqual(["Steel"]);
    expect(candidates({ x: 0, y: 0 }, open, null)).toHaveLength(1);
  });
  it("puts the least empty driving or the most money first", () => {
    const list = candidates({ x: 0, y: 0 }, open, economy);
    const ways = [{ m: 9000, road: true }, { m: 6500, road: true }, { m: 1000, road: true }, { m: 8000, road: false }];
    const byShare = rate(list, ways, [], "share");
    expect(byShare[0]?.order).toBeTruthy(); // somebody asked for it
    expect(byShare[1]).toMatchObject({ paid: null, road: false });
    expect(byShare[1]?.loadedShare).toBeCloseTo(8 / 9);
    const byMoney = rate(list, ways, [earned(9000)], "money");
    expect(byMoney[0]).toMatchObject({ cargoName: "Ore", paid: 4500, paidPerKm: 500 });
    expect(rate(list, ways.slice(0, 2), [], "share")).toHaveLength(1);
  });
  it("calculates money for an hour only from known payments", () => {
    expect(perHour(earned(9000))).toBe(27_000);
    expect(perHour({ ...earned(0), paidTimes: 0 })).toBeNull();
  });
});

describe("challenges", () => {
  it("asks for the places one after the other", () => {
    const p = { x: 0, y: 0 };
    expect(nextPart({ start: null, via: null, end: null }, true)).toBe("start");
    expect(nextPart({ start: p, via: null, end: null }, true)).toBe("via");
    expect(nextPart({ start: p, via: null, end: null }, false)).toBe("end");
    expect(nextPart({ start: p, via: null, end: p }, false)).toBeNull();
  });
});
