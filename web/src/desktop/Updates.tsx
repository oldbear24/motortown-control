import { useState } from "react";
import { Button, Check, useFeedback } from "../components/ui";
import { type AppState, local } from "./local";

/** Says that a new version is ready. Without a visible window, the app installs it by itself. */
export function UpdateNotice({ s }: { s: AppState }) {
  const { fail } = useFeedback();
  const [busy, setBusy] = useState(false);
  const { phase, version, driving } = s.update;
  if (phase !== "ready") return null;
  const restart = async () => {
    setBusy(true);
    try {
      await local("POST", "/update/restart");
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };
  return (
    <div role="status" className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 border-b border-line bg-sign-soft px-4 py-2">
      <p>
        <strong>Version {version} is ready.</strong> {driving ? "You can install it after your drive." : s.settings.autoUpdate ? "It is also installed by itself when you close this window." : ""}
      </p>
      <Button tone="primary" busy={busy} disabled={driving} onClick={() => void restart()}>{busy ? "Restarting" : "Restart and update"}</Button>
    </div>
  );
}

export function UpdateSettings({ s }: { s: AppState }) {
  const { say, fail } = useFeedback();
  const [busy, setBusy] = useState(false);
  const { enabled, phase, version, problem } = s.update;
  if (!enabled) return <p className="text-sm text-soft">This is a development version. It is not updated automatically.</p>;
  const change = async (on: boolean) => {
    try {
      await local("POST", "/settings", { autoUpdate: on });
      say(on ? "The app keeps itself up to date" : "Automatic updates are off");
    } catch (e) {
      fail(e);
    }
  };
  const look = async () => {
    setBusy(true);
    try {
      await local("POST", "/update/check");
      const { update } = await local<AppState>("GET", "/state");
      say(update.phase === "ready" ? `Version ${update.version} is ready` : "You have the newest version");
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  return (
    <div className="grid gap-2">
      <Check
        label="Update automatically"
        hint={`New versions come ${s.connected ? "from the server of your organization" : "from the project's page on GitHub"}. They are installed only while you are not driving and this window is closed.`}
        checked={s.settings.autoUpdate} onChange={(on) => void change(on)}
      />
      {phase === "failed" && <p className="text-bad">Version {version} could not be installed: {problem}.</p>}
      <Button className="justify-self-start" busy={busy || phase === "loading"} onClick={() => void look()}>{busy || phase === "loading" ? "Looking for updates" : "Look for updates"}</Button>
    </div>
  );
}
