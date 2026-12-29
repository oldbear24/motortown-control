import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Button, Input, Loaded, Notice, Page, Panel, Status, useFeedback } from "../../components/ui";
import { pb } from "../../lib/api";
import { DiscordButton } from "../auth/DiscordButton";
import { useServerConfig } from "../auth/LoginPage";
import { PushPanel } from "./PushPanel";

export default function ProfilePage() {
  const { user } = useApp();
  const { say, fail } = useFeedback();
  const client = useQueryClient();
  const config = useServerConfig().data;
  const [name, setName] = useState(user.name);
  const [p, setP] = useState({ old: "", next: "", repeat: "" });
  const [problem, setProblem] = useState("");
  const links = useQuery({ queryKey: ["external", user.id], queryFn: () => pb.collection("_externalAuths").getFullList({ filter: pb.filter("recordRef = {:id}", { id: user.id }) }) });
  const saveName = async () => {
    try {
      const record = await pb.collection("users").update(user.id, { name: name.trim() });
      pb.authStore.save(pb.authStore.token, record);
      await client.invalidateQueries({ queryKey: ["collection", "memberships"] });
      say("Name saved");
    } catch (e) {
      fail(e);
    }
  };
  const savePassword = async () => {
    if (p.next !== p.repeat) return fail(new Error("The two new passwords are different."));
    try {
      await pb.collection("users").update(user.id, { oldPassword: p.old, password: p.next, passwordConfirm: p.repeat });
      await pb.collection("users").authWithPassword(user.email, p.next); // the change ended all sessions
      setP({ old: "", next: "", repeat: "" });
      say("Password changed. Other devices were signed out.");
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Page title="My profile" intro={user.email}>
      <Panel title="Name">
        <form className="flex flex-wrap items-end gap-3" onSubmit={(e) => { e.preventDefault(); void saveName(); }}>
          <div className="min-w-60 flex-1">
            <Input label="Name shown to other members" required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
          </div>
          <Button tone="primary" type="submit" disabled={!name.trim() || name.trim() === user.name}>Save name</Button>
        </form>
      </Panel>
      {config?.discord && (
        <Panel title="Discord">
          <Loaded query={links}>
            {(list) =>
              list.some((l) => l.provider === "discord") ? (
                <Status tone="good">Connected. You can sign in with Discord.</Status>
              ) : (
                <div className="grid max-w-md gap-3">
                  <p>Connect Discord to sign in without a password. Your current password keeps working.</p>
                  {problem && <Notice tone="bad">{problem}</Notice>}
                  <DiscordButton label="Connect Discord" onError={setProblem} onDone={() => { void links.refetch(); say("Discord connected"); }} />
                </div>
              )
            }
          </Loaded>
        </Panel>
      )}
      <PushPanel />
      <Panel title="Password">
        <form className="grid gap-4 sm:grid-cols-3" onSubmit={(e) => { e.preventDefault(); void savePassword(); }}>
          <Input label="Current password" type="password" autoComplete="current-password" required value={p.old} onChange={(e) => setP({ ...p, old: e.target.value })} />
          <Input label="New password" type="password" autoComplete="new-password" minLength={10} required hint="At least 10 characters." value={p.next} onChange={(e) => setP({ ...p, next: e.target.value })} />
          <Input label="Repeat the new password" type="password" autoComplete="new-password" required value={p.repeat} onChange={(e) => setP({ ...p, repeat: e.target.value })} />
          <div className="sm:col-span-3">
            <Button tone="primary" type="submit">Change password</Button>
          </div>
        </form>
        <p className="mt-3 text-sm text-soft">If you signed up with Discord or as an administrator, you have no separate password here yet. The operator of the server can set one.</p>
      </Panel>
    </Page>
  );
}
