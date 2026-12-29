package drive

import (
	"testing"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func TestProblems(t *testing.T) {
	pts := scene(400, func(i int, p *Point) {
		p.LimitKmh = protocol.Ptr(80.0)
		switch {
		case i < 20 || i > 380: // the way out of and into a place
			p.SpeedKmh = protocol.Ptr(10.0)
		case i < 100:
			p.SpeedKmh = protocol.Ptr(76.0)
		case i < 110:
			p.SpeedKmh = protocol.Ptr(96.0)
		case i < 111:
			p.SpeedKmh = protocol.Ptr(70.0) // 7 m/s²
		case i < 141:
			p.SpeedKmh = protocol.Ptr(0.0) // a traffic light
		case i >= 200 && i < 260:
			p.SpeedKmh = protocol.Ptr(0.0) // unloading
		default:
			p.SpeedKmh = protocol.Ptr(76.0)
		}
		p.CargoKg = protocol.Ptr(5000.0)
		if i > 230 {
			p.CargoKg = protocol.Ptr(0.0)
		}
		if i >= 300 && i < 310 {
			p.CoolantC = protocol.Ptr(104.0)
		}
		if i == 320 {
			p.LateralMs2 = protocol.Ptr(-5.0)
		}
	})
	sum := func(kind string, list []Problem) (amount float64) {
		for _, p := range list {
			if p.Kind == kind {
				amount += p.Amount
			}
		}
		return amount
	}
	got := Problems(pts)
	for kind, want := range map[string]float64{Speeding: 10, Hot: 10, SharpTurn: 1, Slow: 30} {
		if v := sum(kind, got); v != want {
			t.Errorf("%s: %v, want %v", kind, v, want)
		}
	}
	if v := sum(HardBrake, got); v < 1 || v > 4 {
		t.Errorf("hard braking: %v", v)
	}
	for _, p := range got {
		if p.X < float64(p.CX)*problemCellM || p.X > float64(p.CX+1)*problemCellM {
			t.Errorf("outside of its area: %+v", p)
		}
	}
	for i := range pts {
		pts[i].Pos = nil
	}
	if got := Problems(pts); len(got) != 0 {
		t.Errorf("a hidden position has places: %+v", got)
	}
}
