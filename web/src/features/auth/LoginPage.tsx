import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router-dom";
import { Button, Input, Notice } from "../../components/ui";
import { ProfileNeeded, type ServerConfig, call, errorText, signIn } from "../../lib/api";
import { DiscordButton, Or } from "./DiscordButton";
import { Frame } from "./Frame";

export function useServerConfig() {
  return useQuery({ queryKey: ["config"], staleTime: 60_000, queryFn: () => call<ServerConfig>("GET", "/config") });
}

/** Shown for every address that needs a sign-in. The address stays, so the page opens afterwards. */
export function LoginPage() {
  const config = useServerConfig().data;
  const [mode, setMode] = useState<"login" | "register" | "profile">("login");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    setError("");
    try {
      if (mode === "register") await call("POST", "/register", { email, name, password });
      await signIn(email, password, mode === "profile" ? name : undefined);
    } catch (e) {
      if (e instanceof ProfileNeeded) setMode("profile");
      else setError(errorText(e));
      setBusy(false);
    }
  };
  const title = { login: "Sign in", register: "Create an account", profile: "Create your profile" }[mode];
  return (
    <Frame title={title}>
      <div className="grid gap-4">
        {config?.setupNeeded && mode === "login" && (
          <Notice tone="warn">
            This server has no administrator yet. <Link to="/setup" className="font-semibold underline">Set it up</Link>
          </Notice>
        )}
        {error && <Notice tone="bad">{error}</Notice>}
        {config?.discord && mode !== "profile" && (
          <>
            <DiscordButton onError={setError} />
            <Or />
          </>
        )}
        <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void submit(); }}>
          {mode === "profile" && <p>You signed in as an administrator. Choose the name that members of your organizations see. From now on, this form opens your profile directly.</p>}
          {mode !== "login" && <Input label="Name" hint={mode === "register" ? "Members of your organization see this name." : undefined} autoComplete="nickname" required autoFocus maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />}
          {mode !== "profile" && (
            <>
              <Input label="E-mail" type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
              <Input label="Password" type="password" autoComplete={mode === "register" ? "new-password" : "current-password"} minLength={mode === "register" ? 10 : undefined} hint={mode === "register" ? "At least 10 characters." : undefined} required value={password} onChange={(e) => setPassword(e.target.value)} />
            </>
          )}
          <Button tone="primary" type="submit" busy={busy}>
            {{ login: "Sign in", register: "Create account", profile: "Create profile" }[mode]}
          </Button>
        </form>
        {mode === "profile" ? null : config?.allowRegistration ? (
          <Button tone="quiet" onClick={() => setMode(mode === "register" ? "login" : "register")}>
            {mode === "register" ? "I already have an account" : "Create an account"}
          </Button>
        ) : (
          !(config?.discord && config.discordSignup) && <p className="text-sm text-soft">New here? Ask a member of your organization for an invitation link.</p>
        )}
      </div>
    </Frame>
  );
}
