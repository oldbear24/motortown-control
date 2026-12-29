// Package drive derives trips, tracks and roads from samples. The server and the Windows
// app use the same calculation, so a drive has the same result on both.
package drive

import (
	"encoding/json"
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// Point is the part of a sample that trip calculation needs. nil means unknown.
type Point struct {
	Seq        int64
	At         time.Time
	Pos        *protocol.Position
	SpeedKmh   *float64
	FuelL      *float64
	EnergyKwh  *float64
	OdometerKm *float64
	Money      *int64
	CoolantC   *float64
	PowerKw    *float64
	Damage     *float64 // of the engine
	LimitKmh   *float64
	LateralMs2 *float64 // to the right
	CargoKg    *float64 // of the vehicle and its trailers
	Trailers   int
	Overheated bool
	Ignition   bool
	AI         bool // the autopilot drives
	Paused     bool
	Wheels     []Wheel
	Race       *protocol.Race

	// Via is filled in by Downsample.
	Via [][2]float64
	// Data is the complete sample. It is kept as text because only few points become part
	// of a track.
	Data []byte
}

// Wheel is what is followed over a trip.
type Wheel struct {
	ForwardM   float64 `json:"f"`
	RightM     float64 `json:"r"`
	TireTempC  float64 `json:"tire"`
	BrakeTempC float64 `json:"brake"`
	Damage     float64 `json:"damage"`
}

// Decode reads a stored sample. Decoding only the values that the calculation needs keeps
// long drives cheap, because an open trip is calculated again and again.
func Decode(seq int64, at time.Time, data []byte) (Point, error) {
	var s struct {
		Position       *protocol.Position `json:"position"`
		SpeedKmh       *float64           `json:"speedKmh"`
		FuelL          *float64           `json:"fuelL"`
		EnergyKwh      *float64           `json:"energyKwh"`
		OdometerKm     *float64           `json:"odometerKm"`
		MoneyBalance   *int64             `json:"moneyBalance"`
		CoolantTempC   *float64           `json:"coolantTempC"`
		PowerKw        *float64           `json:"powerKw"`
		EngineDamage   *float64           `json:"engineDamage"`
		SpeedLimitKmh  *float64           `json:"speedLimitKmh"`
		CargoWeightKg  *float64           `json:"cargoWeightKg"`
		TrailerCargoKg *float64           `json:"trailerCargoWeightKg"`
		TrailerCount   int                `json:"trailerCount"`
		Motion         *struct {
			AccelRight float64 `json:"accelRight"`
		} `json:"motion"`
		Ignition         bool           `json:"ignition"`
		AIDriving        bool           `json:"aiDriving"`
		EngineOverheated bool           `json:"engineOverheated"`
		Paused           bool           `json:"paused"`
		Wheels           []Wheel        `json:"wheels"`
		Race             *protocol.Race `json:"race"`
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Point{}, err
	}
	p := Point{Seq: seq, At: at, Pos: s.Position, SpeedKmh: s.SpeedKmh, FuelL: s.FuelL, EnergyKwh: s.EnergyKwh, OdometerKm: s.OdometerKm,
		Money: s.MoneyBalance, CoolantC: s.CoolantTempC, PowerKw: s.PowerKw, Damage: s.EngineDamage, Overheated: s.EngineOverheated,
		Paused: s.Paused, Wheels: s.Wheels, Data: data, LimitKmh: s.SpeedLimitKmh, Trailers: s.TrailerCount, Ignition: s.Ignition, AI: s.AIDriving, Race: s.Race}
	if s.Motion != nil {
		p.LateralMs2 = &s.Motion.AccelRight
	}
	if s.CargoWeightKg != nil {
		total := *s.CargoWeightKg
		if s.TrailerCargoKg != nil {
			total += *s.TrailerCargoKg
		}
		p.CargoKg = &total
	}
	return p, nil
}

// Rules of the calculation. They are constants so that a trip can be reproduced.
const (
	maxGap       = 2 * time.Minute  // a longer hole ends the trip
	idleSplit    = 10 * time.Minute // standing longer than this ends the trip
	gapNotice    = 5 * time.Second  // holes above this are reported in the quality data
	movingKmh    = 2.0
	minDistanceM = 100.0
	minCoverage  = 0.9 // share of driving time a distance method must cover
	maxFuelLps   = 3.0 // faster drops are not consumption (sale, vehicle reset); a real semi reached 0.49
)

// Quality describes how trustworthy a trip is.
type Quality struct {
	PositionCoverage float64 `json:"positionCoverage"`
	OdometerCoverage float64 `json:"odometerCoverage"`
	SpeedCoverage    float64 `json:"speedCoverage"`
	GapSeconds       float64 `json:"gapSeconds"`
	PositionJumps    int     `json:"positionJumps"`
	Refuels          int     `json:"refuels"`
	FuelAnomalies    int     `json:"fuelAnomalies"`
}

// Trip is one calculated trip. Nil values are unknown, never zero.
type Trip struct {
	First, Last    int // indexes into the input
	Active         bool
	DurationS      float64
	MovingS        float64
	PausedS        float64
	DistanceM      *float64
	DistanceMethod string
	OdometerM      *float64
	MaxSpeedKmh    *float64
	AvgMovingKmh   *float64
	FuelUsedL      *float64
	EnergyUsedKwh  *float64
	BalanceChange  *int64
	Quality        Quality
	Condition      *Condition
	Stats          *Stats
}

// Distance is the straight distance in metres.
func Distance(a, b *protocol.Position) float64 {
	return math.Sqrt((a.X-b.X)*(a.X-b.X) + (a.Y-b.Y)*(a.Y-b.Y) + (a.Z-b.Z)*(a.Z-b.Z))
}

// PlausibleM is the furthest a vehicle can have moved in dt. It allows for speed changes
// between samples, and rejects teleports, respawns and map transitions.
func PlausibleM(a, b *Point, dt float64) float64 {
	if a.SpeedKmh == nil || b.SpeedKmh == nil {
		return 140 * dt // about 500 km/h
	}
	return (units.KmhToMs(math.Max(*a.SpeedKmh, *b.SpeedKmh))*1.5 + 15) * dt
}

func moving(pts []Point, i int) bool {
	p := &pts[i]
	if p.Paused {
		return false
	}
	if p.SpeedKmh != nil {
		return *p.SpeedKmh >= movingKmh
	}
	if i == 0 || p.Pos == nil || pts[i-1].Pos == nil {
		return false
	}
	dt := p.At.Sub(pts[i-1].At).Seconds()
	d := Distance(p.Pos, pts[i-1].Pos)
	return dt > 0 && d/dt >= units.KmhToMs(movingKmh) && d <= PlausibleM(&pts[i-1], p, dt)
}

// Compute splits ordered points of one session into trips. sessionOpen tells whether more
// data may follow. The result depends only on the input.
func Compute(pts []Point, sessionOpen bool) []Trip {
	type span struct{ first, last int }
	var spans []span
	cur := -1 // index in spans of the open span, or -1
	idle := 0.0
	for i := range pts {
		if i > 0 {
			dt := pts[i].At.Sub(pts[i-1].At)
			switch {
			case dt > maxGap:
				cur, idle = -1, 0
			case !pts[i].Paused:
				idle += math.Max(0, dt.Seconds())
			}
			if cur >= 0 && idle > idleSplit.Seconds() && !moving(pts, i) {
				cur = -1
			}
		}
		if !moving(pts, i) {
			continue
		}
		if cur < 0 {
			first := i
			if i > 0 && pts[i].At.Sub(pts[i-1].At) <= gapNotice {
				first = i - 1
			}
			spans = append(spans, span{first, i})
			cur = len(spans) - 1
		}
		spans[cur].last = i
		idle = 0
	}
	var out []Trip
	for n, sp := range spans {
		t := Measure(pts[sp.first : sp.last+1])
		t.First, t.Last = sp.first, sp.last
		t.Active = sessionOpen && n == cur
		end := len(pts)
		if n+1 < len(spans) {
			end = spans[n+1].first + 1
		}
		t.settle(pts[sp.last:end])
		if t.DistanceM != nil && *t.DistanceM >= minDistanceM {
			out = append(out, t)
		}
	}
	return out
}

// settle adds what changed the balance after the last movement: a delivery is paid while
// the vehicle stands.
func (t *Trip) settle(rest []Point) {
	for i := 1; i < len(rest) && rest[i].At.Sub(rest[i-1].At) <= maxGap; i++ {
		a, b := rest[i-1].Money, rest[i].Money
		if a == nil || b == nil || *a == *b || t.BalanceChange == nil || t.Stats == nil || t.Stats.Earned == nil {
			continue
		}
		*t.BalanceChange += *b - *a
		*t.Stats.Earned += max(0, *b-*a)
		*t.Stats.Spent += max(0, *a-*b)
	}
}

// Measure calculates one trip from its points.
func Measure(pts []Point) Trip {
	var t Trip
	t.DurationS = pts[len(pts)-1].At.Sub(pts[0].At).Seconds()
	var posM, odoM, speedM, posT, odoT, speedT, active, fuel, energy float64
	var fuelKnown, energyKnown bool
	for i := range pts {
		b := &pts[i]
		if b.SpeedKmh != nil && !b.Paused && (t.MaxSpeedKmh == nil || *b.SpeedKmh > *t.MaxSpeedKmh) {
			t.MaxSpeedKmh = protocol.Ptr(*b.SpeedKmh)
		}
		if i == 0 {
			continue
		}
		a := &pts[i-1]
		dt := b.At.Sub(a.At).Seconds()
		if dt <= 0 {
			continue
		}
		if dt > gapNotice.Seconds() {
			t.Quality.GapSeconds += dt
		}
		if a.FuelL != nil && b.FuelL != nil {
			fuelKnown = true
			fuel += consumption(*a.FuelL, *b.FuelL, dt, &t.Quality)
		}
		if a.EnergyKwh != nil && b.EnergyKwh != nil {
			energyKnown = true
			energy += consumption(*a.EnergyKwh, *b.EnergyKwh, dt, &t.Quality)
		}
		if a.Paused || b.Paused {
			t.PausedS += dt
			continue
		}
		active += dt
		if moving(pts, i) {
			t.MovingS += dt
		}
		limit := PlausibleM(a, b, dt)
		if a.Pos != nil && b.Pos != nil {
			posT += dt
			if d := Distance(a.Pos, b.Pos); d <= limit {
				posM += d
			} else {
				t.Quality.PositionJumps++
			}
		}
		if a.OdometerKm != nil && b.OdometerKm != nil {
			odoT += dt
			if d := (*b.OdometerKm - *a.OdometerKm) * 1000; d >= 0 && d <= limit {
				odoM += d
			}
		}
		if a.SpeedKmh != nil && b.SpeedKmh != nil {
			speedT += dt
			speedM += units.KmhToMs((*a.SpeedKmh+*b.SpeedKmh)/2) * dt
		}
	}
	if active > 0 {
		t.Quality.PositionCoverage = units.Round(posT/active, 3)
		t.Quality.OdometerCoverage = units.Round(odoT/active, 3)
		t.Quality.SpeedCoverage = units.Round(speedT/active, 3)
		switch {
		case posT/active >= minCoverage:
			t.DistanceM, t.DistanceMethod = protocol.Ptr(units.Round(posM, 1)), "position"
		case odoT/active >= minCoverage:
			t.DistanceM, t.DistanceMethod = protocol.Ptr(units.Round(odoM, 1)), "odometer"
		case speedT/active >= minCoverage:
			t.DistanceM, t.DistanceMethod = protocol.Ptr(units.Round(speedM, 1)), "speed_estimate"
		}
		if odoT/active >= minCoverage {
			t.OdometerM = protocol.Ptr(units.Round(odoM, 1))
		}
	}
	if t.DistanceM != nil && t.MovingS > 0 {
		t.AvgMovingKmh = protocol.Ptr(units.Round(*t.DistanceM/t.MovingS*3.6, 1))
	}
	if fuelKnown {
		t.FuelUsedL = protocol.Ptr(units.Round(fuel, 3))
	}
	if energyKnown {
		t.EnergyUsedKwh = protocol.Ptr(units.Round(energy, 3))
	}
	if a, b := pts[0].Money, pts[len(pts)-1].Money; a != nil && b != nil {
		t.BalanceChange = protocol.Ptr(*b - *a)
	}
	t.Condition, t.Stats = condition(pts), StatsOf(pts)
	return t
}

// consumption returns the used amount between two readings. A rising level is a refuel,
// never negative consumption. An implausibly fast drop is reported, not counted.
func consumption(before, after, dt float64, q *Quality) float64 {
	d := before - after
	switch {
	case d < -0.01:
		q.Refuels++
		return 0
	case d <= 0:
		return 0
	case d > maxFuelLps*dt+0.5:
		q.FuelAnomalies++
		return 0
	}
	return d
}
