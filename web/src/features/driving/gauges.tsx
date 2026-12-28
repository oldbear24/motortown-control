import { UNAVAILABLE, num } from "../../lib/format";
import { cx } from "../../components/ui";

/** A real limit sign: people read it without a label. */
export function LimitSign({ limit }: { limit: number | null }) {
  if (limit === null) return null;
  return (
    <span role="img" aria-label={`Speed limit ${limit} km/h`} className="grid size-20 shrink-0 place-items-center rounded-full border-[9px] border-[#c1121c] bg-white pt-1 text-2xl font-extrabold text-black">
      {num(limit)}
    </span>
  );
}

export function Meter({ label, value, unit, decimals = 0, share, alert, note }: { label: string; value: number | null; unit: string; decimals?: number; share?: number | null; alert?: boolean; note?: string }) {
  const text = num(value, decimals);
  return (
    <div className="grid content-start gap-1.5">
      <span className="text-soft">{label}</span>
      {text === null ? (
        <span className="py-1 text-soft">{UNAVAILABLE}</span>
      ) : (
        <span className="text-2xl leading-tight font-bold">
          {text} <span className="text-base font-normal text-soft">{unit}</span>
        </span>
      )}
      {share !== undefined && share !== null && text !== null && (
        <span aria-hidden className="h-1.5 overflow-hidden rounded-full bg-sunken">
          <span className={cx("block h-full rounded-full", alert ? "bg-bad" : "bg-sign")} style={{ width: `${Math.min(100, Math.max(0, share * 100))}%` }} />
        </span>
      )}
      {note && <span className={cx("text-sm", alert ? "font-semibold text-bad" : "text-soft")}>{note}</span>}
    </div>
  );
}

/** The warning comes from the game's own flag. The scale only spans a typical gauge. */
export function CoolantMeter({ celsius, overheated }: { celsius: number | null; overheated: boolean | null }) {
  return <Meter label="Coolant temperature" value={celsius} unit="°C" share={celsius === null ? null : (celsius - 40) / 90} alert={overheated === true} note={overheated ? "Engine is overheating" : undefined} />;
}
