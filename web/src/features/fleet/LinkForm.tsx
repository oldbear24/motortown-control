import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useApp } from "../../app/context";
import { Button, Check, Input, Notice, Select, useFeedback } from "../../components/ui";
import { call, pb } from "../../lib/api";
import { useCollection } from "../../lib/data";
import type { LiveState, Vehicle, VehicleLink } from "../../types";

const kinds: [Vehicle["type"], string][] = [["truck", "Truck"], ["car", "Car"], ["bus", "Bus"], ["taxi", "Taxi"], ["emergency", "Emergency"], ["other", "Other"]];
const NEW = "+";

/** Says which fleet vehicle was driven. The game reports the model only. */
export function LinkForm({ onClose, drive, vehicles }: { onClose: () => void; drive: Pick<LiveState, "session" | "driver" | "vehicle" | "vehicleRef">; vehicles: Vehicle[] }) {
  const { company, can } = useApp();
  const { say, fail } = useFeedback();
  const client = useQueryClient();
  const model = drive.vehicleRef?.name || "this model";
  const key = drive.vehicleRef?.key ?? "";
  const links = useCollection<VehicleLink>("vehicle_links", company.id, { live: false });
  const suggestion = vehicles.find((v) => (!!key && v.gameVehicleKey === key) || (!!v.model && v.model === drive.vehicleRef?.name));
  const current = vehicles.find((v) => v.id === drive.vehicle);
  const kept = links.data?.find((l) => l.user === drive.driver && l.gameVehicleKey === key);
  // Only a positive ID of the game means one certain vehicle.
  const unique = Number(drive.vehicleRef?.gameId ?? 0) > 0 && !!key && can.plan;
  const [chosen, setChosen] = useState(current?.id ?? suggestion?.id ?? (can.plan && !vehicles.length ? NEW : ""));
  const [label, setLabel] = useState(drive.vehicleRef?.name ?? "");
  const [type, setType] = useState<Vehicle["type"]>("truck");
  const [remember, setRemember] = useState(true);
  const [busy, setBusy] = useState(false);
  const save = async () => {
    setBusy(true);
    try {
      let id = chosen;
      if (id === NEW) id = (await pb.collection("vehicles").create<Vehicle>({ company: company.id, label: label.trim(), model: drive.vehicleRef?.name ?? "", type, driverType: "self", active: true })).id;
      const { sessions } = await call<{ sessions: number }>("POST", `/sessions/${drive.session}/vehicle`, { vehicleId: id, remember: !!id && !!key && remember });
      await client.invalidateQueries({ queryKey: ["collection"] });
      say(!id ? "Link removed" : sessions > 1 ? `Vehicle linked, also for ${sessions - 1} earlier drives` : "Vehicle linked");
      onClose();
    } catch (e) {
      fail(e);
      setBusy(false);
    }
  };
  return (
    <form className="grid gap-4" onSubmit={(e) => { e.preventDefault(); void save(); }}>
      <p>The game reports the model {model}, but not which of your vehicles it is.</p>
      {!vehicles.length && !can.plan ? (
        <Notice tone="info">Your organization has no vehicles yet. An administrator or dispatcher can add them under Fleet.</Notice>
      ) : (
        <>
          <Select label="Fleet vehicle" value={chosen} onChange={(e) => setChosen(e.target.value)} options={[["", "Not linked"], ...vehicles.map((v): [string, string] => [v.id, v.model && v.model !== v.label ? `${v.label} (${v.model})` : v.label]), ...(can.plan ? [[NEW, "Add as a new vehicle"] as [string, string]] : [])]} hint={suggestion && !current ? `${suggestion.label} was the same model before.` : undefined} />
          {chosen === NEW && (
            <div className="grid gap-3 sm:grid-cols-2">
              <Input label="Name" required maxLength={60} value={label} onChange={(e) => setLabel(e.target.value)} />
              <Select label="Type" value={type} onChange={(e) => setType(e.target.value as Vehicle["type"])} options={kinds} />
            </div>
          )}
          {chosen !== "" && key && (
            <Check
              label="Remember this for my next drives"
              hint={unique ? "Applies whenever anybody drives exactly this vehicle, and to earlier drives with it." : `Applies whenever ${drive.driver === pb.authStore.record?.id ? "you drive" : "this member drives"} a ${model}, and to earlier drives without a vehicle. The game does not tell two vehicles of the same model apart.`}
              checked={remember} onChange={setRemember}
            />
          )}
          {chosen === "" && (current ?? kept) && <p className="text-sm text-soft">This drive loses its vehicle, and new drives are not linked any more.</p>}
        </>
      )}
      <div className="flex justify-end gap-2">
        <Button onClick={onClose}>Cancel</Button>
        <Button tone="primary" type="submit" busy={busy} disabled={!vehicles.length && !can.plan}>{chosen === NEW ? "Add and link" : "Save"}</Button>
      </div>
    </form>
  );
}
