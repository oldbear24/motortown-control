// Package protocol defines the application-owned wire format between the agent and
// the server. It is NOT the game's packet format: see internal/agent/decoder for that.
//
// Every metric that the game may not provide is a pointer. nil means "not available"
// and is serialized as null. A missing value must never be replaced by zero.
package protocol

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"
)

// SchemaVersion is independent of the application version and the game protocol version.
// Version 2 added the detailed engine, environment, race and wheel values, version 3 the
// remaining values of the game's protocol. The server accepts all versions from
// MinSchemaVersion on.
const (
	SchemaVersion    = 3
	MinSchemaVersion = 1
)

// Hard limits enforced by both sides.
const (
	MaxSamplesPerBatch = 200
	MaxBatchBytes      = 1 << 20
)

// Sources of a sample.
const (
	SourceNativeUDP = "native_udp"
	SourceSynthetic = "synthetic_demo"
)

// Position is a point in the game world in metres. Axes are the game's own (Z up).
type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

// VehicleRef is what the game says about the driven vehicle. GameID is neither unique nor
// permanent (ADR 0010).
type VehicleRef struct {
	Key       string `json:"key,omitempty"`
	Name      string `json:"name,omitempty"`
	GameID    string `json:"gameId,omitempty"`
	ClassHash uint32 `json:"classHash,omitempty"`
}

// Number is the number of the vehicle in the list of its owner, a player or a company. Two
// owners can have the same number. It is empty for zero and negative IDs, which the game
// gives to vehicles that nobody owns, such as spawned and rented ones.
func (v *VehicleRef) Number() string {
	if id, err := strconv.ParseInt(v.GameID, 10, 64); err != nil || id <= 0 {
		return ""
	}
	return v.GameID
}

