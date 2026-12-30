import { clock, gear, lapTime, num, words } from "../../lib/format";
import type { Metrics, Wheel } from "../../types";

export type Values = Partial<Metrics>;

/** One value of the game. This list is complete: a test compares it with what the app sends. */
export interface Value {
  path: string;
  group: Group;
  label: string;
  /** null means that the value is unknown. */
  text: (m: Values) => string | null;
  /** Present when a chart makes sense. */
  chart?: { unit: string; decimals: number; pick: (m: Values) => number | null };
}
export const groups = ["Driving", "Engine and fuel", "Load and route", "Movement", "Lights and signals", "Surroundings", "Race"] as const;
export type Group = (typeof groups)[number];

function read(m: Values, path: string): unknown {
  let v: unknown = m;
  for (const key of path.split(".")) v = v && typeof v === "object" ? (v as Record<string, unknown>)[key] : undefined;
  return v;
}

type Unit = string | ((m: Values) => string);
const electric = (m: Values) => m.fuelType === "electric" || m.energyKwh != null;

function number(group: Group, path: string, label: string, unit: Unit = "", decimals = 0, factor = 1): Value {
  const pick = (m: Values) => {
    const v = read(m, path);
    return typeof v === "number" ? v * factor : null;
  };
  const unitOf = typeof unit === "string" ? () => unit : unit;
  return {
    path, group, label,
    text: (m) => {
      const t = num(pick(m), decimals);
      return t === null ? null : `${t} ${unitOf(m)}`.trim();
    },
    chart: { unit: typeof unit === "string" ? unit : "", decimals, pick },
  };
}
const flag = (group: Group, path: string, label: string, yes = "On", no = "Off"): Value => ({ path, group, label, text: (m) => (typeof read(m, path) === "boolean" ? (read(m, path) ? yes : no) : null) });
/** Words are left out when there is nothing to say, such as no job. The app always sends the weather. */
const word = (group: Group, path: string, label: string, none?: string): Value => ({ path, group, label, text: (m) => words(read(m, path) as string | undefined) ?? (none && m.weather ? none : null) });
const special = (v: Value, text: Value["text"], chart: Value["chart"] | null = v.chart): Value => ({ path: v.path, group: v.group, label: v.label, text, ...(chart && { chart }) });
const time = (path: string, label: string): Value => special(number("Race", path, label, "s", 2), (m) => lapTime(read(m, path) as number | undefined));

