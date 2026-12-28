package trips

import (
	"math"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func TestRoadPieces(t *testing.T) {
	pts := drive(1, 11, t0, 50_000, 90) // 250 m along X, far away from the origin
	pieces := roadPieces(pts)
	if len(pieces) < 24 || len(pieces) > 27 {
		t.Fatalf("%d pieces for 250 m", len(pieces))
	}
	cells := map[[2]int]bool{}
	for _, p := range pieces {
		if l := math.Hypot(p.x-p.px, p.y-p.py); l > roadStepM+0.2 {
			t.Fatalf("a piece is %.1f m long", l)
		}
		if cells[[2]int{p.cx, p.cy}] {
			t.Fatal("a cell was used twice")
		}
		cells[[2]int{p.cx, p.cy}] = true
	}
}

func TestRoadPiecesNeverInventRoads(t *testing.T) {
	for name, change := range map[string]func(p []Point){
		"jump":         func(p []Point) { p[1].Pos = &protocol.Position{X: 9000} },
		"gap":          func(p []Point) { p[1].At = p[1].At.Add(10 * time.Second) },
		"paused":       func(p []Point) { p[1].Paused = true },
		"not shared":   func(p []Point) { p[1].Pos = nil },
		"standing":     func(p []Point) { p[1].Pos = p[0].Pos },
		"same instant": func(p []Point) { p[1].At = p[0].At },
	} {
		pts := drive(1, 2, t0, 0, 72)
		change(pts)
		if got := roadPieces(pts); len(got) != 0 {
			t.Errorf("%s: %d pieces", name, len(got))
		}
	}
}
