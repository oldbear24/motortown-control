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
}
export interface Wheel {
  f: number;
  r: number;
  tire: number;
  brake: number;
  damage: number;
  surface?: string;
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
  gameVehicleId: string;
  autoLink: boolean;
  observedStatus: "" | "driving" | "idle" | "loading" | "stuck" | "parked" | "unknown";
  observedNote: string;
  observedAt: string;
  observedBy: string;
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
  stopCount: number;
}
export interface Stop {
  x: number;
  y: number;
  label: string;
  dwellSeconds: number;
  action: "" | "stop" | "load" | "unload" | "refuel" | "waypoint";
  point: string;
}
export interface RouteStop extends Base, Stop {
  route: string;
  order: number;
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
}
export interface RouteGraph extends Base {
  name: string;
  version: string;
  source: string;
  license: string;
  nodeCount: number;
  edgeCount: number;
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
}
export interface TrackPoint {
  at: string;
  position: Position | null;
  break: boolean;
  metrics: Pick<Metrics, "speedKmh" | "rpm" | "fuelL" | "fuelPercent" | "energyKwh" | "coolantTempC">;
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
