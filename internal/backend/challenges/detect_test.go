package challenges

import (
	"math"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

var t0 = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

// route samples a way once a second at a constant speed in m/s.
func route(ms float64, way ...XY) []drive.Point {
	var pts []drive.Point
	left := 0.0
	for i := 1; i < len(way); i++ {
		a, b := way[i-1], way[i]
		l := math.Hypot(b.X-a.X, b.Y-a.Y)
		for ; left <= l; left += ms {
			n := len(pts)
			pts = append(pts, drive.Point{Seq: int64(n + 1), At: t0.Add(time.Duration(n) * time.Second), SpeedKmh: protocol.Ptr(ms * 3.6),
				Pos: &protocol.Position{X: a.X + (b.X-a.X)*left/l, Y: a.Y + (b.Y-a.Y)*left/l}})
		}
		left -= l
	}
	return pts
}

func TestRuns(t *testing.T) {
	straight := Course{Start: XY{100, 0}, End: XY{1100, 0}, RadiusM: 25}
	for _, ms := range []float64{17, 30, 80} { // the last one jumps over the circles
		got := Runs(route(ms, XY{0, 0}, XY{1500, 0}), straight)
		if want := 950 / ms; len(got) != 1 || math.Abs(got[0].Seconds-want) > 0.02 || got[0].LengthM != 950 {
			t.Fatalf("%.0f m/s: %+v, want %.2f s", ms, got, want)
		}
	}
	if got := Runs(route(20, XY{1500, 0}, XY{0, 0}), straight); len(got) != 0 {
		t.Fatalf("the wrong direction counted: %+v", got)
	}
	// Coming back to the start begins again.
	if got := Runs(route(20, XY{0, 0}, XY{400, 0}, XY{0, 0}, XY{1500, 0}), straight); len(got) != 1 || math.Abs(got[0].Seconds-47.5) > 0.02 {
		t.Fatalf("%+v", got)
	}
	two := Runs(route(20, XY{0, 0}, XY{1500, 0}, XY{1500, 500}, XY{0, 500}, XY{0, 0}, XY{1500, 0}), straight)
	if len(two) != 2 || two[0].Seq == two[1].Seq {
		t.Fatalf("%+v", two)
	}

	via := straight
	via.Via = &XY{600, 400}
	if got := Runs(route(20, XY{0, 0}, XY{1500, 0}), via); len(got) != 0 {
		t.Fatalf("a shortcut counted: %+v", got)
	}
	if got := Runs(route(20, XY{0, 0}, XY{200, 0}, XY{600, 400}, XY{1000, 0}, XY{1500, 0}), via); len(got) != 1 {
		t.Fatalf("%+v", got)
	}

	lap := Course{Start: XY{0, 0}, End: XY{0, 0}, Via: &XY{500, 500}, RadiusM: 25}
	square := []XY{{-100, 0}, {500, 0}, {500, 500}, {0, 500}, {0, 0}, {500, 0}, {500, 500}, {0, 500}, {0, -100}}
	if got := Runs(route(20, square...), lap); !lap.Lap() || len(got) != 2 || got[1].At.Sub(got[0].At) < 90*time.Second {
		t.Fatalf("%+v", got)
	}

	for name, spoil := range map[string]func(p []drive.Point) []drive.Point{
		"autopilot": func(p []drive.Point) []drive.Point { p[20].AI = true; return p },
		"pause":     func(p []drive.Point) []drive.Point { p[20].Paused = true; return p },
		"hidden":    func(p []drive.Point) []drive.Point { p[20].Pos = nil; return p },
		"hole":      func(p []drive.Point) []drive.Point { return append(p[:20:20], p[27:]...) },
		"respawn": func(p []drive.Point) []drive.Point {
			for i := 20; i < len(p); i++ {
				p[i].Pos.X += 300
			}
			return p
		},
	} {
		if got := Runs(spoil(route(20, XY{0, 0}, XY{1500, 0})), straight); len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
