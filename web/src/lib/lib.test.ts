import { ClientResponseError } from "pocketbase";
import { afterEach, describe, expect, it, vi } from "vitest";
import { keepSignedIn, pb } from "./api";
import { applyEvent } from "./data";
import { applyAffine, corners, firstView, fromLatLng, imageMatrix, toLatLng } from "./coords";
import { UNAVAILABLE, age, distance, duration, gear, num, withUnit } from "./format";
import { agentOnline, defaultThresholds, describe as text, freshness } from "./freshness";

describe("format", () => {
  it("never turns an unknown value into zero", () => {
    for (const v of [null, undefined]) {
      expect(withUnit(v, "L")).toBe(UNAVAILABLE);
      expect(distance(v)).toBe(UNAVAILABLE);
      expect(duration(v)).toBe(UNAVAILABLE);
      expect(gear(v)).toBe(UNAVAILABLE);
    }
    expect(num(Number.NaN)).toBeNull();
    expect(withUnit(0, "km/h")).toBe("0 km/h");
  });
  it("formats values", () => {
    expect(distance(950)).toBe("950 m");
    expect(distance(12_340)).toBe("12.3 km");
    expect(duration(59)).toBe("59 s");
    expect(duration(3_725)).toBe("1 h 2 min");
    expect([-1, -2, 0, 7].map(gear)).toEqual(["R", "R2", "N", "7"]);
    expect(age(0.4)).toBe("just now");
    expect(age(7_300)).toBe("2 h ago");
  });
});

describe("freshness", () => {
  const now = Date.parse("2026-12-28T15:00:20Z");
  const at = (seconds: number, status: "driving" | "ended" | "paused" = "driving") => ({ observedAt: new Date(now - seconds * 1000).toISOString().replace("T", " "), status });
  it("follows the 5 and 15 second thresholds", () => {
    expect(freshness(at(1), now, defaultThresholds)).toBe("live");
    expect(freshness(at(5), now, defaultThresholds)).toBe("live");
    expect(freshness(at(6), now, defaultThresholds)).toBe("stale");
    expect(freshness(at(16), now, defaultThresholds)).toBe("lost");
    expect(freshness(at(1, "ended"), now, defaultThresholds)).toBe("ended");
  });
  it("does not call an old observation driving", () => {
    expect(text(at(1), now, defaultThresholds)).toBe("Driving");
    expect(text(at(1, "paused"), now, defaultThresholds)).toBe("Game paused");
    expect(text(at(60), now, defaultThresholds)).toBe("Not driving now");
  });
  it("separates the agent's connection from the game", () => {
    const seen = new Date(now - 20_000).toISOString();
    expect(agentOnline({ lastSeen: seen, revokedAt: "" }, now, defaultThresholds)).toBe(true);
    expect(agentOnline({ lastSeen: seen, revokedAt: seen }, now, defaultThresholds)).toBe(false);
    expect(agentOnline({ lastSeen: "", revokedAt: "" }, now, defaultThresholds)).toBe(false);
  });
});

describe("coordinates", () => {
  it("round-trips and does not mirror the world", () => {
    const [lat, lng] = toLatLng(120, -45);
    expect(fromLatLng({ lat, lng })).toEqual({ x: 120, y: -45 });
    // Seen from above, +Y is to the right of +X: on screen X points right and Y down.
    expect(toLatLng(10, 0)[1]).toBeGreaterThan(toLatLng(0, 0)[1]);
    expect(toLatLng(0, 10)[0]).toBeLessThan(toLatLng(0, 0)[0]);
  });
  it("opens where something is, not at the origin of the world", () => {
    const truck = { x: -52_000, y: 31_000 };
    expect(firstView([truck], [])).toEqual([truck, truck]);
    const town = [{ x: -51_000, y: 30_000 }, { x: -50_000, y: 31_500 }];
    expect(firstView([truck], town)).toEqual(corners([truck, ...town])); // close together: show both
    expect(firstView([{ x: 90_000, y: 0 }], town)).toEqual([{ x: 90_000, y: 0 }, { x: 90_000, y: 0 }]); // far apart: the vehicle
    expect(firstView([], town)).toEqual(corners(town));
    expect(firstView([], [])).toEqual([]);
  });
  it("applies transforms", () => {
    expect(applyAffine({ a: 2, b: 0, c: 5, d: 0, e: 3, f: -1 }, 10, 10)).toEqual({ x: 25, y: 29 });
    expect(imageMatrix(100, 50, { x: 10, y: 20 }, { x: 210, y: 20 }, { x: 10, y: 120 })).toBe("matrix(2,0,0,2,10,20)");
  });
});

describe("session", () => {
  const token = `x.${btoa(JSON.stringify({ exp: 4_000_000_000 }))}.x`;
  const day = 86_400_000;
  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    pb.authStore.clear();
  });
  it("is renewed once a day and ends only when the server rejects it", async () => {
    const refresh = vi.spyOn(pb.collection("users"), "authRefresh").mockResolvedValue({} as never);
    await keepSignedIn(10 * day);
    expect(refresh).not.toHaveBeenCalled(); // not signed in
    pb.authStore.save(token);
    await keepSignedIn(10 * day);
    await keepSignedIn(10 * day + 5000);
    expect(refresh).toHaveBeenCalledTimes(1);
    refresh.mockRejectedValueOnce(new ClientResponseError({ status: 0 }));
    await keepSignedIn(12 * day);
    expect(pb.authStore.isValid).toBe(true); // only the network failed
    refresh.mockRejectedValueOnce(new ClientResponseError({ status: 401 }));
    await keepSignedIn(14 * day);
    expect(pb.authStore.isValid).toBe(false);
  });
});

describe("realtime events", () => {
  const a = { id: "a", v: 1 };
  const b = { id: "b", v: 1 };
  it("updates lists in place", () => {
    expect(applyEvent([a, b], { action: "update", record: { id: "a", v: 2 } })).toEqual([{ id: "a", v: 2 }, b]);
    expect(applyEvent([a], { action: "create", record: b })).toEqual([a, b]);
    expect(applyEvent([a, b], { action: "delete", record: a })).toEqual([b]);
    expect(applyEvent([a, b], { action: "create", record: b })).toHaveLength(2); // delivered twice
    expect(applyEvent(undefined, { action: "create", record: b })).toBeUndefined();
  });
});
