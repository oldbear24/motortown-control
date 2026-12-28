// Package providers converts source data into normalized samples and sessions.
package providers

import (
	"strconv"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// Normalize converts a packet to the application's schema. Fields that the packet's
// protocol version does not carry stay nil.
func Normalize(p *decoder.Packet, source string, shareMoney bool) protocol.Sample {
	num := func(v float64, decimals int) *float64 { return protocol.Ptr(units.Round(v, decimals)) }
	s := protocol.Sample{
		Source: source, ProtocolVersion: protocol.Ptr(p.Version()), IsDriving: p.InVehicle(), Paused: protocol.Ptr(p.Paused()),
		Position: &protocol.Position{X: units.Round(units.CmToM(float64(p.PositionCm[0])), 2),
			Y: units.Round(units.CmToM(float64(p.PositionCm[1])), 2), Z: units.Round(units.CmToM(float64(p.PositionCm[2])), 2)},
		SpeedKmh: num(float64(p.SpeedKmh), 2), Gear: protocol.Ptr(int(p.Gear)),
		Throttle: num(float64(p.Throttle), 3), Brake: num(float64(p.Brake), 3),
		VehicleRef: &protocol.VehicleRef{GameID: strconv.FormatInt(p.VehicleID, 10), ClassHash: p.ClassHash},
	}
	q := p.RotationXYZW
	if deg, ok := units.YawDeg(float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])); ok {
		s.HeadingDeg = num(deg, 1)
	}
	if p.EngineMaxRPM > 0 { // both are 0 when the vehicle has no engine component
		s.RPM, s.MaxRPM = num(float64(p.EngineRPM), 0), num(float64(p.EngineMaxRPM), 0)
	}
	fuelPercent := num(min(100, max(0, float64(p.FuelRatio)*100)), 2)
	b := p.V11
	if b == nil {
		s.FuelPercent = fuelPercent
		return s
	}
	s.VehicleRef.Key, s.VehicleRef.Name = b.VehicleKey, b.VehicleName
	switch b.FuelType {
	case decoder.FuelNone: // no tank: the ratio is a default, not a measurement
	case decoder.FuelElectric:
		s.FuelPercent, s.EnergyKwh = fuelPercent, num(float64(b.FuelAmount), 3)
	case decoder.FuelUnknown: // the unit is not known
		s.FuelPercent = fuelPercent
	default:
		s.FuelPercent, s.FuelL = fuelPercent, num(float64(b.FuelAmount), 3)
		if b.FuelCapacity > 0 {
			s.FuelCapacityL = num(float64(b.FuelCapacity), 1)
		}
	}
	addDetails(&s, p, b)
	s.OdometerKm = num(b.OdometerKm, 4)
	s.GrossWeightKg, s.CargoWeightKg = num(float64(b.GrossWeightKg), 1), num(float64(b.CargoWeightKg), 1)
	s.EngineDamage = num(min(1, max(0, float64(b.EngineDamage))), 3)
	s.AIDriving = protocol.Ptr(b.Flags2&decoder.Flag2AIDriving != 0)
	if p.EngineMaxRPM > 0 {
		s.CoolantTempC = num(float64(b.CoolantTempC), 1)
		s.EngineOverheated = protocol.Ptr(b.Flags2&decoder.Flag2Overheated != 0)
	}
	if b.RoadSpeedLimitKmh > 0 {
		s.SpeedLimitKmh = num(float64(b.RoadSpeedLimitKmh), 0)
	}
	if b.DestinationDistanceM >= 0 {
		s.DestinationDistanceM = num(float64(b.DestinationDistanceM), 0)
	}
	if shareMoney {
		s.MoneyBalance = protocol.Ptr(b.Money)
	}
	if t := p.V12; t != nil {
		s.GrossWeightKg = num(float64(t.CombinationGrossWeightKg), 1)
		s.TrailerCargoWeightKg = num(float64(t.TrailersCargoWeightKg), 1)
		s.TrailerCount = protocol.Ptr(int(t.TrailerCount))
	}
	return s
}

func word(names []string, i uint8) string {
	if int(i) < len(names) {
		return names[i]
	}
	return "unknown" // 255, or a value of a newer game version
}

// Words for the enumerations of the protocol. An empty word means "none".
var (
	turnSignals  = []string{"", "left", "right", "hazard"}
	missions     = []string{"", "time_attack", "autocross", "delivery", "race", "police"}
	weathers     = []string{"sunny", "rain", "fog"}
	destinations = []string{"", "quest", "cargo", "mail", "passenger", "bus_stop", "towing", "police", "fire", "escort", "event", "custom_marker"}
	raceKinds    = []string{"", "event", "time_attack", "autocross"}
	surfaces     = []string{"default", "grass", "dirt", "vehicle", "metal", "asphalt", "wood", "snow", "rubber", "plastic", "sand", "mud", "water"}
)