// Sample is one normalized observation.
type Sample struct {
	Sequence   int64     `json:"sequence"`
	CapturedAt time.Time `json:"capturedAt"`
	Source     string    `json:"source"`

	ProtocolVersion *string     `json:"protocolVersion"`
	VehicleRef      *VehicleRef `json:"vehicleRef"`

	Position   *Position `json:"position"`
	HeadingDeg *float64  `json:"headingDeg"`
	SpeedKmh   *float64  `json:"speedKmh"`
	RPM        *float64  `json:"rpm"`
	MaxRPM     *float64  `json:"maxRpm"`
	Gear       *int      `json:"gear"`
	Throttle   *float64  `json:"throttle"`
	Brake      *float64  `json:"brake"`

	FuelL         *float64 `json:"fuelL"`
	FuelCapacityL *float64 `json:"fuelCapacityL"`
	EnergyKwh     *float64 `json:"energyKwh"`
	FuelPercent   *float64 `json:"fuelPercent"`

	OdometerKm           *float64 `json:"odometerKm"`
	GrossWeightKg        *float64 `json:"grossWeightKg"`
	CargoWeightKg        *float64 `json:"cargoWeightKg"`
	TrailerCargoWeightKg *float64 `json:"trailerCargoWeightKg"`
	TrailerCount         *int     `json:"trailerCount"`

	SpeedLimitKmh        *float64 `json:"speedLimitKmh"`
	DestinationDistanceM *float64 `json:"destinationDistanceM"`
	EngineDamage         *float64 `json:"engineDamage"`
	CoolantTempC         *float64 `json:"coolantTempC"`
	EngineOverheated     *bool    `json:"engineOverheated"`
	MoneyBalance         *int64   `json:"moneyBalance"`

	// Schema 2. These values are left out when they are unknown or do not apply.
	Steering        *float64 `json:"steering,omitempty"` // -1 left to 1 right
	Clutch          *float64 `json:"clutch,omitempty"`
	Handbrake       *bool    `json:"handbrake,omitempty"`
	AccelMs2        *float64 `json:"accelMs2,omitempty"` // forward
	TorqueNm        *float64 `json:"torqueNm,omitempty"`
	PowerKw         *float64 `json:"powerKw,omitempty"`
	BoostBar        *float64 `json:"boostBar,omitempty"`
	FuelRateLph     *float64 `json:"fuelRateLph,omitempty"` // kWh per hour for electric vehicles
	MotorPowerRatio *float64 `json:"motorPowerRatio,omitempty"`
	CruiseKmh       *float64 `json:"cruiseKmh,omitempty"`  // only while cruise control is active
	LimiterKmh      *float64 `json:"limiterKmh,omitempty"` // only while the limiter is active
	Ignition        *bool    `json:"ignition,omitempty"`
	Headlight       *bool    `json:"headlight,omitempty"`
	HighBeam        *bool    `json:"highBeam,omitempty"`
	TurnSignal      string   `json:"turnSignal,omitempty"`
	Mission         string   `json:"mission,omitempty"`
	Destination     string   `json:"destination,omitempty"`
	Weather         string   `json:"weather,omitempty"`
	RainStrength    *float64 `json:"rainStrength,omitempty"`
	AirTempC        *float64 `json:"airTempC,omitempty"`
	TimeOfDayH      *float64 `json:"timeOfDayH,omitempty"`
	Race            *Race    `json:"race,omitempty"`
	Wheels          []Wheel  `json:"wheels,omitempty"`

	// Schema 3.
	Transmission      string   `json:"transmission,omitempty"`
	FuelType          string   `json:"fuelType,omitempty"`
	AutopilotMode     string   `json:"autopilotMode,omitempty"`   // cruise_control or autopilot
	AutopilotMaxKmh   *float64 `json:"autopilotMaxKmh,omitempty"` // only when the player set a cap
	ForwardGears      *int     `json:"forwardGears,omitempty"`
	ReverseGears      *int     `json:"reverseGears,omitempty"`
	GearRatio         *float64 `json:"gearRatio,omitempty"`
	FuelEconomyKpl    *float64 `json:"fuelEconomyKpl,omitempty"` // km per kWh for electric vehicles
	EnergyCapacityKwh *float64 `json:"energyCapacityKwh,omitempty"`
	VehicleWeightKg   *float64 `json:"vehicleWeightKg,omitempty"` // without trailers
	WheelCount        *int     `json:"wheelCount,omitempty"`      // can exceed the wheels in detail
	Abs               *bool    `json:"abs,omitempty"`
	TractionControl   *bool    `json:"tractionControl,omitempty"`
	RevLimiter        *bool    `json:"revLimiter,omitempty"`
	Shifting          *bool    `json:"shifting,omitempty"`
	AutoShift         *bool    `json:"autoShift,omitempty"`
	BrakeLights       *bool    `json:"brakeLights,omitempty"`
	Horn              *bool    `json:"horn,omitempty"`
	WrongWay          *bool    `json:"wrongWay,omitempty"`
	TrailerAttached   *bool    `json:"trailerAttached,omitempty"`
	Police            *bool    `json:"police,omitempty"`
	Suspect           *bool    `json:"suspect,omitempty"`
	Motion            *Motion  `json:"motion,omitempty"`

	IsDriving bool  `json:"isDriving"`
	Paused    *bool `json:"paused"`
	// AIDriving means autopilot is driving the player's own vehicle. It says nothing
	// about company AI drivers.
	AIDriving *bool `json:"aiDriving"`
}

// Wheel is the state of one wheel. ForwardM and RightM tell its axle and side.
type Wheel struct {
	ForwardM   float64 `json:"f"`
	RightM     float64 `json:"r"`
	TireTempC  float64 `json:"tire"`
	BrakeTempC float64 `json:"brake"`
	Damage     float64 `json:"damage"`
	Surface    string  `json:"surface,omitempty"` // empty while the wheel is in the air

	// Schema 3.
	SpinRadS   *float64 `json:"spin,omitempty"`
	SlipRatio  *float64 `json:"slip,omitempty"`
	SlipDeg    *float64 `json:"slipDeg,omitempty"`
	Suspension *float64 `json:"susp,omitempty"`  // 0 extended to 1 compressed
	TravelM    *float64 `json:"suspM,omitempty"` // from the unloaded position
	LoadN      *float64 `json:"loadN,omitempty"`
}

