package drive

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// Kinds of a change of the balance. The game does not say what a change is for, so the kind
// follows from what happened to the vehicle at the same time.
const (
	Delivery    = "delivery" // while cargo was unloaded
	OtherIncome = "income"   // fares, missions and everything else that is not a delivery
	Fuel        = "fuel"     // while the level rose; also electricity
	OnTheRoad   = "road"     // while driving: tolls and fines
	Repair      = "repair"   // while damage or wear went down
	OtherCost   = "other"    // unknown, for example parts, a vehicle or a house
)

const (
	causeWithin   = 30 * time.Second // a cost belongs to a cause that is not further away
	fuelStep      = 0.02             // litres or kWh; smaller steps are noise
	repairStep    = 0.0005
	nextStopKmh   = 20.0
	roadCostKmh   = 5.0
	walkedAwayMax = 15 * time.Minute
)

// Entry is a change of the balance at one stop, or on the road between two stops.
type Entry struct {
	Seq    int64
	At     time.Time
	Kind   string
	Amount int64 // always positive; the kind says whether it is income
	// FuelL and EnergyKwh are how much was filled up. They are set with Fuel only.
	FuelL, EnergyKwh *float64
	Pos              *protocol.Position
	Open             bool // the vehicle has not left yet, so the entry may still grow
}

// Income reports whether a kind is money that came in.
func Income(kind string) bool { return kind == Delivery || kind == OtherIncome }

// Rejoin returns the points with the last one before them, when the driver only left the
// vehicle for a short time, for example to fill it up. Otherwise nothing is known about the
// time in between, and money may have been spent anywhere.
func Rejoin(last *Point, pts []Point) []Point {
	if last == nil || len(pts) == 0 || last.Pos == nil || pts[0].Pos == nil {
		return pts
	}
	if dt := pts[0].At.Sub(last.At); dt < 0 || dt > walkedAwayMax || Distance(last.Pos, pts[0].Pos) > handlingStayM {
		return pts
	}
	return append([]Point{*last}, pts...)
}

// Ledger lists the changes of the balance and what they were probably for.
func Ledger(pts []Point, sessionOpen bool) []Entry {
	type step struct {
		at                     time.Time
		stop                   int
		fuel, energy           float64
		filled, repaired, less bool // less cargo
	}
	steps := make([]step, len(pts))
	stop := 0
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		if b.SpeedKmh != nil && *b.SpeedKmh >= nextStopKmh {
			stop++
		}
		s := step{at: b.At, stop: stop}
		if a.FuelL != nil && b.FuelL != nil && *b.FuelL-*a.FuelL >= fuelStep {
			s.filled, s.fuel = true, *b.FuelL-*a.FuelL
		}
		if a.EnergyKwh != nil && b.EnergyKwh != nil && *b.EnergyKwh-*a.EnergyKwh >= fuelStep && standing(b) { // braking charges too
			s.filled, s.energy = true, *b.EnergyKwh-*a.EnergyKwh
		}
		s.repaired = repaired(a, b)
		s.less = a.CargoKg != nil && b.CargoKg != nil && a.Trailers == b.Trailers && *a.CargoKg-*b.CargoKg >= 0.5
		steps[i] = s
	}
	// near returns how far the closest step of the same stop with a property is away.
	near := func(i int, before, after time.Duration, has func(*step) bool) (time.Duration, bool) {
		best, found := time.Duration(math.MaxInt64), false
		for _, dir := range []int{-1, 1} {
			for j := i; j > 0 && j < len(steps) && steps[j].stop == steps[i].stop; j += dir {
				d := steps[j].at.Sub(steps[i].at)
				if d < -before || d > after {
					break
				}
				if has(&steps[j]) {
					best, found = min(best, d.Abs()), true
					break
				}
			}
		}
		return best, found
	}
	kind := func(i int, d int64) string {
		if d > 0 {
			// The payment may come a moment before the weight changes, or any time after it.
			if _, ok := near(i, math.MaxInt64, paidBefore, func(s *step) bool { return s.less }); ok {
				return Delivery
			}
			return OtherIncome
		}
		if v := pts[i].SpeedKmh; v != nil && *v >= roadCostKmh {
			return OnTheRoad
		}
		fuel, filled := near(i, causeWithin, causeWithin, func(s *step) bool { return s.filled })
		repair, fixed := near(i, causeWithin, causeWithin, func(s *step) bool { return s.repaired })
		switch {
		case filled && (!fixed || fuel <= repair):
			return Fuel
		case fixed:
			return Repair
		}
		return OtherCost
	}
	type key struct {
		stop int
		kind string
	}
	var out []Entry
	index := map[key]int{}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1].Money, pts[i].Money
		if a == nil || b == nil || *a == *b {
			continue
		}
		k := key{steps[i].stop, kind(i, *b-*a)}
		n, ok := index[k]
		if !ok {
			n = len(out)
			index[k] = n
			out = append(out, Entry{Seq: pts[i].Seq, At: pts[i].At, Kind: k.kind, Pos: pts[i].Pos, Open: sessionOpen && k.stop == stop})
		}
		out[n].Amount += int64(math.Abs(float64(*b - *a)))
	}
	for k, n := range index {
		if k.kind != Fuel {
			continue
		}
		var fuel, energy float64
		for i := range steps {
			if steps[i].stop == k.stop {
				fuel, energy = fuel+steps[i].fuel, energy+steps[i].energy
			}
		}
		if fuel > 0 {
			out[n].FuelL = protocol.Ptr(units.Round(fuel, 2))
		}
		if energy > 0 {
			out[n].EnergyKwh = protocol.Ptr(units.Round(energy, 2))
		}
	}
	return out
}

func standing(p *Point) bool { return p.SpeedKmh == nil || *p.SpeedKmh < movingKmh }

// repaired reports whether a part of the vehicle got better. Nothing repairs itself.
func repaired(a, b *Point) bool {
	if a.Damage != nil && b.Damage != nil && *a.Damage-*b.Damage >= repairStep {
		return true
	}
	if len(a.Wheels) != len(b.Wheels) {
		return false
	}
	for i := range a.Wheels {
		if a.Wheels[i].Damage-b.Wheels[i].Damage >= repairStep {
			return true
		}
	}
	return false
}
