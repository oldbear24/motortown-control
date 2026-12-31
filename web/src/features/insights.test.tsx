import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { type Account, costs, income, profit, profitPerHour } from "./analytics/accounts";
import { Cockpit } from "./cockpit/Cockpit";
import { type AskWay, type Way, noChoice } from "./cockpit/guide";
import { type Badge, type Goal, goalState, goalTitle, levelOf } from "./goals/goals";
import { type Candidate, rate } from "./jobs/next";
import { amountText, nearestName } from "./map/Problems";
import { type Trace, compareLaps, dotsOf, gainParts, sectors } from "./races/trace";
import { minutes } from "../lib/format";

describe("profit", () => {
  const a: Account = { vehicle: "v", model: "", trips: 3, distanceM: 90_000, moneyTrips: 2, moneyM: 60_000, moneyS: 7200, money: { delivery: 9000, income: 1000, fuel: 900, road: 100, repair: 500, other: 50_000 } };
  it("subtracts what surely belongs to the vehicle", () => {
    expect([income(a), costs(a, false), profit(a, false), profitPerHour(a, false)]).toEqual([10_000, 1500, 8500, 4250]);
    expect([costs(a, true), profit(a, true)]).toEqual([51_500, -41_500]);
  });
  it("knows nothing without a balance", () => {
    const hidden = { ...a, money: null };
    expect([income(hidden), costs(hidden, true), profit(hidden, false), profitPerHour(hidden, false)]).toEqual([null, null, null, null]);
    expect(profitPerHour({ ...a, moneyS: 60 }, false)).toBeNull();
  });
});

describe("goals", () => {
  const goal: Goal = { id: "g", name: "", measure: "delivered", target: 500, period: "week", repeat: false, createdBy: "u", from: "2026-12-28T00:00:00Z", to: "2027-01-04T00:00:00Z", value: 120.5, drivers: [] };
  const now = Date.parse("2026-12-29T12:00:00Z");
  it("says what is left and for how long", () => {
    expect(goalTitle(goal, "$")).toBe("500 t delivered");
    expect(goalTitle({ ...goal, name: "Big week" }, "$")).toBe("Big week");
    expect(goalState(goal, now, "$")).toEqual({ tone: "idle", text: "380 t to go, 5 days left" });
    expect(goalState(goal, Date.parse("2027-01-03T22:10:00Z"), "$").text).toBe("380 t to go, 2 h left");
    expect(goalState(goal, Date.parse(goal.to), "$")).toEqual({ tone: "bad", text: "Not reached" });
    expect(goalState({ ...goal, value: 500 }, now, "$")).toEqual({ tone: "good", text: "Reached" });
    expect(goalState({ ...goal, measure: "jobs", target: 3, value: 2 }, now, "$").text).toContain("1 job to go");
  });
  it("counts the levels of a badge", () => {
    const b: Badge = { key: "jobs", name: "Reliable", steps: [{ target: 1, text: "" }, { target: 10, text: "" }], values: { me: 9, you: 10 } };
    expect([levelOf(b, "me"), levelOf(b, "you"), levelOf(b, "new"), levelOf({ ...b, values: null }, "me")]).toEqual([1, 2, 0, 0]);
  });
});

/** Rounds on a square of 250 m. The speed of each side may differ. */
function lap(speeds: [number, number, number, number], shift = 0): Trace {
  const corners = [[0, 0], [250, 0], [250, 250], [0, 250], [0, 0]] as const;
  const out: Trace = [[0, shift, shift, (speeds[0]) * 3.6]];
  let t = 0;
  for (let i = 0; i < 4; i++) {
    const [[ax, ay], [bx, by]] = [corners[i] as readonly [number, number], corners[i + 1] as readonly [number, number]];
    const v = speeds[i] as number;
    for (let m = v; m < 250; m += v) out.push([t + m / v, ax + ((bx - ax) * m) / 250 + shift, ay + ((by - ay) * m) / 250 + shift, v * 3.6]);
    t += 250 / v;
    out.push([t, bx + shift, by + shift, v * 3.6]);
  }
  return out;
}

describe("laps", () => {
  it("finds where time was won and lost", () => {
    const [mine, theirs] = [lap([25, 25, 20, 25]), lap([25, 20, 25, 25], 3)];
    const c = compareLaps(mine, theirs);
    if (!c) throw new Error("the laps have a way in common");
    expect(c.lengthM).toBeGreaterThan(950);
    const list = sectors(c, 4);
    for (const [i, want] of [0, 2.5, -2.5, 0].entries()) expect(Math.abs((list[i]?.gain ?? 99) - want)).toBeLessThan(0.4);
    expect(list.reduce((sum, s) => sum + s.gain, 0)).toBeCloseTo(c.secondsB - c.secondsA, 1);
    const parts = gainParts(mine, c, list);
    expect(parts).toHaveLength(4);
    expect(parts.every((p) => p.points.length > 5)).toBe(true);
  });
  it("does not count a respawn as a way", () => {
    const jump = dotsOf([[0, 0, 0, 90], [1, 25, 0, 90], [2, 5000, 0, 0], [3, 5025, 0, 90]]);
    expect(jump.at(-1)).toMatchObject({ m: 50, part: 1 });
    expect(compareLaps([], lap([25, 25, 25, 25]))).toBeNull();
  });
});

