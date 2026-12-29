package drive

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// Kinds of problems that are shown on the map.
const (
	HardBrake = "brake"
	SharpTurn = "turn"
	Speeding  = "speeding" // seconds above the limit
	Hot       = "hot"      // seconds with hot coolant
	Slow      = "slow"     // seconds lost against the speed limit
)

// ProblemKinds lists them all.
var ProblemKinds = []string{HardBrake, SharpTurn, Speeding, Hot, Slow}

const (
	problemCellM = 50.0
	hotC         = 100.0 // the same limit as the warning
	slowShare    = 0.5   // of the limit; above it, nobody is held up
	waitingMax   = 2 * time.Minute
	underWayKmh  = 20.0
)

// Problem is what happened in one small area during a trip.
type Problem struct {
	Kind   string
	CX, CY int
	X, Y   float64 // the middle of what happened there
	N      int     // how often, or how many moments
	Amount float64 // events, or seconds
	At     time.Time
}

// Problems finds the places of a trip where the driver had to brake hard, got hot, drove too
// fast or lost time. Moments without a position are left out.
func Problems(pts []Point) []Problem {
	type key struct {
		kind   string
		cx, cy int
	}
	var out []Problem
	index := map[key]int{}
	add := func(kind string, p *Point, amount float64) {
		if p.Pos == nil {
			return
		}
		k := key{kind, int(math.Floor(p.Pos.X / problemCellM)), int(math.Floor(p.Pos.Y / problemCellM))}
		i, ok := index[k]
		if !ok {
			i = len(out)
			index[k] = i
			out = append(out, Problem{Kind: kind, CX: k.cx, CY: k.cy, At: p.At})
		}
		o := &out[i]
		o.X, o.Y = (o.X*float64(o.N)+p.Pos.X)/float64(o.N+1), (o.Y*float64(o.N)+p.Pos.Y)/float64(o.N+1)
		o.N++
		o.Amount += amount
	}
	waits := waiting(pts)
	var lastBrake, lastTurn time.Time
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		dt := b.At.Sub(a.At).Seconds()
		if dt <= 0 || dt > gapNotice.Seconds() || a.Paused || b.Paused || a.SpeedKmh == nil || b.SpeedKmh == nil {
			continue
		}
		va, vb := *a.SpeedKmh, *b.SpeedKmh
		if !b.AI {
			if (va-vb)/3.6/dt >= hardMs2 {
				if b.At.Sub(lastBrake) > eventPause {
					add(HardBrake, b, 1)
				}
				lastBrake = b.At
			}
			if b.LateralMs2 != nil && math.Abs(*b.LateralMs2) >= hardMs2 {
				if b.At.Sub(lastTurn) > eventPause {
					add(SharpTurn, b, 1)
				}
				lastTurn = b.At
			}
			if b.LimitKmh != nil && vb > *b.LimitKmh+speedingKmh {
				add(Speeding, b, dt)
			}
		}
		if b.Overheated || (b.CoolantC != nil && *b.CoolantC >= hotC) {
			add(Hot, b, dt)
		}
		if b.LimitKmh != nil && *b.LimitKmh > 0 && vb < *b.LimitKmh*slowShare && !waits[i] {
			add(Slow, b, dt*(1 - vb / *b.LimitKmh))
		}
	}
	for i := range out {
		out[i].X, out[i].Y, out[i].Amount = units.Round(out[i].X, 1), units.Round(out[i].Y, 1), units.Round(out[i].Amount, 1)
	}
	return out
}

// waiting marks the points at which slow driving is no lost time: the way out of and into a
// place, long stops, and stops where cargo or fuel changed.
func waiting(pts []Point) []bool {
	out := make([]bool, len(pts))
	slow := func(p *Point) bool { return p.SpeedKmh == nil || *p.SpeedKmh < underWayKmh }
	for i := 0; i < len(pts); {
		if !slow(&pts[i]) {
			i++
			continue
		}
		end, busy := i, false
		var stood time.Duration
		for ; end < len(pts) && slow(&pts[end]); end++ {
			if end == i {
				continue
			}
			a, b := &pts[end-1], &pts[end]
			if standing(b) {
				stood += b.At.Sub(a.At)
			}
			busy = busy || b.At.Sub(a.At) > gapNotice || a.Trailers != b.Trailers ||
				(a.CargoKg != nil && b.CargoKg != nil && math.Abs(*a.CargoKg-*b.CargoKg) >= 0.5) ||
				(a.FuelL != nil && b.FuelL != nil && *b.FuelL-*a.FuelL >= fuelStep) ||
				(a.EnergyKwh != nil && b.EnergyKwh != nil && standing(b) && *b.EnergyKwh-*a.EnergyKwh >= fuelStep)
		}
		if busy || i == 0 || end == len(pts) || stood > waitingMax {
			for k := i; k < end; k++ {
				out[k] = true
			}
		}
		i = end
	}
	return out
}