// Motion is how the vehicle moves and leans, seen from the vehicle.
type Motion struct {
	ForwardMs     float64 `json:"forward"`
	RightMs       float64 `json:"right"`
	UpMs          float64 `json:"up"`
	AccelRightMs2 float64 `json:"accelRight"`
	AccelUpMs2    float64 `json:"accelUp"`
	PitchDeg      float64 `json:"pitch"`     // positive: nose up
	RollDeg       float64 `json:"roll"`      // positive: leaning to the right
	PitchDegS     float64 `json:"pitchRate"` // the same directions, per second
	RollDegS      float64 `json:"rollRate"`
	YawDegS       float64 `json:"yawRate"` // positive: turning right
}

// Race holds the values of the game's race timer. They are not official results.
type Race struct {
	Kind     string   `json:"kind"`
	Position *int     `json:"position,omitempty"`
	Racers   *int     `json:"racers,omitempty"`
	Lap      *int     `json:"lap,omitempty"`
	Laps     *int     `json:"laps,omitempty"`
	ElapsedS float64  `json:"elapsedS"`
	LapS     float64  `json:"lapS"`
	LastLapS *float64 `json:"lastLapS,omitempty"`
	BestLapS *float64 `json:"bestLapS,omitempty"`

	// Schema 3.
	Passed       *int  `json:"passed,omitempty"` // checkpoints passed
	Checkpoints  *int  `json:"checkpoints,omitempty"`
	InEvent      *bool `json:"inEvent,omitempty"`
	Finished     *bool `json:"finished,omitempty"`
	Disqualified *bool `json:"disqualified,omitempty"`
}

// MaxWheels is the number of wheels the game reports in detail.
const MaxWheels = 10

// Batch is one upload.
type Batch struct {
	SchemaVersion  int    `json:"schemaVersion"`
	BatchID        string `json:"batchId"`
	AgentSessionID string `json:"agentSessionId"`
	// SessionOrdinal grows with every session an agent starts and survives restarts.
	// Ordering uses (ordinal, sequence), so a wrong PC clock cannot reorder live state.
	SessionOrdinal int64     `json:"sessionOrdinal"`
	SentAt         time.Time `json:"sentAt"`
	SessionEnded   bool      `json:"sessionEnded"`
	Samples        []Sample  `json:"samples"`
}

// BatchAck confirms that a batch is stored durably.
type BatchAck struct {
	BatchID          string    `json:"batchId"`
	Accepted         int       `json:"accepted"`
	Duplicates       int       `json:"duplicates"`
	Rejected         int       `json:"rejected"`
	HighestSequence  int64     `json:"highestSequence"`
	ServerTime       time.Time `json:"serverTime"`
	PositionWithheld bool      `json:"positionWithheld"`
}

// GameState describes the local telemetry stream, separately from agent connectivity.
type GameState string

const (
	GameNoData      GameState = "no_data"     // nothing received on the UDP port
	GameInvalidData GameState = "invalid"     // packets arrive but none can be decoded
	GameReceiving   GameState = "receiving"   // valid packets within the stale threshold
	GameInterrupted GameState = "interrupted" // valid packets were received earlier
)

// Heartbeat is sent regularly, whether or not the game is running.
type Heartbeat struct {
	SentAt          time.Time  `json:"sentAt"`
	Version         string     `json:"version"`
	Platform        string     `json:"platform"`
	GameState       GameState  `json:"gameState"`
	DetectedFormat  string     `json:"detectedFormat"`
	LastPacketAt    *time.Time `json:"lastPacketAt"`
	PacketsReceived int64      `json:"packetsReceived"`
	PacketsInvalid  int64      `json:"packetsInvalid"`
	QueuedSamples   int64      `json:"queuedSamples"`
	DroppedSamples  int64      `json:"droppedSamples"`
	UploadLatencyMs *int64     `json:"uploadLatencyMs"`
	ListenAddress   string     `json:"listenAddress"`
	DemoMode        bool       `json:"demoMode"`
	Capabilities    []string   `json:"capabilities"`
}

// HeartbeatAck answers a heartbeat.
type HeartbeatAck struct {
	ServerTime    time.Time `json:"serverTime"`
	AgentID       string    `json:"agentId"`
	CompanyName   string    `json:"companyName"`
	SharePosition bool      `json:"sharePosition"`
}

// PairRequest enrolls an agent with a one-time code.
type PairRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
}

