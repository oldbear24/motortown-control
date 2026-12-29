import { Table } from "../../components/ui";
import { UNAVAILABLE, num, words } from "../../lib/format";
import { vehicleNumber } from "../../lib/vehicle";
import type { Position, VehicleRef, Wheel } from "../../types";
import { type Values, axleName, axles, groups, sideNames, values, wheelValues } from "./values";

/** Everything that the game says about one moment. Unknown values are listed as unknown. */
export function AllValues({ m, vehicle, position }: { m: Values; vehicle?: VehicleRef | null; position?: Position | null }) {
  const about: [string, string][] = [
    ["Model", vehicle?.name || UNAVAILABLE],
    ["Model key", vehicle?.key || UNAVAILABLE],
    ["Vehicle ID in the game", vehicle?.gameId ? `${vehicle.gameId}${vehicleNumber(vehicle) ? "" : " (not an owned vehicle)"}` : UNAVAILABLE],
    ["Position", position ? `X ${num(position.x)} m, Y ${num(position.y)} m, height ${num(position.z)} m` : UNAVAILABLE],
  ];
  return (
    <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
      {(vehicle || position) && <Group title="Vehicle" rows={about} />}
      {groups.map((g) => {
        const rows = values.filter((v) => v.group === g).map((v): [string, string] => [v.label, v.text(m) ?? UNAVAILABLE]);
        return rows.some(([, t]) => t !== UNAVAILABLE) && <Group key={g} title={g} rows={rows} />;
      })}
      {!!m.wheels?.length && (
        <section>
          <h3 className="mb-1">Wheels</h3>
          <WheelTable wheels={m.wheels} />
        </section>
      )}
    </div>
  );
}

function Group({ title, rows }: { title: string; rows: [string, string][] }) {
  return (
    <section>
      <h3 className="mb-1">{title}</h3>
      <dl className="grid gap-x-10 sm:grid-cols-2 lg:grid-cols-3">
        {rows.map(([k, v]) => (
          <div key={k} className="flex items-baseline justify-between gap-4 border-b border-line/60 py-1">
            <dt className="text-soft">{k}</dt>
            <dd className={v === UNAVAILABLE ? "text-sm text-soft" : "text-right font-semibold"}>{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function WheelTable({ wheels }: { wheels: Wheel[] }) {
  const list = axles(wheels);
  return (
    <Table caption="Wheels" head={["Wheel", ...wheelValues.map((v) => v.label), "Ground"]}>
      {list.flatMap((axle, a) =>
        axle.map((w, i) => (
          <tr key={`${a}.${i}`}>
            <td className="whitespace-nowrap">{axleName(a, list.length)}, {sideNames(axle.length)[i]?.toLowerCase()}</td>
            {wheelValues.map((v) => {
              const raw = w[v.key];
              return <td key={v.key} className="whitespace-nowrap">{raw === undefined ? <span className="text-soft">–</span> : `${num(raw * v.factor, v.decimals)} ${v.unit}`}</td>;
            })}
            <td>{words(w.surface) ?? "In the air"}</td>
          </tr>
        )),
      )}
    </Table>
  );
}
