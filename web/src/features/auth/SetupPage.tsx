import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Input, Notice } from "../../components/ui";
import { errorText, setUpServer } from "../../lib/api";
import { Frame } from "./Frame";
import { useServerConfig } from "./LoginPage";

export function SetupPage() {
  const config = useServerConfig().data;
  const navigate = useNavigate();
  const client = useQueryClient();
  const [code, setCode] = useState(() => window.location.hash.slice(1));
  const [linked] = useState(!!code);
  const [f, setF] = useState({ name: "", email: "", password: "", repeat: "" });
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    if (f.password !== f.repeat) return setError("The two passwords are different.");
    setBusy(true);
    setError("");
    try {
      await setUpServer(code, { name: f.name, email: f.email, password: f.password });
      await client.invalidateQueries({ queryKey: ["config"] });
      navigate("/welcome", { replace: true });
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  if (config && !config.setupNeeded)
    return (
      <Frame title="Set up this server">
        <p className="mb-4">This server already has an administrator.</p>
        <Button tone="primary" onClick={() => navigate("/", { replace: true })}>Sign in</Button>
      </Frame>
    );
  return (
    <Frame title="Set up this server">
      <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
        <p>Create the administrator. You use the same e-mail address and password here and in the administration at <code>/_/</code>.</p>
        {error && <Notice tone="bad">{error}</Notice>}
        {!linked && <Input label="Setup code" required autoComplete="off" hint="The server writes a setup link into its log when it starts. In Coolify, open Logs. The code is the part after #." value={code} onChange={(e) => setCode(e.target.value)} />}
        <Input label="Your name" hint="Shown to members of your organizations." autoComplete="nickname" required maxLength={60} value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        <Input label="E-mail" type="email" autoComplete="username" required value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} />
        <Input label="Password" type="password" autoComplete="new-password" minLength={10} hint="At least 10 characters. This account can do everything, so use a long one." required value={f.password} onChange={(e) => setF({ ...f, password: e.target.value })} />
        <Input label="Repeat the password" type="password" autoComplete="new-password" required value={f.repeat} onChange={(e) => setF({ ...f, repeat: e.target.value })} />
        <Button tone="primary" type="submit" busy={busy}>Create administrator</Button>
      </form>
    </Frame>
  );
}
