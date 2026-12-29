package drive

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// Limits of the driving style. They are the same for every vehicle, so drivers can be compared.
const (
	hardMs2      = 4.0 // about 0.4 g
	eventPause   = 3 * time.Second
	speedingKmh  = 5.0 // tolerance above the limit
	stoppingMaxM = 155 // from 100 km/h; a longer way is rolling out, not braking
)

// Stats says how a trip was driven. The style counts only what the player drove, not the
// autopilot. Nil means that the game did not provide what is needed.
type Stats struct {
	HardBrakes int      `json:"hardBrakes"`
	SharpTurns *int     `json:"sharpTurns"`
	SpeedingS  float64  `json:"speedingS"`
	LimitS     float64  `json:"limitS"` // time on roads with a known limit
	IdleS      float64  `json:"idleS"`  // standing with a running engine
	AutopilotS float64  `json:"autopilotS"`
	StyleM     float64  `json:"styleM"` // distance the player drove
	TonneKm    *float64 `json:"tonneKm"`
	ZeroTo100S *float64 `json:"zeroTo100S"`
	Brake100M  *float64 `json:"brake100M"`
	// Earned and Spent add up the steps of the balance. The game does not say what for.
	Earned *int64 `json:"earned"`
	Spent  *int64 `json:"spent"`
}

// StatsOf calculates the values of one trip.
func StatsOf(pts []Point) *Stats {
	if len(pts) < 2 {
		return nil
	}
	var s Stats
	var lastBrake, lastTurn time.Time
	var standing, above100 time.Time // the last moment of standing, and of 100 km/h
	brakingM, rolling := 0.0, false
	turns, turnsKnown, tonneKm, cargoKnown := 0, false, 0.0, false
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		if a.Money != nil && b.Money != nil {
			if s.Earned == nil {
				s.Earned, s.Spent = new(int64), new(int64)
			}
			*s.Earned += max(0, *b.Money-*a.Money)
			*s.Spent += max(0, *a.Money-*b.Money)
		}
		dt := b.At.Sub(a.At).Seconds()
		if dt <= 0 || dt > gapNotice.Seconds() || a.Paused || b.Paused || a.SpeedKmh == nil || b.SpeedKmh == nil {
			standing, above100, rolling = time.Time{}, time.Time{}, false
			continue
		}
		va, vb := *a.SpeedKmh, *b.SpeedKmh
		way := units.KmhToMs((va+vb)/2) * dt
		if b.AI {
			s.AutopilotS += dt
		} else {
			s.StyleM += way
			if (va-vb)/3.6/dt >= hardMs2 {
				if b.At.Sub(lastBrake) > eventPause {
					s.HardBrakes++
				}
				lastBrake = b.At
			}
			if b.LateralMs2 != nil {
				turnsKnown = true
				if math.Abs(*b.LateralMs2) >= hardMs2 {
					if b.At.Sub(lastTurn) > eventPause {
						turns++
					}
					lastTurn = b.At
				}
			}
			if b.LimitKmh != nil {
				s.LimitS += dt
				if vb > *b.LimitKmh+speedingKmh {
					s.SpeedingS += dt
				}
			}
		}
		if va < movingKmh && vb < movingKmh && b.Ignition {
			s.IdleS += dt
		}
		if b.CargoKg != nil {
			cargoKnown = true
			tonneKm += *b.CargoKg / 1000 * way / 1000
		}

		// The crossing of a speed lies between two samples and is interpolated.
		cross := func(v float64) time.Time {
			return a.At.Add(time.Duration((v - va) / (vb - va) * dt * float64(time.Second)))
		}
		if vb < movingKmh {
			standing = b.At
		}
		if va < 100 && vb >= 100 && !standing.IsZero() {
			t := units.Round(cross(100).Sub(standing).Seconds(), 1)
			if s.ZeroTo100S == nil || t < *s.ZeroTo100S {
				s.ZeroTo100S = &t
			}
			standing = time.Time{}
		}
		switch {
		case va >= 100 && vb < 100:
			above100, rolling = cross(100), true
			brakingM = units.KmhToMs((100+vb)/2) * b.At.Sub(above100).Seconds()
		case rolling && vb >= va:
			rolling = vb < movingKmh && va < movingKmh
		case rolling:
			brakingM += way
			if vb < movingKmh {
				if m := units.Round(brakingM, 0); m <= stoppingMaxM && (s.Brake100M == nil || m < *s.Brake100M) {
					s.Brake100M = &m
				}
				rolling = false
			}
		}
	}
	if turnsKnown {
		s.SharpTurns = &turns
	}
	if cargoKnown {
		s.TonneKm = protocol.Ptr(units.Round(tonneKm, 2))
	}
	s.SpeedingS, s.LimitS, s.IdleS, s.AutopilotS, s.StyleM = units.Round(s.SpeedingS, 0), units.Round(s.LimitS, 0), units.Round(s.IdleS, 0), units.Round(s.AutopilotS, 0), units.Round(s.StyleM, 0)
	return &s
}
