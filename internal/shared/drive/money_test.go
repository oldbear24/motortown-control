package drive

import (
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// A drive of 400 m, then standing: the cargo is unloaded and paid there.
func delivery(money func(i int) *int64) []Point {
	var pts []Point
	start := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for i := range 60 {
		p := Point{Seq: int64(i + 1), At: start.Add(time.Duration(i) * time.Second), Pos: &protocol.Position{X: 20 * float64(min(i, 20))}, SpeedKmh: protocol.Ptr(72.0), CargoKg: protocol.Ptr(8000.0), Money: money(i)}
		if i > 20 {
			p.SpeedKmh = protocol.Ptr(0.0)
		}
		if i >= 30 {
			p.CargoKg = protocol.Ptr(0.0)
		}
		pts = append(pts, p)
	}
	return pts
}

func TestPayments(t *testing.T) {
	for name, c := range map[string]struct {
		money               func(i int) *int64
		paid, earned, spent int64
	}{
		"with the cargo": {func(i int) *int64 {
			if i >= 30 {
				return protocol.Ptr(int64(6000))
			}
			return protocol.Ptr(int64(1000))
		}, 5000, 5000, 0},
		"later, after a toll": {func(i int) *int64 {
			switch {
			case i >= 45:
				return protocol.Ptr(int64(5900))
			case i >= 5:
				return protocol.Ptr(int64(900))
			}
			return protocol.Ptr(int64(1000))
		}, 5000, 5000, 100},
		"long before the stop": {func(i int) *int64 {
			if i >= 10 {
				return protocol.Ptr(int64(6000))
			}
			return protocol.Ptr(int64(1000))
		}, 0, 5000, 0},
	} {
		pts := delivery(c.money)
		h := Handlings(pts, false)
		trips := Compute(pts, false)
		if len(h) != 1 || h[0].Kg != -8000 || h[0].Paid == nil || *h[0].Paid != c.paid {
			t.Errorf("%s: %+v", name, h)
		}
		if len(trips) != 1 || *trips[0].Stats.Earned != c.earned || *trips[0].Stats.Spent != c.spent || *trips[0].BalanceChange != c.earned-c.spent {
			t.Errorf("%s: %+v", name, trips)
		}
	}
	hidden := delivery(func(int) *int64 { return nil })
	if h, trips := Handlings(hidden, false), Compute(hidden, false); h[0].Paid != nil || trips[0].Stats.Earned != nil || trips[0].BalanceChange != nil {
		t.Error("an unknown balance became a number")
	}
}