func addDetails(s *protocol.Sample, p *decoder.Packet, b *decoder.BlockV11) {
	num := func(v float32, decimals int) *float64 { return protocol.Ptr(units.Round(float64(v), decimals)) }
	on := func(bit uint32) *bool { return protocol.Ptr(b.Flags2&bit != 0) }
	s.Steering, s.Clutch, s.Handbrake = num(p.Steering, 3), num(p.Clutch, 3), protocol.Ptr(p.Handbrake || b.Flags2&decoder.Flag2ParkingBrake != 0)
	s.AccelMs2 = num(p.AccelCmS2[0]/100, 2)
	s.Ignition, s.HighBeam, s.Headlight = on(decoder.Flag2Ignition), on(decoder.Flag2HighBeam), protocol.Ptr(p.Flags&decoder.FlagHeadlight != 0)
	if p.EngineMaxRPM > 0 {
		s.TorqueNm, s.PowerKw = num(b.EngineTorqueNm, 0), num(b.EnginePowerKw, 1)
		if b.FuelType == decoder.FuelElectric {
			s.MotorPowerRatio = num(b.EVPowerRatio, 3)
		} else {
			s.BoostBar = num(b.BoostBar, 2)
		}
	}
	if b.FuelType != decoder.FuelNone && b.FuelType != decoder.FuelUnknown && b.FuelRateLph >= 0 {
		s.FuelRateLph = num(b.FuelRateLph, 1)
	}
	if p.Flags&decoder.FlagCruise != 0 {
		s.CruiseKmh = num(b.CruiseTargetKmh, 0)
	}
	if b.Flags2&decoder.Flag2LimiterActive != 0 {
		s.LimiterKmh = num(b.LimiterTargetKmh, 0)
	}
	s.TurnSignal, s.Mission, s.Destination = word(turnSignals, b.TurnSignal), word(missions, b.MissionType), word(destinations, b.DestinationKind)
	s.Weather, s.RainStrength = word(weathers, b.Weather), num(min(1, max(0, b.RainStrength)), 2)
	s.AirTempC, s.TimeOfDayH = num(b.AirTempC, 1), num(min(24, max(0, b.TimeOfDayH)), 2)
	if kind := word(raceKinds, b.RaceSource); kind != "" {
		r := &protocol.Race{Kind: kind, ElapsedS: *num(max(0, b.RaceElapsedS), 3), LapS: *num(max(0, b.LapTimeS), 3)}
		count := func(v int) *int { // 0 means "not available" for all of them
			if v == 0 {
				return nil
			}
			return &v
		}
		r.Position, r.Racers, r.Lap, r.Laps = count(int(b.RacePosition)), count(int(b.NumRacers)), count(int(b.LapNumber)), count(int(b.TotalLaps))
		if b.LastLapS > 0 {
			r.LastLapS = num(b.LastLapS, 3)
		}
		if b.BestLapS > 0 {
			r.BestLapS = num(b.BestLapS, 3)
		}
		s.Race = r
	}
	for _, w := range b.Wheels {
		out := protocol.Wheel{ForwardM: *num(w.ForwardM, 2), RightM: *num(w.RightM, 2), TireTempC: *num(w.TireTempC, 0),
			BrakeTempC: *num(w.BrakeTempC, 0), Damage: *num(min(1, max(0, w.Damage)), 3)}
		if w.Contact { // the game reports "default" while the wheel is in the air
			out.Surface = word(surfaces, w.Surface)
		}
		s.Wheels = append(s.Wheels, out)
	}
}

// Capabilities lists the metrics that a sample actually contains.
func Capabilities(s *protocol.Sample) []string {
	var out []string
	add := func(name string, ok bool) {
		if ok {
			out = append(out, name)
		}
	}
	add("position", s.Position != nil)
	add("headingDeg", s.HeadingDeg != nil)
	add("speedKmh", s.SpeedKmh != nil)
	add("rpm", s.RPM != nil)
	add("gear", s.Gear != nil)
	add("fuelL", s.FuelL != nil)
	add("fuelPercent", s.FuelPercent != nil)
	add("energyKwh", s.EnergyKwh != nil)
	add("odometerKm", s.OdometerKm != nil)
	add("grossWeightKg", s.GrossWeightKg != nil)
	add("cargoWeightKg", s.CargoWeightKg != nil)
	add("trailerCargoWeightKg", s.TrailerCargoWeightKg != nil)
	add("trailerCount", s.TrailerCount != nil)
	add("speedLimitKmh", s.SpeedLimitKmh != nil)
	add("destinationDistanceM", s.DestinationDistanceM != nil)
	add("engineDamage", s.EngineDamage != nil)
	add("coolantTempC", s.CoolantTempC != nil)
	add("engineOverheated", s.EngineOverheated != nil)
	add("aiDriving", s.AIDriving != nil)
	add("moneyBalance", s.MoneyBalance != nil)
	add("engineOutput", s.PowerKw != nil)
	add("fuelRateLph", s.FuelRateLph != nil)
	add("wheels", len(s.Wheels) > 0)
	add("environment", s.Weather != "")
	add("race", s.Race != nil)
	return out
}