export const values: Value[] = [
  number("Driving", "speedKmh", "Speed", "km/h"),
  number("Driving", "speedLimitKmh", "Speed limit", "km/h"),
  number("Driving", "rpm", "Engine speed", "rpm"),
  number("Driving", "maxRpm", "Highest engine speed", "rpm"),
  special(number("Driving", "gear", "Gear"), (m) => (m.gear == null ? null : gear(m.gear))),
  number("Driving", "gearRatio", "Gear ratio", "", 2),
  number("Driving", "forwardGears", "Forward gears"),
  number("Driving", "reverseGears", "Reverse gears"),
  word("Driving", "transmission", "Transmission"),
  flag("Driving", "autoShift", "Changing gears", "Automatic", "Manual"),
  flag("Driving", "shifting", "Gear change now", "Yes", "No"),
  number("Driving", "throttle", "Throttle", "%", 0, 100),
  number("Driving", "brake", "Brake", "%", 0, 100),
  number("Driving", "clutch", "Clutch", "%", 0, 100),
  special(number("Driving", "steering", "Steering", "% to the right", 0, 100), (m) => (m.steering === undefined ? null : Math.abs(m.steering) < 0.005 ? "Straight" : `${num(Math.abs(m.steering) * 100)} % ${m.steering < 0 ? "left" : "right"}`)),
  flag("Driving", "handbrake", "Handbrake"),
  flag("Driving", "abs", "ABS", "Working", "Not needed"),
  flag("Driving", "tractionControl", "Traction control", "Working", "Not needed"),
  flag("Driving", "revLimiter", "Rev limiter", "Working", "Not needed"),
  flag("Driving", "aiDriving", "Driven by", "Autopilot", "Player"),
  word("Driving", "autopilotMode", "Autopilot", "Off"),
  number("Driving", "autopilotMaxKmh", "Speed cap of the autopilot", "km/h"),
  number("Driving", "cruiseKmh", "Cruise control", "km/h"),
  number("Driving", "limiterKmh", "Speed limiter", "km/h"),
  flag("Driving", "wrongWay", "Direction on the road", "Wrong way", "Right way"),
  flag("Driving", "paused", "Game", "Paused", "Running"),

  number("Engine and fuel", "coolantTempC", "Coolant temperature", "°C", 1),
  flag("Engine and fuel", "engineOverheated", "Overheated", "Yes", "No"),
  number("Engine and fuel", "engineDamage", "Engine damage", "%", 1, 100),
  flag("Engine and fuel", "ignition", "Ignition"),
  number("Engine and fuel", "powerKw", "Power", "kW"),
  number("Engine and fuel", "torqueNm", "Torque", "Nm"),
  number("Engine and fuel", "boostBar", "Boost", "bar", 2),
  number("Engine and fuel", "motorPowerRatio", "Motor load", "%", 0, 100),
  word("Engine and fuel", "fuelType", "Fuel type"),
  number("Engine and fuel", "fuelPercent", "Fuel or battery level", "%", 1),
  number("Engine and fuel", "fuelL", "Fuel", "L", 1),
  number("Engine and fuel", "fuelCapacityL", "Tank size", "L"),
  number("Engine and fuel", "energyKwh", "Battery", "kWh", 1),
  number("Engine and fuel", "energyCapacityKwh", "Battery size", "kWh"),
  number("Engine and fuel", "fuelRateLph", "Consumption", (m) => (electric(m) ? "kW" : "L/h"), 1),
  number("Engine and fuel", "fuelEconomyKpl", "Distance per litre or kWh", (m) => (electric(m) ? "km/kWh" : "km/L"), 1),

  number("Load and route", "grossWeightKg", "Total weight", "kg"),
  number("Load and route", "vehicleWeightKg", "Weight without trailers", "kg"),
  number("Load and route", "cargoWeightKg", "Cargo in vehicle", "kg"),
  number("Load and route", "trailerCargoWeightKg", "Cargo in trailers", "kg"),
  number("Load and route", "trailerCount", "Trailers"),
  flag("Load and route", "trailerAttached", "Trailer attached", "Yes", "No"),
  number("Load and route", "wheelCount", "Wheels"),
  number("Load and route", "odometerKm", "Odometer", "km", 1),
  word("Load and route", "mission", "Job", "None"),
  word("Load and route", "destination", "Kind of destination", "None"),
  number("Load and route", "destinationDistanceM", "To destination", "km", 1, 0.001),
  number("Load and route", "moneyBalance", "Money"),
  flag("Load and route", "police", "On police duty", "Yes", "No"),
  flag("Load and route", "suspect", "Wanted by the police", "Yes", "No"),

  special(number("Movement", "headingDeg", "Direction", "°"), (m) => (m.headingDeg == null ? null : `${num(m.headingDeg)}°`), null),
  number("Movement", "motion.forward", "Speed forward", "m/s", 1),
  number("Movement", "motion.right", "Sliding to the right", "m/s", 1),
  number("Movement", "motion.up", "Speed upward", "m/s", 1),
  number("Movement", "accelMs2", "Acceleration forward", "m/s²", 1),
  number("Movement", "motion.accelRight", "Acceleration to the right", "m/s²", 1),
  number("Movement", "motion.accelUp", "Acceleration upward", "m/s²", 1),
  number("Movement", "motion.pitch", "Nose up", "°", 1),
  number("Movement", "motion.roll", "Leaning to the right", "°", 1),
  number("Movement", "motion.pitchRate", "Nose rising", "°/s", 1),
  number("Movement", "motion.rollRate", "Rolling to the right", "°/s", 1),
  number("Movement", "motion.yawRate", "Turning to the right", "°/s", 1),

  flag("Lights and signals", "headlight", "Headlights"),
  flag("Lights and signals", "highBeam", "High beam"),
  flag("Lights and signals", "brakeLights", "Brake lights"),
  word("Lights and signals", "turnSignal", "Turn signal", "Off"),
  flag("Lights and signals", "horn", "Horn"),

  word("Surroundings", "weather", "Weather"),
  number("Surroundings", "rainStrength", "Rain", "%", 0, 100),
  number("Surroundings", "airTempC", "Air temperature", "°C", 1),
  special(number("Surroundings", "timeOfDayH", "Time in the game", "h", 1), (m) => clock(m.timeOfDayH)),

  word("Race", "race.kind", "Kind"),
  number("Race", "race.position", "Position"),
  number("Race", "race.racers", "Drivers"),
  number("Race", "race.lap", "Lap"),
  number("Race", "race.laps", "Laps in total"),
  time("race.lapS", "This lap"),
  time("race.elapsedS", "Total time"),
  time("race.lastLapS", "Last lap"),
  time("race.bestLapS", "Best lap"),
  number("Race", "race.passed", "Checkpoints passed"),
  number("Race", "race.checkpoints", "Checkpoints"),
  flag("Race", "race.inEvent", "Taking part in an event", "Yes", "No"),
  flag("Race", "race.finished", "Finished", "Yes", "No"),
  flag("Race", "race.disqualified", "Disqualified", "Yes", "No"),
];

