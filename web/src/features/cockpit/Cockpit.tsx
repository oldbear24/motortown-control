import { type ReactNode, useEffect, useRef, useState } from "react";
import { cx } from "../../components/ui";
import { distance, gear, num } from "../../lib/format";
import type { Order, VehicleRef, Warning } from "../../types";
import { LimitSign } from "../driving/gauges";
import { Rig, type RigProps } from "../driving/Rig";
import { type Values, axles } from "../driving/values";
import { useReadings, weightFacts, weights } from "../driving/weight";
import { jobText } from "../jobs/jobs";
import type { WorldMap } from "../map/worldMap";
import { CockpitMap, ConvoyList, GuideSign } from "./Panels";
import { type AskWay, type Guide, type Mate, type Measure, type Mode, type XY, chooseTarget, useConvoy, useGuide } from "./guide";
import { Announcer, freshWarnings } from "./voice";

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
type View = "values" | "load" | "map" | "convoy";
const views: [View, string][] = [["values", "Values"], ["load", "Cargo"], ["map", "Map"], ["convoy", "Convoy"]];
const viewKey = "fleet.cockpit";
const storedView = (): View => views.find(([v]) => v === localStorage.getItem(viewKey))?.[0] ?? "values";

export interface CockpitProps {
  m: Values;
  vehicle?: VehicleRef | null | undefined;
  /** Null while the vehicle does not send, or when the position is hidden. */
  me: (XY & { headingDeg: number | null }) | null;
  mates: Mate[];
  rangeM: number | null | undefined;
  warnings: Warning[] | null | undefined;
  job?: Pick<Order, "id" | "loadedAt" | "fromName" | "fromX" | "fromY" | "toName" | "toX" | "toY" | "cargoName" | "amount"> | undefined;
  status: string;
  /** Without them, for example without a connection, there is no navigation. */
  ask?: AskWay | undefined;
  measure?: Measure | undefined;
  /** Directions and warnings read aloud. In the app, the program behind the window speaks. */
  voice?: { on: boolean; set: (on: boolean) => void; say?: (text: string) => void; /** It was on before, and needs a click to go on. */ paused?: boolean } | undefined;
  /** The driver chose the way to the job or to fuel. */
  onMode?: ((mode: Mode) => void) | undefined;
  /** Draws images and roads on the map. */
  onMap: (map: WorldMap | null) => void;
  onClose: () => void;
}

const nowhere: AskWay = () => Promise.resolve({ way: null });
const unknown: Measure = () => Promise.resolve({ distances: [] });

/** Speaks when it is time for it, and only while it is turned on. */
function useVoice(say: ((text: string) => void) | null | undefined, guide: Guide | null, me: CockpitProps["me"], speedKmh: number | null | undefined, warnings: Warning[] | null | undefined) {
  const announcer = useRef<Announcer | null>(null);
  const told = useRef(new Map<string, number>());
  useEffect(() => {
    if (!say) {
      announcer.current = null;
      return;
    }
    if (!me) return;
    announcer.current ??= new Announcer();
    for (const text of announcer.current.next({ t: Date.now() / 1000, target: guide?.target ?? null, way: guide?.way, x: me.x, y: me.y, headingDeg: me.headingDeg, speedKmh: speedKmh ?? 0 })) say(text);
  }, [say, guide?.target, guide?.way, me, speedKmh]);
  useEffect(() => {
    if (say && warnings) for (const text of freshWarnings(told.current, Date.now(), warnings)) say(text);
  }, [say, warnings]);
}