// Session boundaries. The game sends no session event, so they are derived from silence,
// a restarted game clock and a different vehicle.
const (
	SessionGap    = 2 * time.Minute
	MaxSessionAge = 12 * time.Hour

	// A larger difference between the game's clock and arrival is not a delayed packet.
	maxDelay = 10 * time.Second
)

// Identity distinguishes vehicles as far as the game allows. Equal identities do not
// prove that it is the same vehicle.
type identity struct {
	id   int64
	hash uint32
	key  string
}

// Output is one sample to upload, or the end of a session.
type Output struct {
	SessionID string
	Ordinal   int64
	Sample    *protocol.Sample
	Ended     bool
}

// Sampler reduces the 60 Hz stream to one sample per interval and assigns sessions.
// It is not safe for concurrent use.
type Sampler struct {
	interval   time.Duration
	source     string
	shareMoney bool
	newSession func() (id string, ordinal int64, err error)
	base       time.Time // wall clock at start; later times add the monotonic difference

	open      bool
	sessionID string
	ordinal   int64
	seq       int64
	started   time.Time
	ident     identity
	lastValid time.Time
	lastEmit  time.Time
	lastTick  int64
	epoch     time.Time // local time at which the game's clock was zero
}

// NewSampler creates a sampler.
func NewSampler(interval time.Duration, source string, shareMoney bool, newSession func() (string, int64, error)) *Sampler {
	return &Sampler{interval: interval, source: source, shareMoney: shareMoney, newSession: newSession, base: time.Now()}
}

// Wall converts a local time to a UTC timestamp that never jumps, even when the PC clock
// is adjusted while the agent is running.
func (s *Sampler) Wall(at time.Time) time.Time { return s.base.Add(at.Sub(s.base)).UTC() }

// captureTime places a packet on the local clock by the game's own timestamp. When this
// PC is busy, several seconds of packets can be read at once; stamped with the time of
// reading, the vehicle would seem to jump. Packets can only be late, never early, so the
// smallest delay seen so far gives the best estimate.
func (s *Sampler) captureTime(p *decoder.Packet, received time.Time) time.Time {
	tick := time.Duration(p.TimestampUs) * time.Microsecond
	delay := received.Sub(s.epoch.Add(tick))
	if s.epoch.IsZero() || delay < 0 || delay > maxDelay {
		s.epoch = received.Add(-tick)
		return received
	}
	return received.Add(-delay)
}

// Push handles a valid packet that was received at the given time.
func (s *Sampler) Push(p *decoder.Packet, received time.Time) ([]Output, error) {
	var out []Output
	ident := identity{id: p.VehicleID, hash: p.ClassHash}
	if p.V11 != nil {
		ident.key = p.V11.VehicleKey
	}
	if s.open && (ident != s.ident || received.Sub(s.lastValid) > SessionGap || p.TimestampUs < s.lastTick || received.Sub(s.started) > MaxSessionAge) {
		out = append(out, s.end())
	}
	if p.TimestampUs < s.lastTick {
		s.epoch = time.Time{} // the game was restarted, and its clock with it
	}
	at := s.captureTime(p, received)
	if !s.open {
		id, ordinal, err := s.newSession()
		if err != nil {
			return out, err
		}
		s.open, s.sessionID, s.ordinal, s.seq = true, id, ordinal, 0
		s.started, s.ident, s.lastEmit = received, ident, time.Time{}
	}
	s.lastValid, s.lastTick = received, p.TimestampUs
	// The small tolerance keeps a 1 Hz rate when frames arrive slightly early.
	if !s.lastEmit.IsZero() && at.Sub(s.lastEmit) < s.interval-10*time.Millisecond {
		return out, nil
	}
	s.lastEmit = at
	s.seq++
	sample := Normalize(p, s.source, s.shareMoney)
	sample.Sequence, sample.CapturedAt = s.seq, s.Wall(at)
	if err := sample.Validate(); err != nil {
		s.seq--
		return out, err
	}
	return append(out, Output{SessionID: s.sessionID, Ordinal: s.ordinal, Sample: &sample}), nil
}

// Expire ends the session after a long silence.
func (s *Sampler) Expire(now time.Time) []Output {
	if s.open && now.Sub(s.lastValid) > SessionGap {
		return []Output{s.end()}
	}
	return nil
}

// Close ends an open session on shutdown.
func (s *Sampler) Close() []Output {
	if s.open {
		return []Output{s.end()}
	}
	return nil
}

func (s *Sampler) end() Output {
	s.open = false
	return Output{SessionID: s.sessionID, Ordinal: s.ordinal, Ended: true}
}
