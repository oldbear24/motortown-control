import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import samples from "../testdata/samples.json";
import type { Condition, Metrics } from "../types";
import { ConditionView, type ConditionTrip } from "./condition/ConditionView";
import { AllValues } from "./driving/AllValues";
import { History } from "./driving/History";
import { type Values, values, wheelValues } from "./driving/values";

const [truck, electric] = samples as unknown as [Values & Record<string, unknown>, Values & Record<string, unknown>];

/** Every value in a sample as a path, such as "motion.pitch". */
function paths(v: unknown, prefix = ""): string[] {
  if (v === null || typeof v !== "object") return [prefix];
  return Object.entries(v).flatMap(([k, x]) => paths(x, Array.isArray(v) ? prefix : prefix ? `${prefix}.${k}` : k));
}

describe("all values", () => {
  // Written by a test of the app: it contains every value that the app can send.
  it("shows everything that the app sends", () => {
    const shown = new Set([...values.map((v) => v.path), ...wheelValues.map((v) => `wheels.${v.key}`), "wheels.f", "wheels.r", "wheels.surface", "vehicleRef.key", "vehicleRef.name", "vehicleRef.gameId", "position.x", "position.y", "position.z"]);
    const technical = new Set(["sequence", "capturedAt", "source", "protocolVersion", "vehicleRef.classHash", "isDriving"]);
    const missing = [...new Set([truck, electric].flatMap((s) => paths(s)))].filter((p) => !shown.has(p) && !technical.has(p));
    expect(missing).toEqual([]);
  });
  it("has a text for every value of a complete sample", () => {
    const silent = values.filter((v) => v.text(truck) === null && v.text(electric) === null).map((v) => v.path);
    expect(silent).toEqual([]);
    const text = (path: string, m: Values = truck) => values.find((v) => v.path === path)?.text(m);
    expect(text("steering")).toBe("30 % left");
    expect(text("destinationDistanceM")).toBe("5.2 km");
    expect(text("wrongWay")).toBe("Wrong way");
    expect(text("fuelRateLph", electric)).toMatch(/kW$/);
    expect(text("race.lapS")).toBe("0:40.00");
  });
  it("says unknown instead of zero", () => {
    for (const v of values) expect(v.text({}), v.path).toBeNull();
    render(<AllValues m={{ speedKmh: 50, coolantTempC: null } as Values} />);
    expect(screen.getByText("50 km/h")).toBeTruthy();
    expect(screen.getAllByText("Not available").length).toBeGreaterThan(5);
    expect(screen.queryByText("Race")).toBeNull();
  });
  it("names the wheels", () => {
    render(<AllValues m={truck} vehicle={truck.vehicleRef as never} position={truck.position as never} />);
    const row = screen.getByText("Front axle, left").closest("tr") as HTMLElement;
    for (const t of ["12.0 %", "81 °C", "210 °C", "2,447 kg", "55 %", "Asphalt"]) expect(within(row).getByText(t)).toBeTruthy();
  });
});

describe("history", () => {
  const at = (i: number) => new Date(Date.UTC(2026, 11, 28, 15, 0, i * 5)).toISOString();
  const points = Array.from({ length: 20 }, (_, i) => ({
    at: at(i), position: { x: i, y: 0, z: 0 },
    metrics: { ...(truck as Metrics), throttle: i / 20, horn: i < 5, wheels: truck.wheels?.map((w, n) => ({ ...w, damage: 0.1 + (n === 2 ? i * 0.01 : 0) })) },
  }));
  it("shows wear for each axle and every other subject", () => {
    render(<History title="During the trip" points={points} />);
    fireEvent.click(screen.getByRole("button", { name: "Tyres and brakes" }));
    expect(screen.getByRole("figure", { name: /Wear, front axle/ })).toBeTruthy();
    const rear = screen.getByRole("figure", { name: /Wear, rear axle/ });
    fireEvent.click(within(rear).getByText("Show table"));
    expect(within(rear).getByText("29.0")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Show"), { target: { value: "loadN" } });
    expect(screen.getByRole("figure", { name: /Weight on the wheel, front axle/ })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Driving" }));
    expect(screen.getByRole("figure", { name: /Throttle/ })).toBeTruthy();
    expect(screen.queryByRole("figure", { name: /Forward gears/ })).toBeNull(); // did not change
    expect(screen.getByText("Forward gears").nextSibling?.textContent).toBe("12");
    fireEvent.click(screen.getByRole("button", { name: "Lights and signals" }));
    expect(screen.getByText("Horn").nextSibling?.textContent).toBe("On 25 %, Off 75 % of the time");
  });
  it("shows everything at a chosen moment", () => {
    const moved = vi.fn();
    render(<History title="During the trip" points={points} vehicle={{ name: "Test Truck", key: "K" }} onMoment={moved} />);
    fireEvent.change(screen.getByRole("slider"), { target: { value: String(Date.parse(at(4))) } });
    expect(moved).toHaveBeenLastCalledWith({ x: 4, y: 0 }, null);
    expect(screen.getByText("Test Truck")).toBeTruthy();
    expect(screen.getByText("Transmission").nextSibling?.textContent).toBe("Eighteen speed");
  });
  it("copes with recordings of older versions", () => {
    render(<History title="During the trip" points={[{ at: at(0), metrics: { speedKmh: 1 } }, { at: at(1), metrics: { speedKmh: 2, rpm: null } }]} />);
    expect(screen.queryByRole("button", { name: "Tyres and brakes" })).toBeNull();
    expect(screen.getByRole("figure", { name: /Speed/ })).toBeTruthy();
  });
});

describe("vehicle condition", () => {
  const condition = (start: number, end: number): Condition => ({ wheels: [{ f: 2, r: -1, start, end }, { f: 2, r: 1, start: 0, end: 0 }], engineStart: 0, engineEnd: 0.01, maxCoolantC: 90, maxTireC: 80, maxBrakeC: 300, maxPowerKw: null, overheatedS: end > 0.4 ? 12 : 0 });
  const trip = (id: string, day: number, vehicle: string, c: Condition | null): ConditionTrip => ({ id, startedAt: `2026-12-${day}T10:00:00Z`, endedAt: `2026-12-${day}T11:00:00Z`, distanceM: 5000, condition: c, vehicleRef: null, vehicle, vehicleName: `Truck ${vehicle}` });
  it("follows the wear of one vehicle over its trips", () => {
    render(<ConditionView link={(t) => t.id} trips={[trip("t3", 22, "a", condition(0.1, 0.12)), trip("t1", 20, "a", condition(0.3, 0.45)), trip("t2", 21, "b", condition(0.9, 0.95)), trip("old", 10, "a", null)]} />);
    expect((screen.getByLabelText("Vehicle") as HTMLSelectElement).value).toBe("a"); // driven last
    expect([...screen.getByRole("table", { name: "Condition by trip" }).querySelectorAll("tbody tr td:first-child")].map((x) => x.textContent)).toEqual(["t3", "t1"]);
    expect(screen.getByText("30.0 % to 45.0 %")).toBeTruthy();
    expect(screen.getByText("Overheated for 12 s")).toBeTruthy();
    const chart = screen.getByRole("figure", { name: /Wear, axle/ });
    fireEvent.click(within(chart).getByText("Show table"));
    expect([...chart.querySelectorAll("tbody tr td:nth-child(2)")].map((x) => x.textContent)).toEqual(["30.0", "45.0", "10.0", "12.0"]); // a new tyre in between
  });
});
