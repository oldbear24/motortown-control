import { type ReactNode, useEffect, useState } from "react";
import { cx } from "../../components/ui";
import { distance, gear, num } from "../../lib/format";
import type { Warning } from "../../types";
import { LimitSign } from "../driving/gauges";
import { type Values, axles } from "../driving/values";

/** Keeps the screen of a phone or tablet on while it is used as a second display. */
export function useScreenOn() {
  useEffect(() => {
    let lock: WakeLockSentinel | undefined;
    let active = true;
    const get = () => {
      if (document.visibilityState === "visible")
        navigator.wakeLock?.request("screen").then((l) => (active ? (lock = l) : void l.release()), () => undefined);
    };
    get();
    document.addEventListener("visibilitychange", get);
    return () => {
      active = false;
      document.removeEventListener("visibilitychange", get);
      void lock?.release();
    };
  }, []);
}

const segments = 24;

/** Large values that can be read from a distance: always bright on dark, like instruments at night. */
export function Cockpit({ m, rangeM, warnings, job, status, onClose }: { m: Values; rangeM: number | null | undefined; warnings: Warning[] | null | undefined; job?: ReactNode; status: string; onClose: () => void }) {
  const [full, setFull] = useState(false);
  useEffect(() => {
    const change = () => setFull(!!document.fullscreenElement);
    document.addEventListener("fullscreenchange", change);
    return () => document.removeEventListener("fullscreenchange", change);
  }, []);
  const rpm = m.rpm && m.maxRpm ? Math.min(1, m.rpm / m.maxRpm) : 0;
  const over = m.speedKmh != null && m.speedLimitKmh != null && m.speedKmh > m.speedLimitKmh + 5;
  const hot = !!m.engineOverheated || (m.coolantTempC ?? 0) >= 100;
  const electric = m.energyKwh != null;
  const worst = m.wheels?.length ? Math.max(...m.wheels.map((w) => w.damage)) : null;
  return (
    <div data-theme="dark" className="flex min-h-dvh flex-col gap-[2.5vmin] bg-[#0b1219] p-[3vmin] text-[#eef2f0]">
      <h1 className="sr-only">Second screen</h1>
      <div aria-hidden className="grid h-[5vmin] grid-flow-col gap-[0.6vmin]">
        {Array.from({ length: segments }, (_, i) => (
          <span key={i} className={cx("rounded-sm", (i + 0.5) / segments < rpm ? (i >= segments - 4 ? "bg-[#ff5a4d]" : i >= segments - 8 ? "bg-[#ffb81c]" : "bg-[#58c281]") : "bg-[#1c2833]")} />
        ))}
      </div>
      <div className="grid gap-2 empty:hidden">
        {warnings?.map((w) => (
          <p key={w.kind} role="alert" className={cx("rounded-md px-[2.5vmin] py-[1.5vmin] text-[4vmin] leading-tight font-bold", w.severity === "critical" ? "bg-[#ff5a4d] text-[#1a0503]" : "bg-[#ffb81c] text-[#1f1500]")}>{w.message}</p>
        ))}
      </div>
      <div className="grid flex-1 items-center gap-[4vmin] landscape:grid-cols-[auto_1fr]">
        <div className="flex items-center justify-center gap-[5vmin]">
          <p className="text-center leading-none">
            <span className={cx("block text-[34vmin] font-extrabold tracking-tight", over && "text-[#ff8d83]")}>{num(m.speedKmh) ?? "–"}</span>
            <span className="text-[4.5vmin] text-[#a5b3bd]">km/h</span>
          </p>
          <div className="grid justify-items-center gap-[3vmin]">
            <span className="text-[17vmin] leading-none font-extrabold text-[#ffb81c]">{m.gear == null ? "–" : gear(m.gear)}</span>
            <LimitSign limit={m.speedLimitKmh ?? null} />
          </div>
        </div>
        <dl className="grid grid-cols-2 gap-[2vmin]">
          <Tile label="Coolant" value={num(m.coolantTempC)} unit="°C" bad={hot} />
          <Tile label={electric ? "Battery" : "Fuel"} value={num(m.fuelPercent)} unit="%" bad={m.fuelPercent != null && m.fuelPercent < 15} note={rangeM == null ? undefined : `lasts about ${distance(rangeM)}`} />
          <Tile label="To destination" value={m.destinationDistanceM == null ? null : num(m.destinationDistanceM / 1000, 1)} unit="km" />
          <Tile label="Most worn tyre" value={worst === null ? null : num(worst * 100)} unit="%" bad={worst !== null && worst >= 0.7} />
          {!!m.wheels?.length && (
            <div className="col-span-2 rounded-lg bg-[#16202a] p-[2vmin]">
              <dt className="text-[3vmin] text-[#a5b3bd]">Tyres, °C</dt>
              <dd className="flex flex-wrap gap-x-[4vmin] text-[5vmin] leading-tight font-bold">
                {axles(m.wheels).map((a, i) => <span key={i}>{a.map((w) => num(w.tire)).join(" / ")}</span>)}
              </dd>
            </div>
          )}
        </dl>
      </div>
      <div className="flex flex-wrap items-center justify-between gap-3 text-[3vmin] text-[#a5b3bd]">
        <span>{job ?? status}</span>
        <span className="flex gap-4">
          {document.fullscreenEnabled && <button type="button" className="min-h-10 underline underline-offset-4" onClick={() => void (full ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => undefined)}>{full ? "Leave full screen" : "Full screen"}</button>}
          <button type="button" className="min-h-10 underline underline-offset-4" onClick={onClose}>Close</button>
        </span>
      </div>
    </div>
  );
}

function Tile({ label, value, unit, note, bad }: { label: string; value: string | null; unit: string; note?: string | undefined; bad?: boolean }) {
  return (
    <div className={cx("rounded-lg p-[2vmin]", bad ? "bg-[#4a2523]" : "bg-[#16202a]")}>
      <dt className="text-[3vmin] text-[#a5b3bd]">{label}</dt>
      <dd className="leading-tight">
        <span className="text-[8vmin] font-extrabold">{value ?? "–"}</span> {value !== null && <span className="text-[3.5vmin] text-[#a5b3bd]">{unit}</span>}
        {note && <span className="block text-[2.8vmin] text-[#a5b3bd]">{note}</span>}
      </dd>
    </div>
  );
}
