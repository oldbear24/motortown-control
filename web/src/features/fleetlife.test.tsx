import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { vehicleNumber } from "../lib/vehicle";
import type { MapPlace, Order, Rank } from "../types";
import { Cockpit } from "./cockpit/Cockpit";
import { noChoice } from "./cockpit/guide";
import { type ConditionTrip, wearRates } from "./condition/ConditionView";
import { AllValues } from "./driving/AllValues";
import { TripStatsPanel, per100Km } from "./driving/TripStats";
import { Warnings } from "./driving/Warnings";
import { jobText, progress } from "./jobs/jobs";
import { PlaceToggles, usePlaces } from "./map/places";
import type { WorldMap } from "./map/worldMap";
import { measures, periodRange, rank } from "./ranking/RankingPage";

describe("ranking", () => {
  const r = (driver: string, change: Partial<Rank>): Rank => ({ driver, trips: 1, distanceM: 0, movingS: 0, deliveredKg: 0, deliveries: 0, jobs: 0, earned: null, fuelUsedL: 0, fuelPer100Km: null, fuelPer100Tkm: null, hardPer100Km: null, speedingShare: null, ...change });
  const by = (key: string) => measures.find((m) => m.key === key) ?? (measures[0] as (typeof measures)[0]);
  it("puts the best first and gives no place without a value", () => {
    const list = [r("a", { distanceM: 5, hardPer100Km: 9 }), r("b", { distanceM: 9 }), r("c", { distanceM: 5, hardPer100Km: 1 })];
    expect(rank(list, by("distanceM")).map((x) => [x.r.driver, x.place])).toEqual([["b", 1], ["a", 2], ["c", 2]]);
    expect(rank(list, by("hardPer100Km")).map((x) => [x.r.driver, x.place])).toEqual([["c", 1], ["a", 2], ["b", null]]);
  });
  it("uses calendar weeks from Monday", () => {
    const sunday = new Date(2026, 11, 27, 15);
    expect(new Date(periodRange("week", sunday).from).getDate()).toBe(21);
    expect(new Date(periodRange("last", sunday).from).getDate()).toBe(14);
    expect(periodRange("last", sunday).to).toBe(periodRange("week", sunday).from);
    expect(new Date(periodRange("week", new Date(2026, 11, 28, 1)).from).getDate()).toBe(28);
  });
});

describe("jobs", () => {
  const o = { cargoName: "Coal", amount: 30, fromName: "Pit", toName: "Mill", targetKg: 30_000, deliveredKg: 0, deliveries: 0, loadedAt: "" } satisfies Partial<Order>;
  it("describes a job and its progress", () => {
    expect(jobText(o)).toBe("30 × Coal, Pit to Mill");
    expect(jobText({ ...o, amount: null })).toBe("Coal, Pit to Mill");
    expect(progress(o)).toBe("Not loaded yet");
    expect(progress({ ...o, loadedAt: "2026-12-28 15:00:00.000Z" })).toBe("Loaded, on the way");
    expect(progress({ ...o, deliveries: 1, deliveredKg: 12_340 })).toBe("12.3 of about 30.0 t delivered");
    expect(progress({ ...o, deliveries: 1, deliveredKg: 500, targetKg: null })).toBe("0.5 t delivered");
  });
});

describe("trip values", () => {
  it("does not calculate with too little or unknown data", () => {
    expect(per100Km(20, 50_000)).toBe(40);
    expect(per100Km(20, 500)).toBeNull();
    expect(per100Km(null, 50_000)).toBeNull();
  });
  it("shows style and performance, and unknown as unknown", () => {
    const stats = { hardBrakes: 2, sharpTurns: null, speedingS: 30, limitS: 120, idleS: 60, autopilotS: 0, styleM: 50_000, tonneKm: 500, zeroTo100S: null, brake100M: 72 };
    render(<TripStatsPanel trip={{ distanceM: 50_000, fuelUsedL: 20, energyUsedKwh: null, stats, balanceChange: -1500 }} currency="W" />);
    const value = (k: string) => screen.getByText(k).nextSibling?.textContent;
    expect(value("Fuel for 100 km")).toBe("40.0 L");
    expect(value("Fuel for 100 tonne-km")).toBe("4.0 L");
    expect(value("Sharp turns")).toBe("Not available");
    expect(value("Over the speed limit")).toBe("25 % of the time");
    expect(value("Braking from 100 km/h")).toBe("about 72 m");
    expect(value("Change of your money")).toBe("-1,500 W");
  });
  it("estimates how long tyres last and ignores repairs", () => {
    const trip = (start: number, end: number, distanceM: number | null): ConditionTrip => ({ id: "", startedAt: "", endedAt: "", distanceM, vehicleRef: null, vehicle: "", vehicleName: "", condition: { wheels: [{ f: 1, r: 0, start, end }], engineStart: null, engineEnd: null, maxCoolantC: null, maxTireC: null, maxBrakeC: null, maxPowerKw: null, overheatedS: 0 } });
    const [rate] = wearRates([trip(0.5, 0.6, 50_000), trip(0, 0.1, 50_000)]); // a new tyre in between
    expect(rate?.now).toBe(0.1);
    expect(((1 - 0.1) / (rate?.perM ?? 0)) / 1000).toBeCloseTo(450);
    expect(wearRates([trip(0, 0.1, 5_000)])[0]?.perM).toBeNull();
    expect(wearRates([trip(0, 0.1, null)])[0]?.perM).toBeNull();
  });
});

