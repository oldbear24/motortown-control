import { Panel, Table } from "../../components/ui";
import { num } from "../../lib/format";
import { AxlePicture } from "./AxlePicture";
import type { Values } from "./values";
import type { Weights } from "./weight";

const kilos = (kg: number) => `${num(Math.round(kg / 10) * 10)} kg`;
const percent = (share: number) => `${num(share * 100)} %`;

/** How the weight is spread over the wheels. */
export function WeightPanel({ m, w }: { m: Values; w: Weights | null }) {
  if (!m.wheels?.some((x) => x.loadN !== undefined)) return null; // an app from before version 0.4.0
  if (!w)
    return (
      <Panel title="Weight on the wheels">
        <p className="text-soft">The game does not say how much the wheels of this vehicle carry.</p>
      </Panel>
    );
  const heaviest = Math.max(...w.wheels.map((x) => x.kg));
  return (
    <Panel title="Weight on the wheels">
      <div className="grid items-start gap-x-10 gap-y-6 lg:grid-cols-2">
        <AxlePicture
          label="Weight by wheel, from front to rear"
          wheels={w.wheels}
          tile={(x) => (
            <div className="grid min-w-28 rounded-md bg-ground px-3 pt-2 pb-2.5 text-right">
              <span className="text-lg leading-tight font-bold whitespace-nowrap">{kilos(x.kg)}</span>
              <span className="text-sm text-soft">{percent(x.share)}</span>
              <span aria-hidden className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-sunken">
                <span className="block h-full rounded-full bg-sign" style={{ width: `${(x.kg / heaviest) * 100}%` }} />
              </span>
            </div>
          )}
        />
        <div>
          <Table caption="Weight by axle and side" head={["Part", "Weight", "Share"]}>
            {w.axles.map((a) => <Row key={a.name} name={a.name} part={a} />)}
            {w.left && <Row name="Left side" part={w.left} />}
            {w.right && <Row name="Right side" part={w.right} />}
            <Row name="All wheels" part={{ kg: w.totalKg, share: 1 }} strong />
          </Table>
          <p className="mt-2 text-sm text-soft">Average of the last ten seconds, because bumps and curves move the weight. It is most exact while you stand on level ground.</p>
        </div>
      </div>
    </Panel>
  );
}

function Row({ name, part, strong }: { name: string; part: { kg: number; share: number }; strong?: boolean }) {
  return (
    <tr className={strong ? "font-bold" : undefined}>
      <td>{name}</td>
      <td>{kilos(part.kg)}</td>
      <td>{percent(part.share)}</td>
    </tr>
  );
}
