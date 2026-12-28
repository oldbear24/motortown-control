import { useMemo, useState } from "react";
import { useApp } from "../../app/context";
import { Button, Check, Dialog, Empty, Input, Loaded, Notice, Page, Select, Status, Table, TextArea, useFeedback } from "../../components/ui";
import { pb } from "../../lib/api";
import { useCollection, useNow } from "../../lib/data";
import { age, parseTime } from "../../lib/format";
import { ageSeconds, describe, freshness } from "../../lib/freshness";
import type { DriverType, LiveState, Route, Vehicle } from "../../types";

const types: [Vehicle["type"], string][] = [["car", "Car"], ["truck", "Truck"], ["bus", "Bus"], ["taxi", "Taxi"], ["trailer", "Trailer"], ["emergency", "Emergency"], ["other", "Other"]];
const drivers: [DriverType, string][] = [["self", "Me or a member"], ["human", "Another player"], ["ai", "Company AI driver"], ["unassigned", "Nobody"]];
const observed: [Vehicle["observedStatus"], string][] = [["", "No observation"], ["driving", "Driving"], ["idle", "Idle"], ["loading", "Loading"], ["stuck", "Stuck"], ["parked", "Parked"], ["unknown", "Unknown"]];
const nameOf = <T extends string>(list: [T, string][], v: T) => list.find(([k]) => k === v)?.[1] ?? v;

export default function FleetPage() {
  const { company, can, thresholds, memberName } = useApp();
  const now = useNow();
  const vehicles = useCollection<Vehicle>("vehicles", company.id);
  const live = useCollection<LiveState>("live_vehicle_states", company.id);
  const routes = useCollection<Route>("routes", company.id);
  const [filter, setFilter] = useState({ text: "", driver: "", data: "" });
  const [edit, setEdit] = useState<Partial<Vehicle> | null>(null);
  const rows = useMemo(
    () =>
      (vehicles.data ?? [])
        .map((v) => ({ v, state: live.data?.find((s) => s.vehicle === v.id) }))
        .filter(({ v, state }) => {
          const isLive = !!state && freshness(state, now, thresholds) === "live";
          return (
            `${v.label} ${v.model}`.toLowerCase().includes(filter.text.toLowerCase()) &&
            (!filter.driver || v.driverType === filter.driver) &&
            (!filter.data || (filter.data === "live") === isLive)
          );
        }),
    [vehicles.data, live.data, filter, now, thresholds],
  );
  return (
    <Page
      title="Fleet"
      intro="Your organization's vehicles. Live data appears for vehicles driven by a member with a connected agent."
      actions={can.plan && <Button tone="primary" onClick={() => setEdit({ type: "truck", driverType: "self", active: true })}>Add vehicle</Button>}
    >
      <Notice tone="info">Company AI drivers have no live status: the game does not currently provide this field through verified supported sources available to this installation. You can note what you see in the game instead.</Notice>
      <Loaded query={vehicles}>
        {(all) =>
          !all.length ? (
            <Empty title="No vehicles yet">
              <p>Add the vehicles you own and those driven by company AI, then assign them to routes.</p>
            </Empty>
          ) : (
            <>
              <div className="grid gap-3 sm:grid-cols-3">
                <Input label="Search" type="search" value={filter.text} onChange={(e) => setFilter({ ...filter, text: e.target.value })} />
                <Select label="Driver" value={filter.driver} onChange={(e) => setFilter({ ...filter, driver: e.target.value })} options={[["", "All drivers"], ...drivers]} />
                <Select label="Data" value={filter.data} onChange={(e) => setFilter({ ...filter, data: e.target.value })} options={[["", "All vehicles"], ["live", "Live data now"], ["none", "No live data"]]} />
              </div>
              <Table caption="Vehicles" head={["Vehicle", "Type", "Driver", "Route", "Status", ""]}>
                {rows.map(({ v, state }) => (
                  <tr key={v.id} className={v.active ? "" : "text-soft"}>
                    <td>
                      <strong>{v.label}</strong>
                      <span className="block text-sm text-soft">{v.model || "Model not entered"}{v.active ? "" : ", out of service"}</span>
                    </td>
                    <td>{nameOf(types, v.type)}</td>
                    <td>{v.assignedUser ? memberName(v.assignedUser) : nameOf(drivers, v.driverType)}</td>
                    <td>{routes.data?.find((r) => r.id === v.assignedRoute)?.name ?? "None"}</td>
                    <td><VehicleStatus v={v} state={state} now={now} /></td>
                    <td className="text-right">{can.plan && <Button tone="quiet" aria-label={`Edit ${v.label}`} onClick={() => setEdit(v)}>Edit</Button>}</td>
                  </tr>
                ))}
              </Table>
              {!rows.length && <p className="text-soft">No vehicle matches the filters.</p>}
            </>
          )
        }
      </Loaded>
      <Dialog title={edit?.id ? "Edit vehicle" : "Add vehicle"} open={!!edit} onClose={() => setEdit(null)} wide>
        {edit && <VehicleForm initial={edit} routes={routes.data ?? []} onDone={() => { setEdit(null); void vehicles.refetch(); }} />}
      </Dialog>
    </Page>
  );
}