/** The game sends newtons; people think in kilograms. */
export const KG_PER_N = 1 / 9.80665;

export type WheelKey = Exclude<keyof Wheel, "f" | "r" | "surface">;
export const wheelValues: { key: WheelKey; label: string; unit: string; decimals: number; factor: number }[] = [
  { key: "damage", label: "Wear", unit: "%", decimals: 1, factor: 100 },
  { key: "tire", label: "Tyre temperature", unit: "°C", decimals: 0, factor: 1 },
  { key: "brake", label: "Brake temperature", unit: "°C", decimals: 0, factor: 1 },
  { key: "loadN", label: "Weight on the wheel", unit: "kg", decimals: 0, factor: KG_PER_N },
  { key: "susp", label: "Spring compression", unit: "%", decimals: 0, factor: 100 },
  { key: "suspM", label: "Spring travel", unit: "cm", decimals: 1, factor: 100 },
  { key: "slip", label: "Slip", unit: "%", decimals: 1, factor: 100 },
  { key: "slipDeg", label: "Slip angle", unit: "°", decimals: 1, factor: 1 },
  { key: "spin", label: "Rotation", unit: "rad/s", decimals: 0, factor: 1 },
];

/** Groups wheels into axles, front first. At full lock, the wheels of one axle are up to 0.4 m apart; axles are at least 1.2 m apart (real drives). */
export function axles<T extends { f: number; r: number }>(wheels: T[]): T[][] {
  const out: T[][] = [];
  for (const w of [...wheels].sort((a, b) => b.f - a.f || a.r - b.r)) {
    const last = out.at(-1);
    if (last?.[0] && Math.abs(last[0].f - w.f) < 0.6) last.push(w);
    else out.push([w]);
  }
  return out.map((a) => a.sort((x, y) => x.r - y.r));
}

/** Names of the wheels of one axle from left to right. */
export function sideNames(count: number): string[] {
  if (count === 1) return ["Middle"];
  if (count === 2) return ["Left", "Right"];
  if (count === 4) return ["Left outer", "Left inner", "Right inner", "Right outer"];
  return Array.from({ length: count }, (_, i) => `Wheel ${i + 1}`);
}
export const axleName = (i: number, count: number) => (count === 1 ? "Axle" : i === 0 ? "Front axle" : i === count - 1 ? "Rear axle" : `Axle ${i + 1}`);
