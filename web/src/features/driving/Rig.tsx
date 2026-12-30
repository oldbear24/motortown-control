import { type ReactNode, useMemo } from "react";
import { cx } from "../../components/ui";
import { num } from "../../lib/format";
import type { VehicleRef } from "../../types";
import { type Box, type Shape, shapeOf } from "./shape";
import type { Values } from "./values";

export interface RigProps {
  m: Values;
  vehicle?: VehicleRef | null | undefined;
  /** From the job of the driver: the game only sends the weight. */
  cargoName?: string | undefined;
}
const kg = (v: number) => `${num(v)} kg`;

/** The vehicle and its trailers from the side, with the cargo that they carry now. Texts follow the font size around it. */
export function Rig({ m, vehicle, cargoName, className }: RigProps & { className?: string }) {
  const s = useMemo(() => shapeOf(m, vehicle), [m, vehicle]);
  if (!s) return null;
  const own = m.cargoWeightKg ?? null;
  const behind = s.trailers.length ? (m.trailerCargoWeightKg ?? null) : null;
  const first = s.trailers[0];
  const count = m.trailerCount ?? 0;
  const total = (own ?? 0) + (behind ?? 0);
  const onVehicle = own !== null && (own > 0 || s.body === "truck");
  const named = !!cargoName && total > 0;
  const cargo = own === null && behind === null ? "" : total > 0 ? `, ${kg(total)} of cargo` : ", without cargo";
  return (
    <div className={cx("mx-auto w-full", className)} style={{ maxWidth: `${s.length * (s.body === "car" ? 4.2 : 2.9)}em` }}>
      <div className={cx("relative", !onVehicle && behind === null ? "h-[0.5em]" : named ? "h-[3.4em]" : "h-[2em]")}>
        {onVehicle && <Label shape={s} from={s.hold?.x ?? 0} to={s.vehicleLength} kilos={own} name={behind ? undefined : cargoName} />}
        {first && behind !== null && <Label shape={s} from={first.x} to={s.length} kilos={behind} name={cargoName} />}
      </div>
      <svg viewBox={`0 0 ${s.length} ${s.height}`} role="img" aria-label={`${vehicle?.name || "Vehicle"}${count ? ` with ${count} trailer${count === 1 ? "" : "s"}` : ""}${cargo}`} className="block w-full overflow-visible">
        {/* Heights are measured from the road. */}
        <g transform={`translate(0 ${s.height}) scale(1 -1)`}>
          <line x1={-0.3} x2={s.length + 0.3} y1={0} y2={0} strokeWidth={0.06} className="stroke-line" />
          <Vehicle s={s} loaded={!!own} lights={!!(m.headlight || m.highBeam)} braking={!!m.brakeLights} />
          {s.trailers.map((t, i) => <Trailer key={t.x} t={t} car={s.body === "car"} loaded={!!behind} bar={i > 0 ? (s.trailers[i - 1] as Box).x + t.length : s.body === "tractor" ? null : s.vehicleLength} />)}
        </g>
      </svg>
    </div>
  );
}

function Label({ shape, from, to, kilos, name }: { shape: Shape; from: number; to: number; kilos: number; name: string | undefined }) {
  return (
    <p className="absolute bottom-[0.3em] flex flex-col items-center text-center leading-tight" style={{ left: `${(from / shape.length) * 100}%`, width: `${((to - from) / shape.length) * 100}%` }}>
      {kilos > 0 ? <span className="text-[1.25em] font-bold whitespace-nowrap">{kg(kilos)}</span> : <span className="text-soft">Empty</span>}
      {kilos > 0 && name && <span className="max-w-full truncate text-soft">{name}</span>}
    </p>
  );
}

