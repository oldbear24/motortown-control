import { useApp } from "../../app/context";
import { Panel, Table } from "../../components/ui";
import { UNAVAILABLE, num } from "../../lib/format";
import { average, perHour, useEarnings } from "./earnings";

export function EarningsPanel({ from, to }: { from: string; to: string }) {
  const { company } = useApp();
  const list = useEarnings(company.id, from, to, !!from && !!to).data;
  if (!list?.length) return null;
  const money = (v: number | null) => (v === null ? UNAVAILABLE : `${num(v)} ${company.currencyLabel}`.trim());
  const rows = [...list].sort((a, b) => (perHour(b) ?? -1) - (perHour(a) ?? -1) || b.deliveries - a.deliveries).slice(0, 30);
  return (
    <Panel title="What transports earn">
      <Table caption="What transports earn" head={["Transport", "Cargo", "Deliveries", "Delivered", "Average payment", "Per tonne", "Per hour of delivery"]}>
        {rows.map((r) => (
          <tr key={`${r.fromName}/${r.toName}/${r.cargoName}`}>
            <td><strong className="block">{r.fromName}</strong>to <strong>{r.toName}</strong></td>
            <td>{r.cargoName || <span className="text-soft">Without a job</span>}</td>
            <td>{r.deliveries}</td>
            <td>{num(r.kg / 1000, 1)} t</td>
            <td>{money(average(r))}</td>
            <td>{money(r.paidKg ? (r.paid / r.paidKg) * 1000 : null)}</td>
            <td className="font-bold">{money(perHour(r))}</td>
          </tr>
        ))}
      </Table>
      <p className="mt-3 text-sm text-soft">Estimated: the game reports no payments, so this is by how much the balance rose while unloading. It needs <strong>Send my money balance too</strong> in the Windows app. Time runs from loading to unloading, without the way back.</p>
    </Panel>
  );
}