describe("what next with times", () => {
  const c = (key: string): Candidate => ({ key, order: null, cargo: key, cargoName: key, from: { name: "A", x: 0, y: 0 }, to: { name: "B", x: 1, y: 0 } });
  const paid = (cargoName: string, sum: number) => ({ fromName: "A", toName: "B", cargo: "", cargoName, deliveries: 1, kg: 1, paidTimes: 1, paid: sum, paidKg: 1, seconds: 60 });
  const way = (m: number, seconds: number | null) => ({ m, road: true, seconds });
  it("prefers money for an hour, if every time is known", () => {
    const earned = [paid("far", 5000), paid("near", 3000)];
    const list = rate([c("far"), c("near")], [way(1000, 60), way(9000, 540), way(1000, 60), way(9000, 240)], earned, "money");
    expect(list.map((s) => [s.key, s.seconds, Math.round(s.paidPerHour ?? 0)])).toEqual([["near", 300, 36_000], ["far", 600, 30_000]]);
    const unknown = rate([c("far"), c("near")], [way(1000, 60), way(9000, null), way(1000, 60), way(9000, 240)], earned, "money");
    expect(unknown.map((s) => s.key)).toEqual(["far", "near"]); // by distance
  });
});

describe("problem places", () => {
  it("says how much and where", () => {
    expect([amountText("brake", 1), amountText("turn", 1200), amountText("slow", 95), amountText("hot", 12)]).toEqual(["once", "1,200 times", "1 min 35 s lost", "12 s"]);
    const towns = [{ kind: "town", name: "Northtown", x: 0, y: 0 }, { kind: "fuel", name: "Pump", x: 900, y: 0 }];
    expect(nearestName(towns, { x: 1000, y: 0 })).toBe("Near Northtown");
    expect(nearestName(towns, { x: 9000, y: 10 })).toBe("At 9,000, 10");
  });
});

describe("voice and arrival on the second screen", () => {
  afterEach(() => vi.useRealTimers());
  const way: Way = { name: "Mine", x: 1000, y: 0, lengthM: 1000, road: true, path: [[0, 0], [1000, 0]], turns: [], seconds: 600, times: [0, 600], measured: 1 };
  const job = { id: "j1", loadedAt: "", fromName: "Mine", fromX: 1000, fromY: 0, toName: "Mill", toX: 5000, toY: 0, cargoName: "Coal", amount: 30 };
  it("shows the arrival, and speaks only when it is turned on", async () => {
    localStorage.clear();
    vi.useFakeTimers({ now: new Date(2026, 11, 29, 21, 0), toFake: ["Date"] });
    const ask = vi.fn<AskWay>(() => Promise.resolve({ way }));
    const say = vi.fn<(text: string) => void>();
    const client = new QueryClient();
    const hot = [{ kind: "coolant_high", severity: "warning" as const, message: "The coolant is getting hot: 101 °C." }];
    const choose = vi.fn();
    const at = (x: number, on: boolean) => (
      <QueryClientProvider client={client}><Cockpit m={{ speedKmh: 50 }} me={{ x, y: 0, headingDeg: 0 }} mates={[]} rangeM={null} warnings={hot} job={job} status="Live" ask={ask} measure={undefined} voice={{ on, set: () => undefined, say }} choice={noChoice} onChoice={choose} onMap={() => undefined} onClose={() => undefined} /></QueryClientProvider>
    );
    const view = render(at(500, false));
    const sign = () => screen.getByRole("status", { name: "Navigation" }).textContent;
    await waitFor(() => expect(sign()).toContain("5 min, arrival about 21:05"));
    expect(say).not.toHaveBeenCalled();
    act(() => view.rerender(at(510, true)));
    expect(say.mock.calls.flat()).toEqual(["Load at Mine. 500 metres, about 5 minutes.", hot[0]?.message]);
    act(() => view.rerender(at(520, true)));
    expect(say).toHaveBeenCalledTimes(2);
    act(() => view.rerender(at(950, true)));
    expect(say.mock.lastCall).toEqual(["You have arrived at Mine."]);
    expect(screen.getByRole("button", { name: "Voice on" })).toBeTruthy();
    fireEvent.click(screen.getByText("Nearest fuel"));
    expect(choose).toHaveBeenCalledWith({ ...noChoice, fuel: "now" });
  });
  it("writes estimated times in minutes", () => {
    expect([20, 95, 3600, 4300].map(minutes)).toEqual(["less than a minute", "2 min", "1 h", "1 h 12 min"]);
  });
});
