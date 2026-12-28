import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Button, Input, Notice } from "../../components/ui";
import { call, errorText, pb } from "../../lib/api";
import { ClientResponseError } from "pocketbase";
import { Frame } from "./Frame";

export async function signIn(email: string, password: string): Promise<void> {
  try {
    await pb.collection("users").authWithPassword(email.trim(), password);
  } catch (e) {
    if (e instanceof ClientResponseError && e.status === 400) throw new Error("The e-mail address or password is wrong.", { cause: e });
    throw e;
  }
}

export function LoginPage() {
  const config = useQuery({ queryKey: ["config"], queryFn: () => call<{ allowRegistration: boolean }>("GET", "/config") });
  const [register, setRegister] = useState(false);
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      if (register) await call("POST", "/register", { email, name, password });
      await signIn(email, password);
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <Frame title={register ? "Create an account" : "Sign in"}>
      <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
        {error && <Notice tone="bad">{error}</Notice>}
        {register && <Input label="Name" hint="Members of your organization see this name." autoComplete="nickname" required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />}
        <Input label="E-mail" type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
        <Input label="Password" type="password" autoComplete={register ? "new-password" : "current-password"} minLength={register ? 10 : undefined} hint={register ? "At least 10 characters." : undefined} required value={password} onChange={(e) => setPassword(e.target.value)} />
        <Button tone="primary" type="submit" busy={busy}>
          {register ? "Create account" : "Sign in"}
        </Button>
        {config.data?.allowRegistration ? (
          <Button tone="quiet" onClick={() => setRegister(!register)}>
            {register ? "I already have an account" : "Create an account"}
          </Button>
        ) : (
          <p className="text-sm text-soft">New here? Ask a member of your organization for an invitation link.</p>
        )}
      </form>
    </Frame>
  );
}