const show = (ui: ReactNode) => render(<QueryClientProvider client={new QueryClient()}>{ui}</QueryClientProvider>);

describe("second screen", () => {
  it("shows warnings and marks what is wrong", () => {
    const close = vi.fn();
    localStorage.clear();
    show(<Cockpit choice={noChoice} onChoice={() => undefined} me={null} mates={[]} onMap={() => undefined} m={{ speedKmh: 97, speedLimitKmh: 80, gear: -1, coolantTempC: 104, fuelPercent: 40, rpm: 1000, maxRpm: 2000, wheels: [{ f: 1, r: -1, tire: 80, brake: 1, damage: 0.72 }, { f: 1, r: 1, tire: 82, brake: 1, damage: 0.1 }] }} rangeM={123_000} warnings={[{ kind: "coolant_high", severity: "warning", message: "The coolant is getting hot: 104 °C." }]} status="Live" onClose={close} />);
    expect(screen.getByRole("alert").textContent).toContain("getting hot");
    expect(screen.getByText("R")).toBeTruthy();
    expect(screen.getByText("lasts about 123.0 km")).toBeTruthy();
    expect(screen.getByText("80 / 82")).toBeTruthy();
    fireEvent.click(screen.getByText("Close"));
    expect(close).toHaveBeenCalled();
  });
  it("works without any data", () => {
    show(<Cockpit choice={noChoice} onChoice={() => undefined} me={null} mates={[]} onMap={() => undefined} m={{}} rangeM={null} warnings={null} status="No driving data yet" onClose={() => undefined} />);
    expect(screen.getByText("No driving data yet")).toBeTruthy();
    expect(render(<Warnings list={[]} />).container.innerHTML).toBe("");
  });
});

describe("vehicle numbers", () => {
  it("counts positive IDs only", () => {
    expect(["10", "0", "-1", "-6", "", undefined].map((gameId) => vehicleNumber({ gameId }))).toEqual(["10", "", "", "", "", ""]);
    render(<AllValues m={{}} vehicle={{ name: "Semi", key: "semi", gameId: "-6" }} />);
    expect(screen.getByText("-6 (not an owned vehicle)")).toBeTruthy();
  });
});

describe("points of interest", () => {
  const places: MapPlace[] = [{ kind: "house", name: "H", x: 1, y: 1 }, { kind: "fuel", name: "F", x: 1, y: 1 }, { kind: "town", name: "T", x: 1, y: 1 }, { kind: "ice_rink", name: "New kind", x: 1, y: 1 }];
  it("can be chosen by kind, and the choice is remembered", () => {
    localStorage.clear();
    const shown: string[][] = [];
    const map = { setPlaces: (list: { name: string }[]) => shown.push(list.map((p) => p.name)) } as unknown as WorldMap;
    const Toggles = () => <PlaceToggles places={usePlaces(map, places)} />;
    const first = render(<Toggles />);
    expect(shown.at(-1)).toEqual(["F", "T"]);
    fireEvent.click(screen.getByLabelText("Houses (1)"));
    fireEvent.click(screen.getByLabelText("Fuel (1)"));
    fireEvent.click(screen.getByLabelText("Ice rink (1)"));
    expect(shown.at(-1)).toEqual(["H", "T", "New kind"]);
    first.unmount();
    render(<Toggles />);
    expect(shown.at(-1)).toEqual(["H", "T", "New kind"]);
  });
});
