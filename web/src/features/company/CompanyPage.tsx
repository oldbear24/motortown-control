import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useApp } from "../../app/context";
import { Button, Check, Copy, Dialog, Input, Loaded, Notice, Page, Panel, Select, Table, useFeedback } from "../../components/ui";
import { call, download, pb } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { dateTime, parseTime } from "../../lib/format";
import type { AuditEvent, Invitation, Membership, Role } from "../../types";
import { roleHelp, roleNames } from "./roles";

const auditText: Record<string, string> = {
  "company.create": "created the organization", "company.export": "exported the data", "invitation.create": "created an invitation", "invitation.revoke": "withdrew an invitation", "member.join": "joined",
  "member.role": "changed a role", "member.remove": "removed a member", "member.share_location": "changed location sharing", "pairing.code": "created a pairing code", "agent.pair": "connected a PC", "agent.unpair": "disconnected a PC",
  "agent.revoke": "revoked an agent", "agent.rotate": "renewed an agent credential", "integration.discord": "changed Discord alerts", "route_graph.upload": "added roads", "map.clear_driven": "cleared the driven roads",
};

export default function CompanyPage() {
  const { company, user, members, can, memberName } = useApp();
  const { say, fail, confirm } = useFeedback();
  const client = useQueryClient();
  const [inviting, setInviting] = useState(false);
  const invitations = useCollection<Invitation>("invitations", can.manage ? company.id : "");
  const now = useNow();
  const act = async (work: () => Promise<unknown>, done: string) => {
    try {
      await work();
      say(done);
      await client.invalidateQueries({ queryKey: ["collection"] });
    } catch (e) {
      fail(e);
    }
  };
  const remove = async (m: Membership) => {
    const self = m.user === user.id;
    const name = memberName(m.user);
    if (!(await confirm({ title: self ? `Leave ${company.name}?` : `Remove ${name}?`, body: "Their agents are disconnected at once and they lose access. Recorded trips stay in the organization.", action: self ? "Leave organization" : "Remove member" }))) return;
    await act(() => call("DELETE", `/members/${m.id}`), self ? "You left the organization" : "Member removed");
    if (self) await client.invalidateQueries({ queryKey: ["companies"] });
  };
  const open = (invitations.data ?? []).filter((i) => !i.revokedAt && i.useCount < i.maxUses && parseTime(i.expiresAt) > now);
  return (
    <Page title="Organization" actions={can.manage && <Button tone="primary" onClick={() => setInviting(true)}>Invite people</Button>}>
      <LocationSwitch />
      <Panel title="Members">
        <Table caption="Members" head={["Name", "Role", "Position shared", ""]}>
          {members.map((m) => {
            const editable = can.manage && m.role !== "owner" && (can.own || m.role !== "admin");
            return (
              <tr key={m.id}>
                <td><strong>{memberName(m.user)}</strong>{m.user === user.id && " (you)"}</td>
                <td>
                  {editable && m.user !== user.id ? (
                    <select aria-label={`Role of ${memberName(m.user)}`} value={m.role} onChange={(e) => void act(() => call("PATCH", `/members/${m.id}`, { role: e.target.value }), "Role changed")} className="min-h-9 rounded border border-line bg-surface px-2">
                      {(can.own ? (["admin", "dispatcher", "viewer"] as Role[]) : (["dispatcher", "viewer"] as Role[])).map((r) => <option key={r} value={r}>{roleNames[r]}</option>)}
                    </select>
                  ) : (
                    roleNames[m.role]
                  )}
                </td>
                <td>{m.shareLocation ? "Yes" : "No"}</td>
                <td className="text-right">{m.role !== "owner" && (editable || m.user === user.id) && <Button tone="remove" onClick={() => void remove(m)}>{m.user === user.id ? "Leave" : "Remove"}</Button>}</td>
              </tr>
            );
          })}
        </Table>
      </Panel>
      {open.length > 0 && (
        <Panel title="Open invitations">
          <Table caption="Open invitations" head={["For", "Role", "Used", "Valid until", ""]}>
            {open.map((i) => (
              <tr key={i.id}>
                <td>{i.label || "Anyone with the link"}</td>
                <td>{roleNames[i.role]}</td>
                <td>{i.useCount} of {i.maxUses}</td>
                <td>{dateTime(i.expiresAt.replace(" ", "T"))}</td>
                <td className="text-right"><Button tone="remove" onClick={() => void act(() => call("POST", `/invitations/${i.id}/revoke`), "Invitation withdrawn")}>Withdraw</Button></td>
              </tr>
            ))}
          </Table>
        </Panel>
      )}
      {can.manage && <Details />}
      {can.manage && <Audit />}
      <Invite open={inviting} onClose={() => setInviting(false)} />
    </Page>
  );
}

function LocationSwitch() {
  const { company, membership } = useApp();
  const { say, fail } = useFeedback();
  const client = useQueryClient();
  // The switch reacts at once and returns to the saved state if saving fails.
  const [wanted, setWanted] = useState<boolean | null>(null);
  const change = async (on: boolean) => {
    setWanted(on);
    try {
      await call("POST", "/members/share", { company: company.id, shareLocation: on });
      await client.invalidateQueries({ queryKey: ["collection", "memberships"] });
      say(on ? "Your position is visible" : "Your position is hidden");
    } catch (e) {
      fail(e);
    }
    setWanted(null);
  };
  return (
    <Panel title="My location">
      <Check
        label="Show my position on the shared map"
        hint={`Members of ${company.name} see your position while you drive. When this is off, positions from your PC are not stored at all. Your speed, vehicle and trip totals stay visible. Tracks recorded earlier are kept until you delete those trips.`}
        checked={wanted ?? membership.shareLocation}
        disabled={wanted !== null}
        onChange={(on) => void change(on)}
      />
    </Panel>
  );
}

