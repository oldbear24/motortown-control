import { render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { Wheel } from "../../types";
import { Dashboard } from "./Dashboard";
import { Rig } from "./Rig";
import { bodyOf, shapeOf } from "./shape";
import type { Values } from "./values";
import { weights } from "./weight";

/** A truck of 10 t with two axles. The weights are for the front left, front right, rear left and rear right wheel. */
const truck = (kg: number[], more: Values = {}): Values => ({
  vehicleWeightKg: 10_000, grossWeightKg: 10_000, trailerCount: 0,
  wheels: kg.map((x, i): Wheel => ({ f: i < 2 ? 3 : -1, r: i % 2 ? 1.2 : -1.2, tire: 40, brake: 60, damage: 0, loadN: x * 9.80665 })),
  ...more,
});
const semi = (kg: number[]) => truck(kg, { cargoWeightKg: 0, grossWeightKg: 30_000, trailerCount: 1, trailerCargoWeightKg: 12_000 });
const view = (m: Values) => <Dashboard title="Truck" subtitle="" status="" m={m} />;
const fact = (name: string) => screen.getByText(name).nextSibling?.textContent;

afterEach(() => vi.useRealTimers());

describe("weight on the wheels", () => {
  it("adds up axles and sides", () => {
    const w = weights([truck([3000, 2000, 2800, 2200])]);
    expect(w?.totalKg).toBeCloseTo(10_000);
    expect(w?.axles.map((a) => [a.name, Math.round(a.kg), a.share.toFixed(2)])).toEqual([["Front axle", 5000, "0.50"], ["Rear axle", 5000, "0.50"]]);
    expect([w?.left?.share, w?.right?.share].map((x) => x?.toFixed(2))).toEqual(["0.58", "0.42"]);
    expect(w?.trailers).toBeNull();
  });
  it("averages bumps, but never over a change of the load", () => {
    const calm = weights([truck([3000, 3000, 2000, 2000]), truck([2000, 3000, 2000, 2000]), truck([4000, 3000, 2000, -100])]);
    expect(calm?.wheels.map((x) => Math.round(x.kg))).toEqual([3000, 3000, 2000, 1300]);
    const loaded = weights([truck([1, 1, 1, 1]), truck([3000, 3000, 4000, 4000], { vehicleWeightKg: 14_000, grossWeightKg: 14_000 })]);
    expect(loaded?.totalKg).toBeCloseTo(14_000);
  });
  it("separates what rests on the truck from what the trailer carries itself", () => {
    expect(weights([semi([3000, 3000, 5000, 5000])])?.trailers).toEqual({ count: 1, kg: 20_000, restingKg: expect.closeTo(6000), ownKg: expect.closeTo(14_000) });
    expect(weights([truck([2500, 2500, 2500, 2500], { trailerCount: 1, vehicleWeightKg: undefined })])?.trailers).toBeNull(); // an older game
  });
  it("does not take 0 for a weight", () => {
    expect(weights([truck([0, 0, 0, 0])])).toBeNull();
    expect(weights([{}])).toBeNull();
    expect(weights([])).toBeNull();
    expect(weights([truck([0, 0, 0, 0]), truck([2500, 2500, 2500, 2500])])?.totalKg).toBeCloseTo(10_000);
    const line = weights([{ wheels: [{ f: 1, r: 0, tire: 1, brake: 1, damage: 0, loadN: 1000 }, { f: -1, r: 0, tire: 1, brake: 1, damage: 0, loadN: 1000 }] }]);
    expect([line?.left, line?.right, line?.axles.length]).toEqual([null, null, 2]); // a motorcycle
  });
  it("shows every wheel and the trailer, and collects readings", () => {
    vi.useFakeTimers({ toFake: ["Date"] });
    const { rerender } = render(view(semi([3000, 3000, 5000, 5000])));
    const wheels = screen.getByRole("list", { name: "Weight by wheel, from front to rear" });
    expect(within(wheels).getAllByText("3,000 kg")).toHaveLength(2);
    expect(within(wheels).getAllByText("19 %")).toHaveLength(2);
    expect(fact("Trailer without cargo")).toBe("8,000 kg");
    expect(fact("Trailer rests on your vehicle with")).toBe("about 6,000 kg");
    expect(fact("On the trailer's own wheels")).toBe("about 14,000 kg");
    // The app shows several values per second. Only one of them counts.
    for (let i = 0; i < 5; i++) rerender(view(semi([9000, 3000, 5000, 5000])));
    expect(within(wheels).queryByText("9,000 kg")).toBeNull();
    vi.setSystemTime(Date.now() + 1000);
    rerender(view(semi([4000, 3000, 5000, 5000])));
    expect(within(wheels).getByText("3,500 kg")).toBeTruthy();
    rerender(view({ ...semi([2000, 2000, 2000, 2000]), grossWeightKg: 31_000 })); // loading: at once
    expect(within(wheels).getAllByText("2,000 kg")).toHaveLength(4);
  });
  it("says so when the trailer lifts the truck, or when nothing can be told", () => {
    const { rerender } = render(view(semi([3000, 3000, 1000, 1000])));
    expect(fact("Trailer lifts your vehicle by")).toBe("about 2,000 kg");
    rerender(view(truck([2550, 2550, 2550, 2550], { grossWeightKg: 40_000, trailerCount: 3, trailerCargoWeightKg: 6000 })));
    expect(fact("Trailers rest on your vehicle with")).toBe("Almost nothing");
    expect(fact("On the trailers' own wheels")).toBe("about 30,000 kg");
    expect(screen.getByText(/cargo of all trailers together/)).toBeTruthy();
    rerender(view(truck([0, 0, 0, 0])));
    expect(screen.getByText(/does not say how much/)).toBeTruthy();
    rerender(view({}));
    expect(screen.queryByText("Weight on the wheels")).toBeNull();
    expect(screen.queryByText("Vehicle and cargo")).toBeNull();
  });
  it("explains why nothing is known about the tyres of a trailer", () => {
    const { rerender } = render(view(semi([3000, 3000, 5000, 5000])));
    expect(screen.getByText(/does not say how worn or how hot the tyres of a trailer are/)).toBeTruthy();
    rerender(view(truck([2500, 2500, 2500, 2500])));
    expect(screen.queryByText(/tyres of a trailer/)).toBeNull();
  });
});

describe("the picture of the vehicle", () => {
  const tractor = { key: "Test_Semi", name: "Test Semi" };
  const even = [2500, 2500, 2500, 2500];
  it("follows the axles and puts the trailers behind", () => {
    const one = shapeOf(semi(even), tractor);
    expect(one?.axles.map((x) => Number(x.toFixed(1)))).toEqual([1.3, 5.3]);
    expect(one?.trailers).toHaveLength(1);
    expect(one?.trailers[0]?.x).toBeLessThan(one?.axles[1] ?? 0); // it lies on the rear axle
    const three = shapeOf(truck(even, { trailerCount: 3 }), tractor);
    expect(three?.trailers).toHaveLength(3);
    for (let i = 1; i < 3; i++) expect(three?.trailers[i]?.x).toBeGreaterThan((three?.trailers[i - 1]?.x ?? 0) + (three?.trailers[i - 1]?.length ?? 0));
    const pulled = shapeOf(truck(even, { trailerCount: 1 }), { key: "Tipper", name: "Tipper" });
    expect(pulled?.trailers[0]?.x).toBeGreaterThan(pulled?.vehicleLength ?? 0);
  });
  it("draws nothing without wheels or weights", () => {
    expect(shapeOf({}, tractor)).toBeNull();
    expect(shapeOf({ grossWeightKg: 1000 }, tractor)).toBeNull();
    expect(render(<Rig m={{}} vehicle={tractor} />).container.innerHTML).toBe("");
  });
  it("knows cars, buses, trucks and tractors apart", () => {
    expect([bodyOf(tractor, 7000), bodyOf({ key: "SchoolBus_01", name: "SV" }, 8800), bodyOf({ key: "Town_Bus", name: "" }, 2400), bodyOf({ key: "Tipper", name: "" }, 11_000), bodyOf({ key: "Business", name: "" }, 1200), bodyOf(null, 1200)]).toEqual(["tractor", "bus", "bus", "truck", "car", "car"]);
  });
  it("shows the cargo where it is, with its name from the job", () => {
    const { rerender, container } = render(<Rig m={semi(even)} vehicle={tractor} cargoName="Test Ore" />);
    expect(screen.getByRole("img", { name: "Test Semi with 1 trailer, 12,000 kg of cargo" })).toBeTruthy();
    expect(screen.getByText("12,000 kg").nextSibling?.textContent).toBe("Test Ore");
    expect(container.querySelectorAll("rect.fill-marker")).toHaveLength(1);
    rerender(<Rig m={truck(even, { cargoWeightKg: 0, trailerCount: 2, trailerCargoWeightKg: 0 })} vehicle={tractor} cargoName="Test Ore" />);
    expect(screen.getByRole("img", { name: "Test Semi with 2 trailers, without cargo" })).toBeTruthy();
    expect(screen.getByText("Empty")).toBeTruthy();
    expect(screen.queryByText("Test Ore")).toBeNull();
    expect(container.querySelector("rect.fill-marker")).toBeNull();
    rerender(<Rig m={truck(even)} vehicle={{ key: "Tipper", name: "Tipper" }} />); // the game does not say anything about cargo
    expect(screen.getByRole("img", { name: "Tipper" })).toBeTruthy();
    expect(screen.queryByText("Empty")).toBeNull();
  });
});