const rect = (b: Box, inset = 0) => ({ x: b.x + inset, y: b.bottom + inset, width: b.length - 2 * inset, height: b.top - b.bottom - 2 * inset });
/** A box for cargo: an outline, filled while something is in it. */
function Hold({ b, loaded }: { b: Box; loaded: boolean }) {
  return (
    <>
      <rect {...rect(b)} rx={0.1} strokeWidth={0.09} className="fill-surface stroke-soft" />
      {loaded && <rect {...rect(b, 0.18)} rx={0.05} className="fill-marker" />}
    </>
  );
}

function Vehicle({ s, loaded, lights, braking }: { s: Shape; loaded: boolean; lights: boolean; braking: boolean }) {
  const { vehicleLength: end, cabEnd } = s;
  const radius = s.body === "car" ? 0.33 : 0.5;
  const hood = s.body === "tractor" && cabEnd > 3.6 ? cabEnd - 3 : 0; // long cabs have the engine in front
  const glass = "fill-sign-soft";
  let body: ReactNode;
  if (s.body === "car")
    body = (
      <>
        {loaded && s.hold && <rect {...rect(s.hold)} rx={0.05} className="fill-marker" />}
        <path d={`M0 .35V.75Q0 .9 .3 .95L${end * 0.26} 1 ${end * 0.38} 1.48H${end * 0.66}L${end * 0.76} 1 ${end - 0.1} .95 ${end} .35Z`} className="fill-sign" />
        <path d={`M${end * 0.31} 1.02L${end * 0.4} 1.38H${end * 0.64}L${end * 0.71} 1.02Z`} className={glass} />
      </>
    );
  else if (s.body === "bus")
    body = (
      <>
        <rect x={0} y={0.55} width={end} height={2.6} rx={0.25} className="fill-sign" />
        <rect x={0.25} y={1.7} width={end - 0.5} height={0.95} rx={0.1} className={glass} />
      </>
    );
  else
    body = (
      <>
        <rect x={0.4} y={0.75} width={end - 0.4} height={0.3} className="fill-soft" />
        {hood > 0 && <rect x={0} y={0.55} width={hood + 0.3} height={1.35} rx={0.2} className="fill-sign" />}
        <rect x={hood} y={0.55} width={cabEnd - hood} height={2.7} rx={0.2} className="fill-sign" />
        <rect x={hood + 0.2} y={1.95} width={Math.min(1.3, cabEnd - hood - 0.5)} height={0.9} rx={0.08} className={glass} />
        {s.hold && <Hold b={s.hold} loaded={loaded} />}
      </>
    );
  const lamp = s.body === "car" ? 0.68 : 0.85;
  return (
    <>
      {body}
      {lights && <path d={`M.05 ${lamp + 0.1}L-.9 ${lamp + 0.25}V${lamp - 0.5}L.05 ${lamp - 0.1}Z`} className="fill-marker opacity-50" />}
      {braking && <rect x={end - 0.1} y={lamp - 0.08} width={0.14} height={0.26} className="fill-bad" />}
      {s.axles.map((x) => (
        <g key={x}>
          <circle cx={x} cy={radius} r={radius} strokeWidth={0.08} className="fill-[var(--tyre,#0f171e)] stroke-surface" />
          <circle cx={x} cy={radius} r={radius * 0.45} className="fill-line" />
        </g>
      ))}
    </>
  );
}

/** Its wheels are outlines, because the game says nothing about them. */
function Trailer({ t, car, loaded, bar }: { t: Box; car: boolean; loaded: boolean; bar: number | null }) {
  const radius = car ? 0.3 : 0.48;
  const end = t.x + t.length;
  const wheels = car ? [t.x + t.length / 2] : [...(bar === null ? [] : [t.x + 1.4]), end - 2.4, end - 1.2];
  return (
    <>
      {bar !== null && <line x1={bar} x2={t.x + 0.5} y1={t.bottom - 0.25} y2={t.bottom - 0.25} strokeWidth={0.14} className="stroke-soft" />}
      <Hold b={t} loaded={loaded} />
      {wheels.map((x) => <circle key={x} cx={x} cy={radius} r={radius - 0.05} strokeWidth={0.1} className="fill-surface stroke-soft" />)}
    </>
  );
}
