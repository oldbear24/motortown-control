import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Dialog, FeedbackProvider, Status, useFeedback } from "../components/ui";
import type { TrackPoint } from "../types";
import { answerAddress } from "./auth/ConnectAppPage";
import { axles } from "./driving/values";
import { CoolantMeter, LimitSign, Meter } from "./driving/gauges";
import { gridStep } from "./map/worldMap";
import { move, parseOptional, stopList } from "./routes/stops";
import { segments } from "./trips/track";
import { dayRange } from "./trips/TripsPage";

HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
  this.open = true;
};
HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
  this.open = false;
};

describe("gauges", () => {
  it("shows the coolant temperature and only the game's own warning", () => {
    const { rerender } = render(<CoolantMeter celsius={118.4} overheated={false} />);
    expect(screen.getByText("118")).toBeTruthy();
    expect(screen.queryByText("Engine is overheating")).toBeNull();
    rerender(<CoolantMeter celsius={118.4} overheated />);
    expect(screen.getByText("Engine is overheating")).toBeTruthy();
    rerender(<CoolantMeter celsius={null} overheated={null} />);
    expect(screen.getByText("Not available")).toBeTruthy();
  });
  it("distinguishes zero from unknown", () => {
    const { rerender } = render(<Meter label="Fuel" value={0} unit="L" share={0} />);
    expect(screen.queryByText("Not available")).toBeNull();
    rerender(<Meter label="Fuel" value={null} unit="L" share={null} />);
    expect(screen.getByText("Not available")).toBeTruthy();
  });
  it("shows a limit sign only when there is a limit", () => {
    const { rerender } = render(<LimitSign limit={80} />);
    expect(screen.getByRole("img", { name: "Speed limit 80 km/h" })).toBeTruthy();
    rerender(<LimitSign limit={null} />);
    expect(screen.queryByRole("img")).toBeNull();
  });
});

describe("wheels", () => {
  const wheel = (f: number, r: number, damage = 0) => ({ f, r, tire: 80, brake: 200, damage });
  it("orders axles from front to rear and wheels from left to right", () => {
    const got = axles([wheel(-2, 1), wheel(4.1, 1), wheel(-2, -1), wheel(4, -1), wheel(-3.3, -1), wheel(-3.3, 1)]);
    expect(got.map((a) => a.map((w) => [Math.round(w.f), w.r]))).toEqual([[[4, -1], [4, 1]], [[-2, -1], [-2, 1]], [[-3, -1], [-3, 1]]]);
    expect(axles([wheel(1, 0), wheel(-1, 0)])).toHaveLength(2); // a motorcycle
    expect(axles([wheel(5.63, 1.2), wheel(5.25, -1.2), wheel(-0.3, 1.4), wheel(-0.3, -1.4), wheel(-1.5, 1.4), wheel(-1.5, -1.4)]).map((a) => a.length)).toEqual([2, 2, 2]); // full lock
  });
});

describe("the answer to the Windows app", () => {
  const state = "a".repeat(32);
  it("goes to this PC only", () => {
    expect(answerAddress("?port=50123", `#${state}`, "CODE")).toBe(`http://127.0.0.1:50123/callback?state=${state}&code=CODE`);
    for (const [search, hash] of [["?port=80", `#${state}`], ["?port=1.5", `#${state}`], ["?port=evil.example", `#${state}`], ["", `#${state}`], ["?port=50123", ""], ["?port=50123", "#x&code=y"]]) expect(answerAddress(search as string, hash as string, "CODE")).toBeNull();
  });
});

describe("tracks", () => {
  const point = (x: number | null, brk = false): TrackPoint => ({ at: "", position: x === null ? null : { x, y: 0, z: 0 }, break: brk, metrics: { speedKmh: 1 } });
  it("does not connect points across a gap", () => {
    expect(segments([point(1), point(2), point(50, true), point(51), point(null), point(60), point(61)])).toEqual([
      [{ x: 1, y: 0 }, { x: 2, y: 0 }],
      [{ x: 50, y: 0 }, { x: 51, y: 0 }],
      [{ x: 60, y: 0 }, { x: 61, y: 0 }],
    ]);
    expect(segments([])).toEqual([]);
    expect(segments([point(1), { ...point(9), via: [[4, 2], [6, 2]] }])).toEqual([[{ x: 1, y: 0 }, { x: 4, y: 2 }, { x: 6, y: 2 }, { x: 9, y: 0 }]]);
  });
});

describe("route helpers", () => {
  it("reorders and prints stops", () => {
    expect(move(["a", "b", "c"], 0, 2)).toEqual(["b", "c", "a"]);
    expect(move(["a", "b"], 0, -1)).toEqual(["a", "b"]);
    const stop = { x: 10.4, y: -5, label: "Mill", dwellSeconds: 20, action: "stop" as const, point: "", cargo: "", amount: null };
    expect(stopList("Line 7", [stop, { ...stop, label: "", dwellSeconds: 0 }], true)).toBe("Line 7\n1. Mill (X 10 m, Y -5 m, wait 20 s)\n2. Unnamed stop (X 10 m, Y -5 m)\nThen back to stop 1.");
  });
  it("keeps empty input unknown", () => {
    expect(parseOptional("")).toBeNull();
    expect(parseOptional("abc")).toBeNull();
    expect(parseOptional("0")).toBe(0);
    expect(parseOptional("1,5")).toBe(1.5);
  });
  it("includes the last day of a range", () => {
    const r = dayRange("2026-12-01", "2026-12-01");
    expect(Date.parse(r.to) - Date.parse(r.from)).toBe(86_400_000);
  });
  it("chooses readable grid steps", () => {
    for (const scale of [0.01, 0.1, 1, 4]) {
      const px = gridStep(scale) * scale;
      expect(px).toBeGreaterThanOrEqual(90);
      expect(px).toBeLessThan(240);
    }
  });
});

describe("components", () => {
  it("renders user text as text", () => {
    render(<Status tone="good">{"<img src=x onerror=alert(1)>"}</Status>);
    expect(document.querySelector("img")).toBeNull();
  });
  it("asks before a destructive action", async () => {
    const result = vi.fn();
    function Ask() {
      const { confirm } = useFeedback();
      return <button type="button" onClick={() => void confirm({ title: "Delete?", body: "Gone.", action: "Delete trip" }).then(result)}>open</button>;
    }
    render(<FeedbackProvider><Ask /></FeedbackProvider>);
    fireEvent.click(screen.getByText("open"));
    fireEvent.click(await screen.findByText("Delete trip"));
    await vi.waitFor(() => expect(result).toHaveBeenCalledWith(true));
  });
  it("closes dialogs", () => {
    const close = vi.fn();
    render(<Dialog title="T" open onClose={close}>x</Dialog>);
    fireEvent.click(screen.getByLabelText("Close"));
    expect(close).toHaveBeenCalled();
  });
});
