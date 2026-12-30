import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Wheel } from "../../types";
import { Dashboard } from "./Dashboard";
import { WeightPanel } from "./WeightPanel";
import type { Values } from "./values";
import { weights } from "./weight";

/** A truck of 10 t with two axles. The weights are for the front left, front right, rear left and rear right wheel. */
const truck = (kg: number[], more: Values = {}): Values => ({
  vehicleWeightKg: 10_000, grossWeightKg: 10_000, trailerCount: 0,
  wheels: kg.map((x, i): Wheel => ({ f: i < 2 ? 3 : -1, r: i % 2 ? 1.2 : -1.2, tire: 40, brake: 60, damage: 0, loadN: x * 9.80665 })),
  ...more,
});
const semi = (kg: number[]) => truck(kg, { grossWeightKg: 30_000, trailerCount: 1 });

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
    const { rerender } = render(<WeightPanel m={semi([3000, 3000, 5000, 5000])} />);
    const wheels = screen.getByRole("list", { name: "Weight by wheel, from front to rear" });
    expect(within(wheels).getAllByText("3,000 kg")).toHaveLength(2);
    expect(within(wheels).getAllByText("31 %")).toHaveLength(2);
    const trailer = within(screen.getByRole("region", { name: "Trailer" }));
    for (const t of ["20,000 kg", "about 6,000 kg", "about 14,000 kg"]) expect(trailer.getByText(t)).toBeTruthy();
    rerender(<WeightPanel m={semi([4000, 3000, 5000, 5000])} />);
    expect(within(wheels).getByText("3,500 kg")).toBeTruthy();
    rerender(<WeightPanel m={semi([1500, 1500, 3000, 3000])} />);
    expect(screen.getByText("Rests on your vehicle")).toBeTruthy();
  });
  it("says so when the trailer lifts the truck, or when nothing can be told", () => {
    const { rerender } = render(<WeightPanel m={semi([3000, 3000, 1000, 1000])} />);
    expect(screen.getByText("Lifts your vehicle by").nextSibling?.textContent).toBe("about 2,000 kg");
    rerender(<WeightPanel m={truck([2550, 2550, 2550, 2550], { grossWeightKg: 40_000, trailerCount: 3 })} />);
    expect(within(screen.getByRole("region", { name: "Trailers" })).getByText("Almost nothing")).toBeTruthy();
    expect(screen.getByText("about 30,000 kg")).toBeTruthy();
    rerender(<WeightPanel m={truck([0, 0, 0, 0])} />);
    expect(screen.getByText(/does not say how much/)).toBeTruthy();
    rerender(<WeightPanel m={{}} />);
    expect(screen.queryByText("Weight on the wheels")).toBeNull();
  });
  it("explains why nothing is known about the tyres of a trailer", () => {
    const view = (m: Values) => <Dashboard title="Truck" subtitle="" status="" m={m} />;
    const { rerender } = render(view(semi([3000, 3000, 5000, 5000])));
    expect(screen.getByText(/does not say how worn or how hot the tyres of a trailer are/)).toBeTruthy();
    rerender(view(truck([2500, 2500, 2500, 2500])));
    expect(screen.queryByText(/tyres of a trailer/)).toBeNull();
  });
});
