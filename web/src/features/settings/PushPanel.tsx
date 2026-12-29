import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Check, Notice, Panel, Status, useFeedback } from "../../components/ui";
import { type PushKind, chosenKinds, disablePush, enablePush, needsHomeScreen, pushActive, pushKinds, pushSupported, testPush } from "../../lib/push";

/** Notifications of this browser or phone. */
export function PushPanel() {
  const { say, fail } = useFeedback();
  const [kinds, setKinds] = useState<PushKind[]>(chosenKinds);
  const [busy, setBusy] = useState(false);
  const active = useQuery({ queryKey: ["push-active"], queryFn: pushActive });
  const act = async (work: () => Promise<void>, done: string) => {
    setBusy(true);
    try {
      await work();
      say(done);
    } catch (e) {
      fail(e);
    }
    await active.refetch();
    setBusy(false);
  };
  const change = (kind: PushKind, on: boolean) => {
    const next = on ? [...kinds, kind] : kinds.filter((k) => k !== kind);
    setKinds(next);
    if (active.data) void act(() => enablePush(next), "Saved");
  };
  let problem = "";
  if (!pushSupported()) problem = needsHomeScreen() ? "On an iPhone or iPad, first add this website to the home screen: Share, Add to Home Screen. Then open it from there." : "This browser supports no notifications, or the website is not opened over HTTPS.";
  return (
    <Panel title="Notifications on this device">
      {problem ? (
        <Notice tone="info">{problem}</Notice>
      ) : (
        <div className="grid max-w-xl gap-4">
          <p>Get a message on this device, also while the website is closed. Every device has its own setting.</p>
          {pushKinds.map(([kind, label, hint]) => <Check key={kind} label={label} hint={hint} checked={kinds.includes(kind)} disabled={busy} onChange={(on) => change(kind, on)} />)}
          {active.data ? (
            <div className="flex flex-wrap items-center gap-3">
              <Status tone="good">Turned on</Status>
              <Button busy={busy} onClick={() => void act(testPush, "Sent. It should appear in a few seconds.")}>Send a test</Button>
              <Button tone="quiet" onClick={() => void act(disablePush, "Notifications are off")}>Turn off</Button>
            </div>
          ) : (
            <Button tone="primary" className="justify-self-start" busy={busy} disabled={!kinds.length} onClick={() => void act(() => enablePush(kinds), "Notifications are on")}>Turn on</Button>
          )}
          <p className="text-sm text-soft">The message travels through the push service of your browser, for example Google, Apple or Mozilla. It is encrypted, so only this device can read it.</p>
        </div>
      )}
    </Panel>
  );
}