function VehicleStatus({ v, state, now }: { v: Vehicle; state: LiveState | undefined; now: number }) {
  const { thresholds, memberName } = useApp();
  if (state) {
    const f = freshness(state, now, thresholds);
    return (
      <>
        <Status tone={f === "live" ? "good" : f === "stale" ? "warn" : "idle"}>{describe(state, now, thresholds)}</Status>
        <span className="block text-sm text-soft">{f === "live" ? `Live from ${memberName(state.driver)}` : `Last data ${age(ageSeconds(state, now))}`}</span>
      </>
    );
  }
  if (v.observedAt)
    return (
      <>
        <Status tone={v.observedStatus === "stuck" ? "warn" : "idle"}>{nameOf(observed, v.observedStatus)}</Status>
        <span className="block text-sm text-soft">Noted by {memberName(v.observedBy)} {age((now - parseTime(v.observedAt)) / 1000)}{v.observedNote && `: ${v.observedNote}`}</span>
      </>
    );
  return <span className="text-soft">Unknown</span>;
}

function VehicleForm({ initial, routes, onDone }: { initial: Partial<Vehicle>; routes: Route[]; onDone: () => void }) {
  const { company, members, memberName } = useApp();
  const { say, fail, confirm } = useFeedback();
  const [v, setV] = useState({
    label: initial.label ?? "", model: initial.model ?? "", type: initial.type ?? "truck", driverType: initial.driverType ?? "self", assignedUser: initial.assignedUser ?? "",
    assignedRoute: initial.assignedRoute ?? "", active: initial.active ?? true, notes: initial.notes ?? "", autoLink: initial.autoLink ?? false,
    capacity: initial.capacity == null ? "" : String(initial.capacity), observedStatus: initial.observedStatus ?? "", observedNote: initial.observedNote ?? "",
  });
  const [busy, setBusy] = useState(false);
  const save = async () => {
    setBusy(true);
    try {
      const body = { ...v, capacity: v.capacity === "" ? null : Number(v.capacity), assignedUser: v.driverType === "self" ? v.assignedUser : "" };
      if (initial.id) await pb.collection("vehicles").update(initial.id, body);
      else await pb.collection("vehicles").create({ ...body, company: company.id });
      say("Vehicle saved");
      onDone();
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };
  const remove = async () => {
    if (!initial.id || !(await confirm({ title: `Delete ${initial.label}?`, body: "Trips of this vehicle are kept, but no longer linked to it.", action: "Delete vehicle" }))) return;
    try {
      await pb.collection("vehicles").delete(initial.id);
      say("Vehicle deleted");
      onDone();
    } catch (e) {
      fail(e);
    }
  };
  return (
    <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <div className="grid gap-4 sm:grid-cols-2">
        <Input label="Name" required maxLength={60} value={v.label} onChange={(e) => setV({ ...v, label: e.target.value })} />
        <Input label="Model" maxLength={80} value={v.model} onChange={(e) => setV({ ...v, model: e.target.value })} />
        <Select label="Type" value={v.type} onChange={(e) => setV({ ...v, type: e.target.value as Vehicle["type"] })} options={types} />
        <Input label="Capacity" hint="Seats or kilograms, optional." type="number" min={0} value={v.capacity} onChange={(e) => setV({ ...v, capacity: e.target.value })} />
        <Select label="Driven by" value={v.driverType} onChange={(e) => setV({ ...v, driverType: e.target.value as DriverType })} options={drivers} />
        {v.driverType === "self" && <Select label="Member" value={v.assignedUser} onChange={(e) => setV({ ...v, assignedUser: e.target.value })} options={[["", "Not assigned"], ...members.map((m): [string, string] => [m.user, memberName(m.user)])]} />}
        <Select label="Route" value={v.assignedRoute} onChange={(e) => setV({ ...v, assignedRoute: e.target.value })} options={[["", "None"], ...routes.map((r): [string, string] => [r.id, r.name])]} />
      </div>
      <fieldset className="grid gap-4 rounded-md border border-line p-4 sm:grid-cols-2">
        <legend className="px-1 font-semibold">What you see in the game</legend>
        <Select label="Status" hint="Saved with your name and the current time." value={v.observedStatus} onChange={(e) => setV({ ...v, observedStatus: e.target.value as Vehicle["observedStatus"] })} options={observed} />
        <Input label="Note" maxLength={300} value={v.observedNote} onChange={(e) => setV({ ...v, observedNote: e.target.value })} />
      </fieldset>
      <TextArea label="Notes" maxLength={2000} value={v.notes} onChange={(e) => setV({ ...v, notes: e.target.value })} />
      <Check label="In service" checked={v.active} onChange={(active) => setV({ ...v, active })} />
      {initial.gameVehicleId && <Check label="Link automatically" hint={`Recognized by the game's vehicle ID ${initial.gameVehicleId}.`} checked={v.autoLink} onChange={(autoLink) => setV({ ...v, autoLink })} />}
      <div className="flex flex-wrap justify-between gap-2">
        {initial.id ? <Button tone="remove" onClick={() => void remove()}>Delete vehicle</Button> : <span />}
        <Button tone="primary" type="submit" busy={busy}>Save vehicle</Button>
      </div>
    </form>
  );
}
