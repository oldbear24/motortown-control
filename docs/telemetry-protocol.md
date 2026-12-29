# Motor Town telemetry protocol (as implemented)

Source of truth: the document shipped with the game, `Documentation/Telemetry/MotorTownTelemetryProtocol.md`,
revision 3 (2026-10-11), protocol 1.2. This page is our own summary of what the decoder uses.

## Evidence levels

| Level | Meaning |
|---|---|
| **Documented** | Layout and unit are stated by the official document, and our decoder reproduces the official sample values |
| **Observed** | Additionally confirmed with a real capture from the running game |

### First recording, 2026-12-28

60 seconds with a semi and one trailer on autopilot, Steam build 27623177. The recording is private and not in the repository.

| Check | Result |
|---|---|
| Packets | 3,395 of 858 bytes, protocol 1.2, none rejected, 57 per second |
| Our decoder against the example decoder installed with the game | 115,430 values, no difference |
| Distance by position, speed and odometer | 1,001 m, 1,011 m, 1,012 m. During frame stutters the game moves the vehicle less than its speed suggests |
| Direction from the quaternion against the movement | Median difference 1.5° |
| Fuel ratio × capacity against the amount | Equal |
| Arrival after the game's clock | Median 2 ms, at most 35 ms |

**Observed** with plausible values: position, direction, speed, RPM, gear, throttle, brake, steering, fuel in litres and percent,
coolant temperature (70 to 78 °C), odometer, weights with one empty trailer, trailer count, speed limit, route distance, autopilot,
model name and key.

**Still only documented:** cargo weight above zero, battery vehicles, reverse gear, pause, refuelling, engine damage, overheating, leaving a
vehicle, and a comparison with the values shown on the game's own display.

Notes: the vehicle ID was −6. Negative IDs do not identify a vehicle, so such a vehicle cannot be linked automatically. Fuel use reached
1,760 L/h at full throttle, far above real trucks.

## Transport

- IPv4 UDP unicast, output only. Default target `127.0.0.1:33330`, disabled by default.
- Up to 60 datagrams per second, one complete sample each. No sequence number and no session-end event.
- Only the vehicle **driven by the local player** is sent. Walking or riding as a passenger stops the stream.
- Other players' vehicles are never sent, and a dedicated server sends nothing.
- While the world is paused the stream continues with a paused flag and zeroed motion fields.

## Framing

Little-endian, no padding. 8-byte header: magic `MTTM`, major `u8`, minor `u8`, payload size `u16`.

| Version | Payload | Datagram |
|---|---|---|
| 1.0 | 145 | 153 |
| 1.1 | 841 | 849 |
| 1.2 | 850 | 858 |

Within major version 1, newer minors only append. The decoder requires `length == 8 + payload`, reads the blocks
it knows and ignores a longer tail. Any other major version is rejected.

## Fields we use

| Normalized field | Wire field | From | Conversion |
|---|---|---|---|
| `position` {x,y,z} | world position | 1.0 | cm → m |
| `headingDeg` | rotation quaternion | 1.0 | yaw about Z, 0–360, from world +X towards +Y |
| `speedKmh` | speed | 1.0 | none |
| `rpm`, `maxRpm` | engine RPM | 1.0 | max 0 (no engine) → both null |
| `gear` | current gear | 1.0 | negative reverse, 0 neutral |
| `throttle`, `brake` | inputs | 1.0 | none |
| `paused` | flags bit 0 | 1.0 | |
| `fuelPercent` | fuel ratio | 1.0 | × 100; null when the fuel type is "none" |
| `fuelL` / `energyKwh` | fuel amount | 1.1 | kWh for electric vehicles, otherwise litres |
| `vehicleRef` | key, name, id, class hash | 1.0/1.1 | id is not unique and may be −1 |
| `odometerKm` | odometer | 1.1 | none |
| `grossWeightKg` | gross weight | 1.1/1.2 | combination weight when 1.2 is available |
| `cargoWeightKg` | cargo weight | 1.1 | this vehicle only |
| `trailerCargoWeightKg`, `trailerCount` | trailers | 1.2 | null before 1.2 |
| `destinationDistanceM` | route distance | 1.1 | −1 → null |
| `coolantTempC` | engine coolant temperature | 1.1 | none; the game simulates it only in driving and race modes |
| `engineOverheated` | flags2 bit 2 | 1.1 | the game's own warning, no threshold of ours |
| `speedLimitKmh` | road limit | 1.1 | 0 → null |
| `aiDriving` | flags2 bit 1 | 1.1 | autopilot of the player's **own** vehicle |
| `torqueNm`, `powerKw`, `boostBar`, `fuelRateLph`, `motorPowerRatio` | engine values | 1.1 | kWh per hour for electric vehicles |
| `wheels` | up to 10 wheel records | 1.1 | tyre and brake °C, damage, position, surface while in contact |
| `weather`, `rainStrength`, `airTempC`, `timeOfDayH` | environment | 1.1 | words instead of numbers |
| `mission`, `destination`, `turnSignal`, `race` | activity | 1.1 | absent when there is none; 255 becomes "unknown" |
| `cruiseKmh`, `limiterKmh` | targets | 1.1 | only while active |
| `accelMs2`, `steering`, `clutch`, `handbrake`, `headlight`, `highBeam`, `ignition` | inputs and state | 1.0/1.1 | none |
| `motion` | velocity, acceleration and rotation of the vehicle, pitch and roll | 1.0 | metres, degrees; nose up, leaning right and turning right are positive |
| `abs`, `tractionControl`, `revLimiter`, `shifting`, `autoShift`, `brakeLights`, `horn`, `wrongWay`, `trailerAttached`, `police`, `suspect` | flags | 1.1 | none |
| `transmission`, `fuelType`, `autopilotMode` | enumerations | 1.1 | words |
| `gearRatio`, `forwardGears`, `reverseGears`, `autopilotMaxKmh`, `fuelEconomyKpl`, `energyCapacityKwh`, `wheelCount` | details | 1.0/1.1 | 0 → null where it means "undefined" |
| `vehicleWeightKg` | gross weight | 1.2 | without trailers |
| `wheels[]` `spin`, `slip`, `slipDeg`, `susp`, `suspM`, `loadN` | wheel records | 1.1 | slip above 100 is left out: it only occurs when the vehicle hardly moves |
| `race` `passed`, `checkpoints`, `inEvent`, `finished`, `disqualified` | race section and flags | 1.1 | index of the last checkpoint + 1 |
| `moneyBalance` | money | 1.1 | the player's own balance; opt-in, off by default |

Not used, because they add nothing for a driver: frame number, world velocity (speed and direction say the same) and the reverse flag (a negative
gear says the same).

The signs of `motion` were compared with the recorded drive: measured rotation and the change of the angles agree.

A v1.0 packet has no fields from 1.1 or 1.2, so those values are **null**, never zero.

## Not present in the protocol

Game version, server name or address, player identity, vehicle ownership, company, AI vehicles, other players,
map or world identifier, earnings events and UTC time.

## Making a recording

1. In the game: Options → Gameplay → enable **Telemetry Output**, format **Motor Town v1**, address `127.0.0.1`, port `33330`.
2. Run `agent capture --out captures/<scenario>.capture.jsonl --duration 60s` for each scenario: stationary,
   accelerating, braking, shifting, steering, refuelling, trailer attached, leaving and entering a vehicle,
   public multiplayer, disconnecting.
3. Note the speed, gear, fuel and cargo weight shown in the game at a known moment for comparison.

Captures stay local (`/captures/` is ignored by Git).
