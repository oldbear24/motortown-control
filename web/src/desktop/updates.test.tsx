import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { FeedbackProvider } from "../components/ui";
import type { AppState, UpdateState } from "./local";
import { UpdateNotice, UpdateSettings } from "./Updates";

const state = (update: Partial<UpdateState>, connected = false) =>
  ({ connected, settings: { autoUpdate: true }, update: { enabled: true, phase: "", version: "", problem: "", driving: false, ...update } }) as unknown as AppState;
const calls: string[] = [];
function answer(status: number, body: unknown) {
  vi.stubGlobal("fetch", vi.fn((path: string, init: RequestInit) => {
    calls.push(`${init.method} ${path} ${String(init.body ?? "")}`.trim());
    return Promise.resolve(new Response(JSON.stringify(body), { status }));
  }));
}
afterEach(() => {
  vi.unstubAllGlobals();
  calls.length = 0;
});

describe("updates of the app", () => {
  it("offers a version that is ready, but not during a drive", async () => {
    answer(200, null);
    const { rerender } = render(<FeedbackProvider><UpdateNotice s={state({ phase: "loading", version: "1.3.0" })} /></FeedbackProvider>);
    expect(screen.queryByRole("status")).toBeNull();
    rerender(<FeedbackProvider><UpdateNotice s={state({ phase: "ready", version: "1.3.0", driving: true })} /></FeedbackProvider>);
    expect((screen.getByRole("button") as HTMLButtonElement).disabled).toBe(true);
    expect(screen.getByText(/after your drive/)).toBeTruthy();
    rerender(<FeedbackProvider><UpdateNotice s={state({ phase: "ready", version: "1.3.0" })} /></FeedbackProvider>);
    fireEvent.click(screen.getByText("Restart and update"));
    await waitFor(() => expect(calls).toEqual(["POST /local/update/restart"]));
  });
  it("says where updates come from and can be turned off", async () => {
    answer(200, null);
    const { rerender } = render(<FeedbackProvider><UpdateSettings s={state({}, true)} /></FeedbackProvider>);
    expect(screen.getByText(/from the server of your organization/)).toBeTruthy();
    rerender(<FeedbackProvider><UpdateSettings s={state({ phase: "failed", version: "1.3.0", problem: "the downloaded file is damaged" })} /></FeedbackProvider>);
    expect(screen.getByText(/GitHub/)).toBeTruthy();
    expect(screen.getByText("Version 1.3.0 could not be installed: the downloaded file is damaged.")).toBeTruthy();
    fireEvent.click(screen.getByLabelText("Update automatically"));
    await waitFor(() => expect(calls).toEqual(['POST /local/settings {"autoUpdate":false}']));
  });
  it("leaves development versions alone", () => {
    render(<FeedbackProvider><UpdateSettings s={state({ enabled: false })} /></FeedbackProvider>);
    expect(screen.queryByLabelText("Update automatically")).toBeNull();
  });
});
