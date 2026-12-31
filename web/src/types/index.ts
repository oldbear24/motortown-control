export type Role = "owner" | "admin" | "dispatcher" | "viewer";

interface Base {
  id: string;
  created: string;
  updated: string;
  company: string;
}

export interface Company extends Omit<Base, "company"> {
  name: string;
  owner: string;
  timezone: string;
  currencyLabel: string;
  isDemo: boolean;
  defaultMap: string;
}
export interface Membership extends Base {
  user: string;
  role: Role;
  shareLocation: boolean;
  expand?: { user?: { id: string; name: string } };
}
export interface Position {
  x: number;
  y: number;
  z: number;
}
export interface VehicleRef {
  key?: string;
  name?: string;
  gameId?: string;
  classHash?: number;
}

/** null always means "not available", never zero. */
export interface Metrics {
  speedKmh: number | null;
  rpm: number | null;
  maxRpm: number | null;
  gear: number | null;
  throttle: number | null;
  brake: number | null;
  headingDeg: number | null;
  fuelL: number | null;
  fuelCapacityL: number | null;
  fuelPercent: number | null;
  energyKwh: number | null;
  odometerKm: number | null;
  grossWeightKg: number | null;
  cargoWeightKg: number | null;
  trailerCargoWeightKg: number | null;
  trailerCount: number | null;
  speedLimitKmh: number | null;
  destinationDistanceM: number | null;
  engineDamage: number | null;
  coolantTempC: number | null;
  engineOverheated: boolean | null;
  moneyBalance: number | null;
  aiDriving: boolean | null;
  paused: boolean | null;
  // Sent by the Windows app. Absent means unknown or not applicable.
  steering?: number;
  clutch?: number;
  handbrake?: boolean;
  accelMs2?: number;
  torqueNm?: number;
  powerKw?: number;
  boostBar?: number;
  fuelRateLph?: number;
  motorPowerRatio?: number;
  cruiseKmh?: number;
  limiterKmh?: number;
  ignition?: boolean;
  headlight?: boolean;
  highBeam?: boolean;
  turnSignal?: string;
  mission?: string;
  destination?: string;
  weather?: string;
  rainStrength?: number;
  airTempC?: number;
  timeOfDayH?: number;
  race?: Race;
  wheels?: Wheel[];
  // Since version 0.3 of the app.
  transmission?: string;
  fuelType?: string;
  autopilotMode?: string;
  autopilotMaxKmh?: number;
  forwardGears?: number;
  reverseGears?: number;
  gearRatio?: number;
  fuelEconomyKpl?: number;
  energyCapacityKwh?: number;
  vehicleWeightKg?: number;
  wheelCount?: number;
  abs?: boolean;
  tractionControl?: boolean;
  revLimiter?: boolean;
  shifting?: boolean;
  autoShift?: boolean;
  brakeLights?: boolean;
  horn?: boolean;
  wrongWay?: boolean;
  trailerAttached?: boolean;
  police?: boolean;
  suspect?: boolean;
  motion?: Motion;
}
/** Seen from the vehicle: metres, degrees and seconds. */
export interface Motion {
  forward: number;
  right: number;
  up: number;
  accelRight: number;
  accelUp: number;
  pitch: number;
  roll: number;
  pitchRate: number;
  rollRate: number;
  yawRate: number;
}
export interface Wheel {
  f: number;
  r: number;
  tire: number;
  brake: number;
  damage: number;
  /** Absent while the wheel is in the air. */
  surface?: string;
  spin?: number;
  slip?: number;
  slipDeg?: number;
  susp?: number;
  suspM?: number;
  loadN?: number;
}
export interface Race {
  kind: string;
  position?: number;
  racers?: number;
  lap?: number;
  laps?: number;
  elapsedS: number;
  lapS: number;
  lastLapS?: number;
  bestLapS?: number;
  passed?: number;
  checkpoints?: number;
  inEvent?: boolean;
  finished?: boolean;
  disqualified?: boolean;
}
export interface LiveState extends Base {
  agent: string;
  driver: string;
  vehicle: string;
  session: string;
  source: "native_udp" | "synthetic_demo";
  vehicleRef: VehicleRef | null;
  metrics: Metrics;
  position: Position | null;
  positionWithheld: boolean;
  status: "driving" | "stopped" | "paused" | "ended";
  observedAt: string;
  receivedAt: string;
  warnings: Warning[] | null;
  /** How far the fuel lasts at the consumption of the current trip. */
  rangeM: number | null;
}
export interface Agent extends Base {
  registeredBy: string;
  name: string;
  platform: string;
  version: string;
  lastSeen: string;
  gameState: "" | "no_data" | "invalid" | "receiving" | "interrupted";
  clockOffsetMs: number;
  revokedAt: string;
  health: {
    detectedFormat: string;
    lastPacketAt: string | null;
    packetsReceived: number;
    packetsInvalid: number;
    queuedSamples: number;
    droppedSamples: number;
    uploadLatencyMs: number | null;
    listenAddress: string;
    demoMode: boolean;
  } | null;
}
export type DriverType = "self" | "human" | "ai" | "unassigned";
export interface Vehicle extends Base {
  label: string;
  model: string;
  type: "car" | "truck" | "bus" | "taxi" | "trailer" | "emergency" | "other";
  driverType: DriverType;
  assignedUser: string;
  capacity: number | null;
  active: boolean;
  assignedRoute: string;
  notes: string;
  gameVehicleKey: string;
  observedStatus: "" | "driving" | "idle" | "loading" | "stuck" | "parked" | "unknown";
  observedNote: string;
  observedAt: string;
  observedBy: string;
}
/** "When this member drives this model with this number, it is this vehicle." */
export interface VehicleLink extends Base {
  user: string;
  vehicle: string;
  gameVehicleKey: string;
  /** Empty when the vehicle has no number. */
  gameVehicleId: string;
}
export interface Assumptions {
  averageSpeedKmh?: number | null;
  loadingMinutes?: number | null;
  turnaroundMinutes?: number | null;
  revenuePerCycle?: number | null;
  costPerHour?: number | null;
}
export interface Route extends Base {
  name: string;
  type: "bus" | "cargo" | "taxi" | "other";
  loop: boolean;
  status: "draft" | "active" | "archived";
  assumptions: Assumptions | null;
  notes: string;
  graph: string;
  /** Uses the roads that members have driven. */
  driven: boolean;
  stopCount: number;
}
export interface Stop {
  x: number;
  y: number;
  label: string;
  dwellSeconds: number;
  action: "" | "stop" | "load" | "unload" | "refuel" | "waypoint";
  point: string;
  /** What is loaded or unloaded, by its ID in the imported world. */
  cargo: string;
  amount: number | null;
}
export interface RouteStop extends Base, Stop {
  route: string;
  order: number;
}
/** A message on the CB radio, as one member has heard it. */
export interface CbHeard extends Base {
  user: string;
  sender: string;
  channel: number;
  text: string;
  /** From 1 to 9, and null for an own message. */
  signal: number | null;
}
export interface MapPoint extends Base {
  label: string;
  type: "depot" | "bus_stop" | "delivery" | "fuel" | "garage" | "taxi" | "landmark" | "other";
  x: number;
  y: number;
  source: string;
  verified: boolean;
  notes: string;
}
export interface Affine {
  a: number;
  b: number;
  c: number;
  d: number;
  e: number;
  f: number;
}
export interface ControlPoint {
  px: number;
  py: number;
  x: number;
  y: number;
}
export interface MapDataset extends Base {
  collectionId: string;
  collectionName: string;
  name: string;
  version: string;
  kind: "image" | "grid";
  image: string;
  widthPx: number;
  heightPx: number;
  source: string;
  license: string;
  attribution: string;
  calibrationPoints: ControlPoint[] | null;
  transform: Affine | null;
  residualM: number | null;
  calibrationState: "" | "none" | "approximate" | "validated";
  /** Set when the image came with an imported world. */
  world: string;
}
export interface World extends Base {
  name: string;
  version: string;
  source: string;
  license: string;
  attribution: string;
  cargoCount: number;
  siteCount: number;
  data: { cargos: Cargo[] | null; sites: Site[] | null; stops: { name: string; x: number; y: number }[] | null; places?: MapPlace[] | null };
}
/** A point of interest, such as a fuel station or a town. */
export interface MapPlace {
  kind: string;
  name: string;
  x: number;
  y: number;
  note?: string;
}
export interface Cargo {
  id: string;
  name: string;
  massKg?: number;
}
export interface Site {
  id: string;
  name: string;
  kind: string;
  area?: string;
  x: number;
  y: number;
  recipes?: Recipe[];
  accepts?: string[];
  feeds?: string[];
}
export interface Recipe {
  in?: Amount[];
  out?: Amount[];
  seconds?: number;
  speed?: number;
}
/** A number of pieces of one of several kinds of cargo. */
export interface Amount {
  of: string[];
  n: number;
}
export interface RouteGraph extends Base {
  name: string;
  version: string;
  source: string;
  license: string;
  nodeCount: number;
  edgeCount: number;
  /** Set when the roads came with an imported world. */
  world: string;
}
export interface Session extends Base {
  agent: string;
  driver: string;
  vehicle: string;
  vehicleRef: VehicleRef | null;
  startedAt: string;
  endedAt: string;
}
export interface Trip extends Base {
  session: string;
  driver: string;
  vehicle: string;
  vehicleRef: VehicleRef | null;
  state: "active" | "completed";
  source: string;
  startedAt: string;
  endedAt: string;
  durationS: number;
  movingS: number;
  pausedS: number;
  distanceM: number | null;
  distanceMethod: "" | "position" | "odometer" | "speed_estimate";
  odometerDistanceM: number | null;
  maxSpeedKmh: number | null;
  avgMovingSpeedKmh: number | null;
  fuelUsedL: number | null;
  energyUsedKwh: number | null;
  balanceChange: number | null;
  earnings: number | null;
  costs: number | null;
  notes: string;
  quality: { positionCoverage: number; gapSeconds: number; positionJumps: number; refuels: number; fuelAnomalies: number } | null;
  condition: Condition | null;
  stats: TripStats | null;
}
/** How a trip was driven. The style counts only what the player drove, not the autopilot. */
export interface TripStats {
  hardBrakes: number;
  sharpTurns: number | null;
  speedingS: number;
  limitS: number;
  idleS: number;
  autopilotS: number;
  styleM: number;
  tonneKm: number | null;
  zeroTo100S: number | null;
  brake100M: number | null;
  /** Sums of the steps of the balance. Absent in trips from before version 0.5. */
  earned?: number | null;
  spent?: number | null;
}
export interface Warning {
  kind: string;
  severity: "warning" | "critical";
  message: string;
}
/** A job: a transport that a member can take. */
export interface Order extends Base {
  status: "open" | "taken" | "done";
  cargo: string;
  cargoName: string;
  amount: number | null;
  targetKg: number | null;
  fromId: string;
  fromName: string;
  fromX: number;
  fromY: number;
  toId: string;
  toName: string;
  toX: number;
  toY: number;
  chain: string;
  note: string;
  createdBy: string;
  assignee: string;
  takenAt: string;
  loadedAt: string;
  doneAt: string;
  deliveredKg: number;
  deliveries: number;
  automatic: boolean;
  /** By how much the balance of the driver rose at the deliveries. */
  earned: number | null;
}
/** Cargo that was loaded (positive) or unloaded (negative). */
export interface Handling extends Base {
  session: string;
  driver: string;
  at: string;
  kg: number;
  position: Position | null;
  siteName: string;
  open: boolean;
  order: string;
  /** By how much the balance rose while unloading. */
  paid: number | null;
}
/** A time challenge: from the start, past the point in between if there is one, to the finish. */
export interface Challenge extends Base {
  name: string;
  startX: number;
  startY: number;
  endX: number;
  endY: number;
  via: { x: number; y: number } | null;
  radiusM: number;
  createdBy: string;
}
/** A course of the game. Laps belong to it by where they lead, because the game has no names. */
export interface RaceTrack extends Base {
  name: string;
  kind: string;
  startX: number;
  startY: number;
  lengthM: number;
}
export interface RaceLap extends Base {
  track: string;
  driver: string;
  model: string;
  startedAt: string;
  seconds: number;
  lengthM: number;
  number: number | null;
  maxSpeedKmh: number | null;
}
export interface Rank {
  driver: string;
  trips: number;
  distanceM: number;
  movingS: number;
  deliveredKg: number;
  deliveries: number;
  jobs: number;
  /** Null without a visible balance. */
  earned: number | null;
  fuelUsedL: number;
  fuelPer100Km: number | null;
  fuelPer100Tkm: number | null;
  hardPer100Km: number | null;
  speedingShare: number | null;
}
/** The state of the vehicle over a trip. Damage goes from 0 (new) to 1. */
export interface Condition {
  wheels?: { f: number; r: number; start: number; end: number }[];
  engineStart: number | null;
  engineEnd: number | null;
  maxCoolantC: number | null;
  maxTireC: number | null;
  maxBrakeC: number | null;
  maxPowerKw: number | null;
  overheatedS: number;
}
export interface TrackPoint {
  at: string;
  position: Position | null;
  /** The way from the previous point. */
  via?: [number, number][];
  break: boolean;
  /** Unknown values are absent. */
  metrics: Partial<Metrics>;
}
export interface Notice extends Base {
  type: string;
  severity: "info" | "warning" | "critical";
  message: string;
  readAt: string;
}
export interface Invitation extends Base {
  role: Role;
  label: string;
  expiresAt: string;
  maxUses: number;
  useCount: number;
  revokedAt: string;
}
export interface AuditEvent extends Base {
  actor: string;
  action: string;
  objectType: string;
  detail: string;
}
export interface Capability {
  field: string;
  group: "own_vehicle" | "ai_fleet";
  status: "observed" | "documented" | "unsupported" | "manual";
  source: string;
  note: string;
}
export interface Capabilities {
  serverTime: string;
  demo: boolean;
  capabilities: Capability[];
  thresholds: { staleSeconds: number; lostSeconds: number; agentOfflineSeconds: number };
  retention: { sampleHours: number; trackHours: number };
}
export interface Leg {
  from: number;
  to: number;
  method: "straight_line" | "road_graph" | "unavailable";
  lengthM: number | null;
  seconds: number | null;
  snapFromM: number | null;
  snapToM: number | null;
  problem?: string;
  coordinates: [number, number][] | null;
  /** Set when the time comes from earlier drives: the part of the way that has been driven. */
  measured?: number;
}
export interface Preview {
  legs: Leg[] | null;
  roadRoute: boolean;
  lengthM: number | null;
  travelS: number | null;
  cycleMinutes: number | null;
  grossPerHour: number | null;
  netPerHour: number | null;
}
