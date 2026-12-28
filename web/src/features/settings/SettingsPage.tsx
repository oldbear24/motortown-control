import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Button, Copy, Dialog, Empty, Loaded, Notice, Page, Panel, Status, Table, useFeedback } from "../../components/ui";
import { call } from "../../lib/api";
import { useCapabilities, useCollection, useNow } from "../../lib/data";
import { age, num, parseTime } from "../../lib/format";
import { agentOnline } from "../../lib/freshness";
import type { Agent, Capability } from "../../types";
import { DiscordPanel } from "./DiscordPanel";
import { MapsPanel } from "./MapsPanel";

const gameText: Record<Agent["gameState"], string> = { "": "No information yet", no_data: "No telemetry received yet", invalid: "Wrong format selected in the game", receiving: "Receiving telemetry", interrupted: "Not driving now" };

export default function SettingsPage() {
  const { company, user, can, thresholds, memberName } = useApp();
  const agents = useCollection<Agent>("agents", company.id);
  const capabilities = useCapabilities(company.id);
  const { say, fail, confirm } = useFeedback();
  const now = useNow();
  const [adding, setAdding] = useState(false);
  const revoke = async (a: Agent) => {
    if (!(await confirm({ title: `Revoke ${a.name}?`, body: "The PC can no longer send data and must be paired again. Recorded trips are kept.", action: "Revoke agent" }))) return;
    try {
      await call("POST", "/agents/revoke", { agentId: a.id });
      say("Agent revoked");
    } catch (e) {
      fail(e);
    }
  };
  return (
    <Page title="Agents" intro="The agent is a small Windows program. It reads the game's telemetry on your PC and sends it here." actions={<Button tone="primary" onClick={() => setAdding(true)}>Connect my PC</Button>}>
      <Panel title="Connected PCs">
        <Loaded query={agents}>
          {(all) => {
            const active = all.filter((a) => !a.revokedAt);
            return !active.length ? (
              <Empty title="No PC is connected">
                <p>Every member connects the PC on which they play.</p>
              </Empty>
            ) : (
              <Table caption="Agents" head={["PC", "Connection", "Game", "Waiting", "Dropped", "Version", ""]}>
                {active.map((a) => {
                  const online = agentOnline(a, now, thresholds);
                  return (
                    <tr key={a.id}>
                      <td><strong>{a.name}</strong><span className="block text-sm text-soft">{memberName(a.registeredBy)}</span></td>
                      <td>
                        <Status tone={online ? "good" : "bad"}>{online ? "Online" : "Offline"}</Status>
                        <span className="block text-sm text-soft">{a.lastSeen ? age((now - parseTime(a.lastSeen)) / 1000) : "Never connected"}</span>
                      </td>
                      <td>{online ? <Status tone={a.gameState === "receiving" ? "good" : a.gameState === "invalid" ? "bad" : "idle"}>{gameText[a.gameState]}</Status> : <span className="text-soft">Unknown</span>}<span className="block text-sm text-soft">{a.health?.detectedFormat}</span></td>
                      <td>{num(a.health?.queuedSamples) ?? "–"}</td>
                      <td>{num(a.health?.droppedSamples) ?? "–"}</td>
                      <td>{a.version}{Math.abs(a.clockOffsetMs) > 60_000 && <span className="block text-sm text-warn">PC clock is {age(Math.abs(a.clockOffsetMs) / 1000).replace(" ago", "")} off</span>}</td>
                      <td className="text-right">{(can.manage || a.registeredBy === user.id) && <Button tone="remove" aria-label={`Revoke ${a.name}`} onClick={() => void revoke(a)}>Revoke</Button>}</td>
                    </tr>
                  );
                })}
              </Table>
            );
          }}
        </Loaded>
      </Panel>
      <MapsPanel />
      {can.manage && <DiscordPanel />}
      <Panel title="Available data">
        <Loaded query={capabilities}>
          {(c) => (
            <>
              <CapabilityTable title="Your own vehicle" rows={c.capabilities.filter((x) => x.group === "own_vehicle")} />
              <CapabilityTable title="Company AI vehicles" rows={c.capabilities.filter((x) => x.group === "ai_fleet")} />
              <p className="mt-4 text-sm text-soft">Detailed samples are kept for {num(c.retention.sampleHours)} hours and tracks for {num(c.retention.trackHours / 24)} days. Trip summaries stay until somebody deletes them.</p>
            </>
          )}
        </Loaded>
      </Panel>
      <AddAgent open={adding} onClose={() => setAdding(false)} agents={agents.data ?? []} />
    </Page>
  );
}

const fieldNames: Record<string, string> = {
  position: "Position", headingDeg: "Direction", speedKmh: "Speed", rpm: "Engine speed", gear: "Gear", fuelL: "Fuel in litres", fuelPercent: "Fuel in percent", energyKwh: "Battery energy", odometerKm: "Odometer",
  grossWeightKg: "Total weight", cargoWeightKg: "Cargo weight", trailerCargoWeightKg: "Trailer cargo weight", trailerCount: "Number of trailers", speedLimitKmh: "Speed limit", destinationDistanceM: "Distance to destination",
  engineDamage: "Engine damage", coolantTempC: "Coolant temperature", engineOverheated: "Overheating warning", aiDriving: "Autopilot", moneyBalance: "Money balance", speed: "Speed", status: "Status", fuel: "Fuel", cargo: "Cargo",
  revenue: "Income", identity: "Vehicle and driver", assignedRoute: "Assigned route", observation: "Observation",
};
const states: Record<Capability["status"], [tone: "good" | "idle" | "bad", text: string]> = { observed: ["good", "Received"], documented: ["idle", "Possible, not received yet"], unsupported: ["bad", "Not provided by the game"], manual: ["idle", "Entered by you"] };

