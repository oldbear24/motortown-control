package drive

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	roadCellM  = 10.0
	roadStepM  = 8.0
	roadMaxGap = 3 * time.Second // a longer gap could cut a corner
)

// RoadPiece is a short driven line from (PX, PY) to (X, Y), stored under its cell.
type RoadPiece struct {
	CX, CY       int
	X, Y, PX, PY float64
}

// RoadPieces turns a driven path into short pieces, at most one per cell. Paused time,
// gaps and jumps leave a hole instead of an invented road.
func RoadPieces(pts []Point) []RoadPiece {
	seen := map[[2]int]bool{}
	var out []RoadPiece
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		dt := b.At.Sub(a.At)
		if a.Pos == nil || b.Pos == nil || a.Paused || b.Paused || dt <= 0 || dt > roadMaxGap {
			continue
		}
		d := math.Hypot(b.Pos.X-a.Pos.X, b.Pos.Y-a.Pos.Y)
		if d < 0.5 || d > PlausibleM(a, b, dt.Seconds()) {
			continue
		}
		n := int(math.Ceil(d / roadStepM))
		px, py := a.Pos.X, a.Pos.Y
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			x, y := a.Pos.X+t*(b.Pos.X-a.Pos.X), a.Pos.Y+t*(b.Pos.Y-a.Pos.Y)
			cell := [2]int{int(math.Floor(x / roadCellM)), int(math.Floor(y / roadCellM))}
			if !seen[cell] {
				seen[cell] = true
				out = append(out, RoadPiece{cell[0], cell[1], units.Round(x, 1), units.Round(y, 1), units.Round(px, 1), units.Round(py, 1)})
			}
			px, py = x, y
		}
	}
	return out
}
