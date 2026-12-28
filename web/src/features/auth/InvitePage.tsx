import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button, Check, Input, Loaded, Notice } from "../../components/ui";
import { call, errorText, pb, signIn } from "../../lib/api";
import { useUser } from "../../lib/data";
import { dateTime } from "../../lib/format";
import { roleNames } from "../company/roles";
import type { Role } from "../../types";
import { Frame } from "./Frame";
import { DiscordButton, Or } from "./DiscordButton";
import { useServerConfig } from "./LoginPage";

interface Preview {
  companyId: string;
  companyName: string;
  role: Role;
  invitedBy: string;
  alreadyMember: boolean;
  expiresAt: string;
}

export function InvitePage() {
  // The secret stays in the URL fragment, which browsers do not send to servers.
  const [token] = useState(() => window.location.hash.slice(1));
  const user = useUser();
  const navigate = useNavigate();
  const client = useQueryClient();
  const preview = useQuery({ queryKey: ["invite", token, user?.id], retry: false, queryFn: () => call<Preview>("POST", "/invitations/preview", { token }) });
  const config = useServerConfig().data;
  const [share, setShare] = useState(true);
  const [mode, setMode] = useState<"new" | "existing">("new");
  const [name, setName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const join = async (p: Preview) => {
    setBusy(true);
    setError("");
    try {
      if (!pb.authStore.isValid && mode === "existing") await signIn(email, password);
      const account = pb.authStore.isValid ? undefined : { email, name, password };
      await call("POST", "/invitations/accept", { token, shareLocation: share, account });
      if (account) await signIn(email, password);
      localStorage.setItem("fleet.company", p.companyId);
      await client.invalidateQueries();
      navigate("/agents", { replace: true });
    } catch (e) {
      setError(errorText(e));
      setBusy(false);
    }
  };
  return (
    <Frame title="Join an organization">
      <Loaded query={preview}>
        {(p) =>
          p.alreadyMember ? (
            <div className="grid gap-4">
              <p>You are already a member of {p.companyName}.</p>
              <Button tone="primary" onClick={() => navigate("/", { replace: true })}>
                Open the dashboard
              </Button>
            </div>
          ) : (
            <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void join(p); }}>
              <p>
                {p.invitedBy || "A member"} invites you to <strong>{p.companyName}</strong> as {roleNames[p.role].toLowerCase()}. The invitation is valid until {dateTime(p.expiresAt)}.
              </p>
              {error && <Notice tone="bad">{error}</Notice>}
              {user ? (
                <p>You join as {user.name}.</p>
              ) : (
                <>
                  {config?.discord && (
                    <>
                      <DiscordButton invitation={token} onError={setError} />
                      <Or />
                    </>
                  )}
                  {mode === "new" && <Input label="Your name" hint="Shown next to your vehicle on the map." autoComplete="nickname" required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />}
                  <Input label="E-mail" type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} />
                  <Input label="Password" type="password" autoComplete={mode === "new" ? "new-password" : "current-password"} minLength={mode === "new" ? 10 : undefined} hint={mode === "new" ? "At least 10 characters." : undefined} required value={password} onChange={(e) => setPassword(e.target.value)} />
                  <Button tone="quiet" className="justify-self-start px-0" onClick={() => setMode(mode === "new" ? "existing" : "new")}>
                    {mode === "new" ? "I already have an account" : "I need a new account"}
                  </Button>
                </>
              )}
              <Check label="Show my position on the shared map" hint="Members see your name, vehicle, driving data and trips. This switch controls only your position in the game world. You can change it at any time." checked={share} onChange={setShare} />
              <Button tone="primary" type="submit" busy={busy}>
                Join {p.companyName}
              </Button>
            </form>
          )
        }
      </Loaded>
    </Frame>
  );
}