function Invite({ open, onClose }: { open: boolean; onClose: () => void }) {
  const { company, can } = useApp();
  const { fail } = useFeedback();
  const [f, setF] = useState({ role: "viewer" as Role, label: "", maxUses: 1 });
  const [link, setLink] = useState("");
  const [busy, setBusy] = useState(false);
  const create = async () => {
    setBusy(true);
    try {
      // The link uses the address in the browser, which is certainly reachable.
      const { token } = await call<{ token: string }>("POST", "/invitations", { company: company.id, ...f });
      setLink(`${window.location.origin}/invite#${token}`);
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  const close = () => {
    setLink("");
    onClose();
  };
  const roles = (can.own ? ["viewer", "dispatcher", "admin"] : ["viewer", "dispatcher"]) as Role[];
  return (
    <Dialog title={`Invite people to ${company.name}`} open={open} onClose={close}>
      {link ? (
        <div className="grid gap-4">
          <p>Send this link to the people you want to invite. Anyone who has it can join until it is used up or expires.</p>
          <code data-testid="invite-link" className="rounded bg-sunken p-3 text-sm break-all">{link}</code>
          <Notice tone="warn">The link is shown only now. If you lose it, withdraw the invitation and create another one.</Notice>
          <div className="flex justify-end gap-2">
            <Copy text={link} label="Copy link" />
            <Button tone="primary" onClick={close}>Done</Button>
          </div>
        </div>
      ) : (
        <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void create(); }}>
          <Select label="Role" hint={roleHelp[f.role]} value={f.role} onChange={(e) => setF({ ...f, role: e.target.value as Role })} options={roles.map((r) => [r, roleNames[r]])} />
          <Input label="How many people can use the link" type="number" min={1} max={50} required value={f.maxUses} onChange={(e) => setF({ ...f, maxUses: Number(e.target.value) })} />
          <Input label="Who is it for" hint="Optional, helps you to recognize the invitation." maxLength={80} value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} />
          <Button tone="primary" type="submit" busy={busy}>Create link</Button>
        </form>
      )}
    </Dialog>
  );
}

function Details() {
  const { company, can } = useApp();
  const { say, fail } = useFeedback();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [f, setF] = useState({ name: company.name, currencyLabel: company.currencyLabel, timezone: company.timezone });
  const [deleting, setDeleting] = useState(false);
  const [confirmName, setConfirmName] = useState("");
  const save = async () => {
    try {
      await pb.collection("companies").update(company.id, f);
      await client.invalidateQueries({ queryKey: ["companies"] });
      say("Organization saved");
    } catch (e) {
      fail(e);
    }
  };
  const destroy = async () => {
    try {
      await call("POST", `/companies/${company.id}/delete`, { confirmName });
      navigate("/");
      await client.invalidateQueries({ queryKey: ["companies"] });
      say("Organization deleted");
    } catch (e) {
      fail(e);
    }
  };
  const zones = ["UTC", ...Intl.supportedValuesOf("timeZone")];
  return (
    <Panel title="Details">
      <form className="grid gap-4 sm:grid-cols-3" onSubmit={(e) => { e.preventDefault(); void save(); }}>
        <Input label="Name" required maxLength={80} value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
        <Input label="Currency label" maxLength={12} value={f.currencyLabel} onChange={(e) => setF({ ...f, currencyLabel: e.target.value })} />
        <Select label="Time zone" value={f.timezone} onChange={(e) => setF({ ...f, timezone: e.target.value })} options={(zones.includes(f.timezone) ? zones : [f.timezone, ...zones]).map((z) => [z, z || "UTC"])} />
        <div className="flex flex-wrap gap-2 sm:col-span-3">
          <Button tone="primary" type="submit">Save details</Button>
          <Button onClick={() => void download(`/companies/${company.id}/export`, "motortown-export.json").catch(fail)}>Export all data</Button>
          {can.own && <Button tone="remove" onClick={() => setDeleting(true)}>Delete organization</Button>}
        </div>
      </form>
      <Dialog title={`Delete ${company.name}?`} open={deleting} onClose={() => setDeleting(false)}>
        <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void destroy(); }}>
          <p>This deletes the fleet, routes, trips and all recorded data for every member. It cannot be undone. Export the data first if you may need it.</p>
          <Input label={`Type ${company.name} to confirm`} autoComplete="off" value={confirmName} onChange={(e) => setConfirmName(e.target.value)} />
          <div className="flex justify-end gap-2">
            <Button onClick={() => setDeleting(false)}>Cancel</Button>
            <Button tone="danger" type="submit" disabled={confirmName !== company.name}>Delete organization</Button>
          </div>
        </form>
      </Dialog>
    </Panel>
  );
}

function Audit() {
  const { company, memberName } = useApp();
  const events = useCollection<AuditEvent>("audit_events", company.id, { sort: "-created", live: false });
  return (
    <Panel title="Activity">
      <Loaded query={events}>
        {(list) => (
          <ul className="max-h-72 overflow-y-auto">
            {list.slice(0, 200).map((e) => (
              <li key={e.id} className="flex flex-wrap justify-between gap-x-4 border-b border-line/60 py-2 last:border-0">
                <span><strong>{memberName(e.actor)}</strong> {auditText[e.action] ?? (e.action.endsWith(".delete") ? `deleted an entry in ${e.action.split(".")[0]?.replace("_", " ")}` : e.action)}</span>
                <span className="text-soft">{dateTime(e.created.replace(" ", "T"), company.timezone)}</span>
              </li>
            ))}
          </ul>
        )}
      </Loaded>
    </Panel>
  );
}