// PairResponse contains the credential. It is returned exactly once.
type PairResponse struct {
	AgentID     string    `json:"agentId"`
	Token       string    `json:"token"`
	ExpiresAt   time.Time `json:"expiresAt"`
	CompanyName string    `json:"companyName"`
	Demo        bool      `json:"demo"`
}

// RotateResponse contains the replacement credential.
type RotateResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// ErrorBody is the error format of all custom endpoints.
type ErrorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
}

var idPattern = regexp.MustCompile(`^[A-Za-z0-9-]{8,64}$`)

// ValidateEnvelope checks everything about a batch except its individual samples.
func (b *Batch) ValidateEnvelope() error {
	switch {
	case b.SchemaVersion < MinSchemaVersion || b.SchemaVersion > SchemaVersion:
		return fmt.Errorf("unsupported schemaVersion %d", b.SchemaVersion)
	case !idPattern.MatchString(b.BatchID):
		return errors.New("invalid batchId")
	case !idPattern.MatchString(b.AgentSessionID):
		return errors.New("invalid agentSessionId")
	case b.SessionOrdinal < 1:
		return errors.New("sessionOrdinal must be positive")
	case b.SentAt.IsZero():
		return errors.New("sentAt is required")
	case len(b.Samples) == 0 && !b.SessionEnded:
		return errors.New("batch contains no samples")
	case len(b.Samples) > MaxSamplesPerBatch:
		return fmt.Errorf("batch contains more than %d samples", MaxSamplesPerBatch)
	}
	return nil
}

type bound struct {
	name     string
	v        *float64
	min, max float64
}

