import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Button, Check, Input, Loaded, Panel, Status, useFeedback } from "../../components/ui";
import { call, query } from "../../lib/api";

export function DiscordPanel() {
  const { company } = useApp();
  const { say, fail } = useFeedback();
  const [url, setUrl] = useState("");
  const status = useQuery({ queryKey: ["discord", company.id], queryFn: () => call<{ available: boolean; configured: boolean; enabled: boolean; weekly: boolean }>("GET", `/integrations/discord${query({ company: company.id })}`) });
  const save = async (enabled: boolean, webhookUrl?: string, weekly?: boolean) => {
    try {
      await call("POST", "/integrations/discord", { company: company.id, enabled, webhookUrl, weekly });
      setUrl("");
      say(weekly !== undefined ? "Saved" : enabled ? "Discord messages turned on" : "Discord messages turned off");
      await status.refetch();
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Panel title="Discord">
      <Loaded query={status}>
        {(s) =>
          !s.available ? (
            <p className="text-soft">Not available: the server administrator has to set an encryption key first.</p>
          ) : (
            <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void save(true, url); }}>
              <p>Warnings, finished jobs and a summary of each week can also be posted to a Discord channel. The messages contain names of drivers. <Status tone={s.enabled ? "good" : "idle"}>{s.enabled ? "On" : "Off"}</Status></p>
              <Input label={s.configured ? "Replace the webhook URL" : "Webhook URL"} type="password" autoComplete="off" required placeholder="https://discord.com/api/webhooks/…" hint="Stored encrypted and never shown again." value={url} onChange={(e) => setUrl(e.target.value)} />
              {s.configured && <Check label="Summary of the week" hint="Every Monday at 8 in the time zone of the organization." checked={s.weekly} onChange={(on) => void save(s.enabled, undefined, on)} />}
              <div className="flex gap-2">
                <Button tone="primary" type="submit">Turn on</Button>
                {s.configured && <Button onClick={() => void save(false, "")}>Turn off and forget the URL</Button>}
              </div>
            </form>
          )
        }
      </Loaded>
    </Panel>
  );
}
