import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Input, Notice, Select } from "../../components/ui";
import { call, errorText } from "../../lib/api";
import { signOut } from "../../lib/signout";
import type { Company } from "../../types";
import { Frame } from "./Frame";

/** The Windows app opens this page. It answers to a port that only this PC can reach. */
export function answerAddress(search: string, hash: string, code: string): string | null {
  const port = Number(new URLSearchParams(search).get("port"));
  const state = hash.replace(/^#/, "");
  if (!Number.isInteger(port) || port < 1024 || port > 65535 || !/^[\w-]{32}$/.test(state)) return null;
  return `http://127.0.0.1:${port}/callback?${new URLSearchParams({ state, code })}`;
}

export function ConnectAppPage({ user, companies }: { user: { name: string }; companies: Company[] }) {
  const [{ search, hash }] = useState(() => ({ search: window.location.search, hash: window.location.hash }));
  const pc = (new URLSearchParams(search).get("name") ?? "").slice(0, 60) || "My PC";
  const demo = new URLSearchParams(search).get("demo") === "1";
  const usable = companies.filter((c) => c.isDemo === demo);
  const [company, setCompany] = useState(usable[0]?.id ?? "new");
  const [name, setName] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const client = useQueryClient();
  const allow = async () => {
    setBusy(true);
    setError("");
    try {
      let id = company;
      if (id === "new") {
        ({ id } = await call<{ id: string }>("POST", "/companies", { name, demo, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone }));
        await client.invalidateQueries({ queryKey: ["companies"] });
        setCompany(id);
      }
      const { code } = await call<{ code: string }>("POST", "/pairing/codes", { company: id });
      localStorage.setItem("fleet.company", id);
      const address = answerAddress(search, hash, code);
      if (address) window.location.assign(address);
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  const refuse = answerAddress(search, hash, "");
  if (!refuse)
    return (
      <Frame title="Connect your PC">
        <p>This address is incomplete. Start the connection again in the Windows app.</p>
      </Frame>
    );
  return (
    <Frame title={`Connect “${pc}”`}>
      <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void allow(); }}>
        <p>
          The Windows app on this PC wants to send your drives as <strong>{user.name}</strong>. Members of the organization see your vehicle, driving data and trips, and your position unless you hide it.
        </p>
        {error && <Notice tone="bad">{error}</Notice>}
        <Select label="Organization" value={company} onChange={(e) => setCompany(e.target.value)} options={[...usable.map((c): [string, string] => [c.id, c.name]), ["new", demo ? "Create a new demo…" : "Create a new one…"]]} />
        {company === "new" && <Input label="Name of the new organization" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />}
        <Button tone="primary" type="submit" busy={busy}>Connect this PC</Button>
        <div className="flex justify-between">
          <Button tone="quiet" onClick={() => window.location.assign(refuse)}>Do not connect</Button>
          <Button tone="quiet" onClick={() => void signOut()}>Use another account</Button>
        </div>
        <p className="text-sm text-soft">Only continue if you have just started this in the app.</p>
      </form>
    </Frame>
  );
}
