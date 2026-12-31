import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { type Target, type Way, follow } from "./guide";
import { Announcer, freshWarnings, spokenMetres, spokenMinutes, spokenRadio } from "./voice";

interface Drive {
  name: string;
  target: Target;
  way: Way | null;
  steps: { t: number; x: number; y: number; heading: number | null; kmh: number; target?: Target; way?: Way; looking?: boolean; say: string[] }[];
}
// The same drives test the voice of the Windows app.
const drives = JSON.parse(readFileSync(resolve("..", "internal/agent/voice/testdata/drives.json"), "utf8")) as Drive[];

describe("voice", () => {
  it.each(drives.map((d) => [d.name, d] as const))("speaks %s", (_, d) => {
    const voice = new Announcer();
    let { target, way } = d;
    for (const s of d.steps) {
      target = s.target ?? target;
      way = s.way ?? way;
      const said = voice.next({ t: s.t, target, way: s.looking ? undefined : way, x: s.x, y: s.y, headingDeg: s.heading, speedKmh: s.kmh });
      expect([s.t, said]).toEqual([s.t, s.say]);
    }
  });
  it("writes numbers as they are spoken", () => {
    expect([3, 96, 130, 949, 990, 1490, 9940, 12_400].map(spokenMetres)).toEqual(["10 metres", "100 metres", "150 metres", "950 metres", "1 kilometre", "1.5 kilometres", "9.9 kilometres", "12 kilometres"]);
    expect([5, 400, 3600, 5000].map(spokenMinutes)).toEqual(["about a minute", "about 7 minutes", "about 1 h", "about 1 h 23 minutes"]);
  });
  it("reads the CB radio", () => {
    expect(["10-4,  good buddy", "bear … the bridge", "…", "at 110-4"].map((s) => spokenRadio("Anna", s))).toEqual(["Anna on the CB: ten 4, good buddy", "Anna on the CB: bear … the bridge", "", "Anna on the CB: at 110-4"]);
  });
  it("tells a warning once", () => {
    const told = new Map<string, number>();
    const hot = { kind: "coolant_high", message: "The coolant is getting hot." };
    expect(freshWarnings(told, 0, [hot])).toEqual(["The coolant is getting hot."]);
    expect(freshWarnings(told, 60_000, [hot, { kind: "low_fuel", message: "Fuel is at 9 %." }])).toEqual(["Fuel is at 9 %."]);
    expect(freshWarnings(told, 16 * 60_000, [hot])).toEqual(["The coolant is getting hot."]);
  });
});

describe("arrival", () => {
  const way: Way = { name: "Mine", x: 200, y: 0, lengthM: 200, road: true, path: [[0, 0], [100, 0], [200, 0]], turns: [], seconds: 30, times: [0, 10, 30], measured: 1 };
  it("counts the time that is left on the way", () => {
    expect([0, 50, 100, 150, 200].map((x) => follow(way, { x, y: 4 }).leftS)).toEqual([30, 25, 20, 10, 0]);
    expect(follow({ ...way, times: [0, 1] }, { x: 0, y: 0 }).leftS).toBeNull();
  });
});