// Validate rejects values that no healthy source produces. NaN and infinities cannot
// be expressed in JSON but are checked because the agent validates before encoding.
func (s *Sample) Validate() error {
	if s.Sequence < 1 {
		return errors.New("sequence must be positive")
	}
	if s.CapturedAt.IsZero() {
		return errors.New("capturedAt is required")
	}
	if s.Source != SourceNativeUDP && s.Source != SourceSynthetic {
		return errors.New("unknown source")
	}
	if p := s.Position; p != nil {
		for _, v := range []float64{p.X, p.Y, p.Z} {
			if !finiteWithin(v, -1e7, 1e7) {
				return errors.New("position out of range")
			}
		}
	}
	for _, b := range []bound{
		{"headingDeg", s.HeadingDeg, 0, 360},
		{"speedKmh", s.SpeedKmh, 0, 2000},
		{"rpm", s.RPM, -1000, 100000},
		{"maxRpm", s.MaxRPM, 0, 100000},
		{"throttle", s.Throttle, -1.5, 1.5},
		{"brake", s.Brake, -1.5, 1.5},
		{"fuelL", s.FuelL, 0, 1e6},
		{"fuelCapacityL", s.FuelCapacityL, 0, 1e6},
		{"energyKwh", s.EnergyKwh, 0, 1e6},
		{"fuelPercent", s.FuelPercent, 0, 101},
		{"odometerKm", s.OdometerKm, 0, 1e9},
		{"grossWeightKg", s.GrossWeightKg, 0, 1e7},
		{"cargoWeightKg", s.CargoWeightKg, 0, 1e7},
		{"trailerCargoWeightKg", s.TrailerCargoWeightKg, 0, 1e7},
		{"speedLimitKmh", s.SpeedLimitKmh, 0, 2000},
		{"destinationDistanceM", s.DestinationDistanceM, 0, 1e7},
		{"engineDamage", s.EngineDamage, 0, 1.01},
		{"coolantTempC", s.CoolantTempC, -100, 1000},
		{"steering", s.Steering, -1.5, 1.5},
		{"clutch", s.Clutch, -1.5, 1.5},
		{"accelMs2", s.AccelMs2, -10_000, 10_000},
		{"torqueNm", s.TorqueNm, -1e6, 1e6},
		{"powerKw", s.PowerKw, -1e6, 1e6},
		{"boostBar", s.BoostBar, -10, 100},
		{"fuelRateLph", s.FuelRateLph, 0, 1e6},
		{"motorPowerRatio", s.MotorPowerRatio, -1.5, 1.5},
		{"cruiseKmh", s.CruiseKmh, 0, 2000},
		{"limiterKmh", s.LimiterKmh, 0, 2000},
		{"rainStrength", s.RainStrength, 0, 1.01},
		{"airTempC", s.AirTempC, -100, 200},
		{"timeOfDayH", s.TimeOfDayH, 0, 24.01},
		{"autopilotMaxKmh", s.AutopilotMaxKmh, 0, 2000},
		{"gearRatio", s.GearRatio, -1e4, 1e4},
		{"fuelEconomyKpl", s.FuelEconomyKpl, 0, 1e6},
		{"energyCapacityKwh", s.EnergyCapacityKwh, 0, 1e6},
		{"vehicleWeightKg", s.VehicleWeightKg, 0, 1e7},
	} {
		if b.v != nil && !finiteWithin(*b.v, b.min, b.max) {
			return fmt.Errorf("%s out of range", b.name)
		}
	}
	if s.Gear != nil && (*s.Gear < -32 || *s.Gear > 64) {
		return errors.New("gear out of range")
	}
	for _, n := range []*int{s.TrailerCount, s.ForwardGears, s.ReverseGears, s.WheelCount} {
		if n != nil && (*n < 0 || *n > 255) {
			return errors.New("count out of range")
		}
	}
	if m := s.Motion; m != nil {
		for _, v := range []float64{m.ForwardMs, m.RightMs, m.UpMs, m.AccelRightMs2, m.AccelUpMs2, m.PitchDeg, m.RollDeg, m.PitchDegS, m.RollDegS, m.YawDegS} {
			if !finiteWithin(v, -1e5, 1e5) {
				return errors.New("motion out of range")
			}
		}
	}
	if v := s.VehicleRef; v != nil && (len(v.Key) > 64 || len(v.Name) > 128 || len(v.GameID) > 24) {
		return errors.New("vehicleRef too long")
	}
	if s.ProtocolVersion != nil && len(*s.ProtocolVersion) > 16 {
		return errors.New("protocolVersion too long")
	}
	for _, word := range []string{s.TurnSignal, s.Mission, s.Destination, s.Weather, s.Transmission, s.FuelType, s.AutopilotMode} {
		if !validWord(word) {
			return errors.New("unknown word")
		}
	}
	if len(s.Wheels) > MaxWheels {
		return errors.New("too many wheels")
	}
	for _, w := range s.Wheels {
		if !finiteWithin(w.ForwardM, -100, 100) || !finiteWithin(w.RightM, -100, 100) || !finiteWithin(w.TireTempC, -100, 5000) ||
			!finiteWithin(w.BrakeTempC, -100, 5000) || !finiteWithin(w.Damage, 0, 1.01) || !validWord(w.Surface) {
			return errors.New("wheel out of range")
		}
		for _, v := range []*float64{w.SpinRadS, w.SlipRatio, w.SlipDeg, w.Suspension, w.TravelM, w.LoadN} {
			if v != nil && !finiteWithin(*v, -1e8, 1e8) {
				return errors.New("wheel out of range")
			}
		}
	}
	if r := s.Race; r != nil {
		times := []float64{r.ElapsedS, r.LapS}
		for _, t := range []*float64{r.LastLapS, r.BestLapS} {
			if t != nil {
				times = append(times, *t)
			}
		}
		for _, t := range times {
			if !finiteWithin(t, 0, 1e6) {
				return errors.New("race time out of range")
			}
		}
		for _, n := range []*int{r.Position, r.Racers, r.Lap, r.Laps, r.Passed, r.Checkpoints} {
			if n != nil && (*n < 0 || *n > 65535) {
				return errors.New("race value out of range")
			}
		}
		if r.Kind == "" || !validWord(r.Kind) {
			return errors.New("unknown race kind")
		}
	}
	return nil
}

// validWord accepts short lower-case words. Newer agents may send words that this server
// does not know yet; the pages show them as they are.
func validWord(s string) bool {
	if len(s) > 24 {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && c != '_' {
			return false
		}
	}
	return true
}

func finiteWithin(v, min, max float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= min && v <= max
}

// Ptr returns a pointer to v.
func Ptr[T any](v T) *T { return &v }
