package drive

import (
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// scene is a list of seconds that a test fills in.
func scene(n int, set func(i int, p *Point)) []Point {
	pts := make([]Point, n)
	x := 0.0
	for i := range pts {
		p := &pts[i]
		*p = Point{Seq: int64(i + 1), At: t0.Add(time.Duration(i) * time.Second), SpeedKmh: protocol.Ptr(0.0), Money: protocol.Ptr(int64(10_000)), FuelL: protocol.Ptr(50.0),
			CargoKg: protocol.Ptr(0.0), Wheels: []Wheel{{Damage: 0.5}, {Damage: 0.4}}}
		set(i, p)
		x += *p.SpeedKmh / 3.6
		p.Pos = &protocol.Position{X: x}
	}
	return pts
}

func TestLedgerExplainsTheBalance(t *testing.T) {
	money := func(p *Point, change int64) { *p.Money += change }
	pts := scene(400, func(i int, p *Point) {
		if (i > 50 && i < 100) || (i > 200 && i < 250) || (i > 300 && i < 320) {
			p.SpeedKmh = protocol.Ptr(83.0)
		}
		if i >= 70 {
			money(p, -104) // a toll
		}
		if i >= 110 { // 60 litres within 30 seconds, paid when the pump stops
			*p.FuelL += min(60, 2*float64(i-109))
		}
		if i >= 142 {
			money(p, -900)
		}
		if i >= 190 { // new tyres
			p.Wheels = []Wheel{{}, {}}
			money(p, -300)
		}
		p.CargoKg = protocol.Ptr(5000.0)
		if i >= 270 {
			p.CargoKg = protocol.Ptr(0.0)
			money(p, 4000)
		}
		if i >= 290 {
			money(p, 500) // the second part of the payment, long after the weight changed
		}
		if i >= 350 {
			money(p, -7000) // nothing of the vehicle changed
		}
		if i >= 390 {
			money(p, 55)
		}
	})
	got := Ledger(pts, true)
	want := []Entry{{Kind: OnTheRoad, Amount: 104, Seq: 71}, {Kind: Fuel, Amount: 900, Seq: 143, FuelL: protocol.Ptr(60.0)}, {Kind: Repair, Amount: 300, Seq: 191},
		{Kind: Delivery, Amount: 4500, Seq: 271}, {Kind: OtherCost, Amount: 7000, Seq: 351, Open: true}, {Kind: OtherIncome, Amount: 55, Seq: 391, Open: true}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	sum := int64(0)
	for i, w := range want {
		g := got[i]
		if g.Kind != w.Kind || g.Amount != w.Amount || g.Seq != w.Seq || g.Open != w.Open || (g.FuelL == nil) != (w.FuelL == nil) || (w.FuelL != nil && *g.FuelL != *w.FuelL) || g.EnergyKwh != nil {
			t.Errorf("entry %d: %+v, want %+v", i, g, w)
		}
		if Income(g.Kind) {
			sum += g.Amount
		} else {
			sum -= g.Amount
		}
	}
	if change := *pts[399].Money - *pts[0].Money; sum != change {
		t.Errorf("the ledger adds up to %d, the balance changed by %d", sum, change)
	}
	for i := range pts {
		pts[i].Money = nil
	}
	if got := Ledger(pts, true); len(got) != 0 {
		t.Fatalf("a hidden balance has entries: %+v", got)
	}
}

func TestLedgerAfterWalking(t *testing.T) {
	last := scene(1, func(int, *Point) {})[0]
	pts := scene(5, func(_ int, p *Point) {
		p.Seq, p.At = p.Seq+10, p.At.Add(5*time.Minute)
		*p.Money -= 700
		*p.FuelL += 40
	})
	got := Ledger(Rejoin(&last, pts), true)
	if len(got) != 1 || got[0].Kind != Fuel || got[0].Amount != 700 || *got[0].FuelL != 40 || got[0].Seq != 11 {
		t.Fatalf("%+v", got)
	}
	far := last
	far.Pos = &protocol.Position{X: 500}
	late := last
	late.At = last.At.Add(-time.Hour)
	for name, before := range map[string]*Point{"another place": &far, "an hour ago": &late, "nothing": nil} {
		if got := Ledger(Rejoin(before, pts), true); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
