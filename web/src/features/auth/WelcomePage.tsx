import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Check, Input, Notice } from "../../components/ui";
import { call, errorText, pb } from "../../lib/api";
import { Frame } from "./Frame";

export function WelcomePage({ user, hasCompany, onCreated }: { user: { name: string }; hasCompany: boolean; onCreated: (id: string) => void }) {
  const [name, setName] = useState("");
  const [currency, setCurrency] = useState("");
  const [demo, setDemo] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const client = useQueryClient();
  const navigate = useNavigate();
  const create = async () => {
    setBusy(true);
    setError("");
    try {
      const { id } = await call<{ id: string }>("POST", "/companies", { name, currencyLabel: currency, demo, timezone: Intl.DateTimeFormat().resolvedOptions().timeZone });
      onCreated(id);
      await client.invalidateQueries({ queryKey: ["companies"] });
      navigate(demo ? "/map" : "/agents", { replace: true });
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <Frame title={hasCompany ? "Create another organization" : `Welcome, ${user.name}`}>
      <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void create(); }}>
        <p>An organization is your shared fleet. You become its owner and can invite other people. If somebody sent you an invitation link, open that link instead.</p>
        {error && <Notice tone="bad">{error}</Notice>}
        <Input label="Organization name" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        <Input label="Currency label" hint="Optional. Used for the amounts you enter." maxLength={12} value={currency} onChange={(e) => setCurrency(e.target.value)} />
        <Check label="Make it a demo" hint="A fictional town with prepared vehicles and routes for simulated data. This cannot be changed later." checked={demo} onChange={setDemo} />
        <Button tone="primary" type="submit" busy={busy}>
          Create organization
        </Button>
        <Button tone="quiet" onClick={() => (hasCompany ? navigate("/") : pb.authStore.clear())}>
          {hasCompany ? "Back" : "Sign out"}
        </Button>
      </form>
    </Frame>
  );
}
