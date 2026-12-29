package routing

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func TestPassages(t *testing.T) {
	start := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	var pts []drive.TrackPoint
	at, x := 0, 0.0
	add := func(seconds int, metres, cargo float64) {
		at, x = at+seconds, x+metres
		pts = append(pts, drive.TrackPoint{At: start.Add(time.Duration(at) * time.Second), Position: &protocol.Position{X: x},
			Metrics: json.RawMessage(fmt.Sprintf(`{"cargoWeightKg":%v,"grossWeightKg":10000}`, cargo))})
	}
	add(0, 0, 0)
	add(300, 0, 0) // waiting before the start is no part of the way
	for range 10 {
		add(5, 100, 0)
	}
	add(30, 0, 0) // a traffic light
	add(5, 100, 0)
	add(400, 0, 5000) // loading
	for range 10 {
		add(10, 100, 5000)
	}
	sum := func(load string) (p passage) {
		for _, c := range passages(pts)[Who{Load: load}] {
			p.seconds, p.metres = p.seconds+c.seconds, p.metres+c.metres
		}
		return p
	}
	if p := sum(WithoutCargo); math.Abs(p.metres-1100) > 0.01 || math.Abs(p.seconds-85) > 0.01 {
		t.Errorf("without cargo: %+v, want 1100 m in 85 s", p)
	}
	if p := sum(WithCargo); math.Abs(p.metres-1000) > 0.01 || math.Abs(p.seconds-100) > 0.01 {
		t.Errorf("with cargo: %+v, want 1000 m in 100 s", p)
	}
	for k := range passages(pts)[Who{Load: WithCargo}] {
		if k[2] != 0 {
			t.Errorf("direction %d of a way along X", k[2])
		}
	}
}

func TestTimeOfAWay(t *testing.T) {
	s := &Speeds{cells: map[cellKey][]speedRow{}, total: map[Who][2]float64{}}
	add := func(w Who, from, to, y float64, dir int, kmh float64) {
		for x := from + speedCellM/2; x < to; x += speedCellM {
			c := cellAt(x, y)
			r := speedRow{w.Driver, w.Model, w.Load, c.cx, c.cy, dir, speedCellM / (kmh / 3.6), speedCellM}
			s.cells[c] = append(s.cells[c], r)
			v := s.total[w]
			s.total[w] = [2]float64{v[0] + r.Seconds, v[1] + r.Metres}
		}
	}
	me, other := Who{"me", "Semi", WithCargo}, Who{"other", "Semi", WithCargo}
	add(me, 0, 3000, 10, 0, 72)
	add(other, 0, 6000, 10, 0, 36)
	add(other, 0, 6000, 10, 4, 108) // the way back is another thing
	seconds := func(w Who, path ...[2]float64) (float64, float64) {
		times, known := s.Along(path, w)
		if times == nil {
			return 0, 0
		}
		return times[len(times)-1], known
	}
	for name, c := range map[string]struct {
		who         Who
		path        [][2]float64
		want, known float64
	}{
		"own drives":           {me, [][2]float64{{0, 10}, {3000, 10}}, 150, 1},
		"then those of others": {me, [][2]float64{{0, 10}, {6000, 10}}, 150 + 300, 1},
		"another lane":         {me, [][2]float64{{0, -8}, {3000, -8}}, 150, 1},
		"back":                 {me, [][2]float64{{3000, 10}, {0, 10}}, 100, 1},
		"a road nobody drove":  {me, [][2]float64{{0, 9000}, {2000, 9000}}, 100, 0},
		"half known":           {me, [][2]float64{{2000, 10}, {3000, 10}, {3000, 9000}, {3000, 9000 + 20*8.99}}, 0, 0},
	} {
		got, known := seconds(c.who, c.path...)
		if c.want > 0 && (math.Abs(got-c.want) > 6 || math.Abs(known-c.known) > 0.02) {
			t.Errorf("%s: %.0f s, %.2f known; want %.0f s, %.2f", name, got, known, c.want, c.known)
		}
		if name == "half known" && (known <= 0 || known >= 0.2) {
			t.Errorf("%s: %.2f", name, known)
		}
	}
	if times, _ := (&Speeds{}).Along([][2]float64{{0, 0}, {100, 0}}, me); times != nil {
		t.Error("a time without any drive")
	}
}