function CapabilityTable({ title, rows }: { title: string; rows: Capability[] }) {
  return (
    <details className="border-b border-line py-2" open={title.startsWith("Company")}>
      <summary className="py-1 font-semibold">{title}</summary>
      <ul className="grid gap-x-8 py-2 sm:grid-cols-2">
        {rows.map((r) => (
          <li key={r.field} title={r.note} className="flex justify-between gap-4 py-1">
            <span>{fieldNames[r.field] ?? r.field}</span>
            <Status tone={states[r.status][0]}>{states[r.status][1]}</Status>
          </li>
        ))}
      </ul>
    </details>
  );
}

function AddAgent({ open, onClose, agents }: { open: boolean; onClose: () => void; agents: Agent[] }) {
  const { company, user, thresholds } = useApp();
  const { fail } = useFeedback();
  const now = useNow();
  const config = useQuery({ queryKey: ["config"], staleTime: 60_000, queryFn: () => call<{ agentDownload: boolean }>("GET", "/config") });
  const [code, setCode] = useState<{ code: string; expiresAt: string; createdAt: number } | null>(null);
  const [busy, setBusy] = useState(false);
  const create = async () => {
    setBusy(true);
    try {
      setCode({ ...(await call<{ code: string; expiresAt: string }>("POST", "/pairing/codes", { company: company.id })), createdAt: now });
    } catch (e) {
      fail(e);
    }
    setBusy(false);
  };
  const close = () => {
    setCode(null);
    onClose();
  };
  const left = code ? Math.max(0, Math.round((Date.parse(code.expiresAt) - now) / 1000)) : 0;
  const paired = code && agents.find((a) => a.registeredBy === user.id && parseTime(a.created) >= code.createdAt - 5000);
  const online = !!paired && agentOnline(paired, now, thresholds);
  const command = `.\\agent.exe pair --server ${window.location.origin}`;
  return (
    <Dialog title="Connect my PC" open={open} onClose={close} wide>
      <ol className="grid list-decimal gap-5 pl-5 marker:font-bold">
        <li>
          {config.data?.agentDownload ? (
            <>
              Download both files into the same folder on your gaming PC:{" "}
              <a href="/download/agent.exe" download className="font-semibold text-sign underline">agent.exe</a> and{" "}
              <a href="/download/MotorTownFleetAgent.exe" download className="font-semibold text-sign underline">MotorTownFleetAgent.exe</a>. The programs are not signed, so Windows may ask whether you trust them.
            </>
          ) : (
            <>Copy <code>agent.exe</code> and <code>MotorTownFleetAgent.exe</code> into the same folder on your gaming PC.</>
          )}{" "}
          Open a terminal in that folder and run:
          <div className="mt-2 flex flex-wrap items-center gap-2">
            <code className="rounded bg-sunken px-2 py-1.5 break-all">{command}</code>
            <Copy text={command} label="Copy command" />
          </div>
        </li>
        <li>
          Enter this code when the agent asks for it:
          <div className="mt-2">
            {!code ? (
              <Button tone="primary" busy={busy} onClick={() => void create()}>Create pairing code</Button>
            ) : paired ? (
              <Status tone="good">{paired.name} is paired</Status>
            ) : left > 0 ? (
              <div className="flex flex-wrap items-center gap-3">
                <strong className="rounded bg-sunken px-3 pt-2 pb-1 text-xl tracking-wide" data-testid="pairing-code">{code.code}</strong>
                <Copy text={code.code} label="Copy code" />
                <span className="text-soft">Works once, for {Math.ceil(left / 60)} more minutes</span>
              </div>
            ) : (
              <Button busy={busy} onClick={() => void create()}>The code expired. Create a new one</Button>
            )}
          </div>
        </li>
        {company.isDemo ? (
          <li>Start the simulator with <code className="rounded bg-sunken px-2 py-1">.\agent.exe run --demo</code>. No game is needed.</li>
        ) : (
          <li>
            In the game open <strong>Options, Gameplay</strong> and set:
            <dl className="mt-2 grid max-w-md grid-cols-[auto_1fr] gap-x-6 gap-y-1 rounded bg-ground p-3">
              <dt>Enable Telemetry Output</dt><dd className="font-semibold">On</dd>
              <dt>Telemetry Output Format</dt><dd className="font-semibold">Motor Town v1</dd>
              <dt>Telemetry Target Address</dt><dd className="font-semibold">127.0.0.1</dd>
              <dt>Telemetry Port</dt><dd className="font-semibold">{paired?.health?.listenAddress.split(":").at(-1)?.match(/^\d+$/)?.[0] ?? "33330"}</dd>
            </dl>
          </li>
        )}
        <li>
          {company.isDemo ? "Wait for the connection." : <>Start <code>MotorTownFleetAgent.exe</code> and take the driver's seat of a vehicle.</>}
          <ul className="mt-2 grid gap-1" aria-live="polite">
            <li><Status tone={paired ? "good" : "idle"}>{paired ? "PC paired" : "Waiting for pairing"}</Status></li>
            <li><Status tone={online ? "good" : "idle"}>{online ? "Agent online" : "Waiting for the agent"}</Status></li>
            <li><Status tone={paired?.gameState === "receiving" ? "good" : paired?.gameState === "invalid" ? "bad" : "idle"}>{paired?.gameState === "receiving" ? "Telemetry received" : paired?.gameState === "invalid" ? "Select the Motor Town v1 format" : "Waiting for telemetry"}</Status></li>
          </ul>
        </li>
      </ol>
      {paired?.gameState === "receiving" && <div className="mt-5"><Notice tone="info">Everything works. Your vehicle is on the map.</Notice></div>}
    </Dialog>
  );
}