/** Large values that can be read from a distance: always bright on dark, like instruments at night. */
export function Cockpit({ m, vehicle, me, mates, rangeM, warnings, job, status, ask, measure, voice, onMode, onMap, onClose }: CockpitProps) {
  const [full, setFull] = useState(false);
  const [view, setView] = useState<View>(storedView);
  const [mode, setMode] = useState<Mode>("auto");
  useEffect(() => {
    const change = () => setFull(!!document.fullscreenElement);
    document.addEventListener("fullscreenchange", change);
    return () => document.removeEventListener("fullscreenchange", change);
  }, []);
  const electric = m.energyKwh != null;
  const guide = useGuide(ask ?? nowhere, ask ? chooseTarget(mode, job, warnings, electric) : null, me);
  const convoy = useConvoy(measure ?? unknown, me, mates, view === "convoy" && !!measure);
  useVoice(voice?.on ? voice.say : null, guide, me, m.speedKmh, warnings);
  const lead = (to: Mode) => {
    setMode(to);
    onMode?.(to);
  };
  const choose = (v: View) => {
    setView(v);
    localStorage.setItem(viewKey, v);
  };
  const rpm = m.rpm && m.maxRpm ? Math.min(1, m.rpm / m.maxRpm) : 0;
  const over = m.speedKmh != null && m.speedLimitKmh != null && m.speedKmh > m.speedLimitKmh + 5;
  const hot = !!m.engineOverheated || (m.coolantTempC ?? 0) >= 100;
  const low = m.fuelPercent != null && m.fuelPercent < 15;
  const worst = m.wheels?.length ? Math.max(...m.wheels.map((w) => w.damage)) : null;
  const toFuel = !!guide?.target.nearest;
  return (
    <div data-theme="dark" className="flex min-h-dvh flex-col gap-[2vmin] bg-[#0b1219] p-[3vmin] text-[#eef2f0]">
      <h1 className="sr-only">Second screen</h1>
      <div aria-hidden className="grid h-[4vmin] shrink-0 grid-flow-col gap-[0.6vmin]">
        {Array.from({ length: segments }, (_, i) => (
          <span key={i} className={cx("rounded-sm", (i + 0.5) / segments < rpm ? (i >= segments - 4 ? "bg-[#ff5a4d]" : i >= segments - 8 ? "bg-[#ffb81c]" : "bg-[#58c281]") : "bg-[#1c2833]")} />
        ))}
      </div>
      <div className="grid gap-2 empty:hidden">
        {warnings?.map((w) => (
          <p key={w.kind} role="alert" className={cx("rounded-md px-[2.5vmin] py-[1.5vmin] text-[4vmin] leading-tight font-bold", w.severity === "critical" ? "bg-[#ff5a4d] text-[#1a0503]" : "bg-[#ffb81c] text-[#1f1500]")}>{w.message}</p>
        ))}
      </div>
      <div className="grid flex-1 gap-[3vmin] landscape:grid-cols-[auto_minmax(0,1fr)]">
        <div className="grid content-center gap-[2vmin]">
          <div className="flex items-center justify-center gap-[5vmin]">
            <p className="text-center leading-none">
              <span className={cx("block font-extrabold tracking-tight", view === "values" ? "text-[34vmin]" : "text-[24vmin]", over && "text-[#ff8d83]")}>{num(m.speedKmh) ?? "–"}</span>
              <span className="text-[4.5vmin] text-[#a5b3bd]">km/h</span>
            </p>
            <div className="grid justify-items-center gap-[3vmin]">
              <span className={cx("leading-none font-extrabold text-[#ffb81c]", view === "values" ? "text-[17vmin]" : "text-[12vmin]")}>{m.gear == null ? "–" : gear(m.gear)}</span>
              <LimitSign limit={m.speedLimitKmh ?? null} />
            </div>
          </div>
          {view !== "values" && (
            <dl className="flex justify-center gap-[4vmin] text-[4vmin] [&_dd]:font-bold">
              <div className={cx("flex gap-[1vmin]", hot && "text-[#ff8d83]")}><dt className="text-[#a5b3bd]">Coolant</dt><dd>{num(m.coolantTempC) ?? "–"} °C</dd></div>
              <div className={cx("flex gap-[1vmin]", low && "text-[#ff8d83]")}><dt className="text-[#a5b3bd]">{electric ? "Battery" : "Fuel"}</dt><dd>{num(m.fuelPercent) ?? "–"} %</dd></div>
            </dl>
          )}
        </div>
        <div className="flex min-w-0 flex-col justify-center gap-[2vmin]">
          {guide && <GuideSign guide={guide} headingDeg={me?.headingDeg ?? null} />}
          {view === "values" && (
            <dl className="grid grid-cols-2 gap-[2vmin]">
              <Tile label="Coolant" value={num(m.coolantTempC)} unit="°C" bad={hot} />
              <Tile label={electric ? "Battery" : "Fuel"} value={num(m.fuelPercent)} unit="%" bad={low} note={rangeM == null ? undefined : `lasts about ${distance(rangeM)}`} />
              <Tile label="Game destination" value={m.destinationDistanceM == null ? null : num(m.destinationDistanceM / 1000, 1)} unit="km" />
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
          )}
          {view === "load" && <Load m={m} vehicle={vehicle} cargoName={job?.loadedAt ? job.cargoName : undefined} brief={!!guide} />}
          {view === "map" && <CockpitMap me={me} mates={mates} guide={guide} onMap={onMap} />}
          {view === "convoy" && <ConvoyList {...convoy} />}
        </div>
      </div>
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-x-6 gap-y-2 text-[3vmin] text-[#a5b3bd]">
        <span>{job ? `Job: ${jobText(job)}` : status}</span>
        <span className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <span role="group" aria-label="View" className="flex overflow-hidden rounded-md border border-[#33424f]">
            {views.map(([v, label]) => <button key={v} type="button" aria-pressed={view === v} onClick={() => choose(v)} className={cx("min-h-11 px-4", view === v ? "bg-[#eef2f0] font-bold text-[#17232d]" : "text-[#eef2f0]")}>{label}</button>)}
          </span>
          {ask && (toFuel ? job && <Link onClick={() => lead("job")}>Back to the job</Link> : <Link onClick={() => lead("fuel")}>{electric ? "Nearest charger" : "Nearest fuel"}</Link>)}
          {voice && <button type="button" aria-pressed={voice.on} onClick={() => voice.set(!voice.on)} className={cx("min-h-11 rounded-md border border-[#33424f] px-4", voice.on ? "bg-[#eef2f0] font-bold text-[#17232d]" : "text-[#eef2f0]")}>{voice.paused ? "Turn voice on again" : `Voice ${voice.on ? "on" : "off"}`}</button>}
          {document.fullscreenEnabled && <Link onClick={() => void (full ? document.exitFullscreen() : document.documentElement.requestFullscreen()).catch(() => undefined)}>{full ? "Leave full screen" : "Full screen"}</Link>}
          <Link onClick={onClose}>Close</Link>
        </span>
      </div>
    </div>
  );
}

function Link({ children, onClick }: { children: ReactNode; onClick: () => void }) {
  return <button type="button" className="min-h-11 text-[#eef2f0] underline underline-offset-4" onClick={onClick}>{children}</button>;
}

/** The colours of the dark theme, because this screen is always dark. */
const dark = "[--tyre:#2f3d49] [--ink-soft:#a5b3bd] [--line:#5b6c79] [--marker:#ffb81c] [--bad:#ff5a4d] [--sign:#3d8fe0] [--sign-soft:#1d3a57] [--surface:#16202a]";

function Load({ m, vehicle, cargoName, brief }: RigProps & { /** Next to the directions there is little space. */ brief: boolean }) {
  const facts = weightFacts(m, weights(useReadings(m)));
  if (!m.wheels?.length || m.grossWeightKg == null) return <p className="text-[4vmin] text-[#a5b3bd]">The weight and the cargo appear here while you drive.</p>;
  return (
    <div className={cx("grid", brief ? "gap-[1.5vmin] text-[3vmin]" : "gap-[3vmin] text-[3.4vmin]", dark)}>
      <Rig m={m} vehicle={vehicle} cargoName={cargoName} />
      <dl className={cx("grid grid-cols-2 gap-[2vmin]", brief && "landscape:grid-cols-3")}>
        {facts.filter(([label]) => !brief || !label.endsWith("without cargo")).map(([label, value]) => (
          <div key={label} className="rounded-lg bg-[#16202a] px-[2vmin] py-[1.4vmin]">
            <dt className="text-[2.8vmin] text-[#a5b3bd]">{label}</dt>
            <dd className={cx("leading-tight font-bold whitespace-nowrap", brief ? "text-[3.3vmin]" : "text-[4.4vmin]")}>{value}</dd>
          </div>
        ))}
      </dl>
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
