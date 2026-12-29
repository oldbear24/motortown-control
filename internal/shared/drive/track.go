package drive

import (
	"bytes"
	"encoding/json"
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

// MaxTrackPoints is the most that a page gets. Longer trips are thinned out.
const MaxTrackPoints = 2000

// TrackPoint is one stored moment of a trip with all values of the game.
type TrackPoint struct {
	At       time.Time          `json:"at"`
	Position *protocol.Position `json:"position"`
	Metrics  json.RawMessage    `json:"metrics"`
	// Via is the way from the previous point: the positions of the samples in between.
	Via [][2]float64 `json:"via,omitempty"`
	// Break means that the line to the previous point is not known to have been driven.
	Break bool `json:"break"`
}

// notMetrics are the parts of a sample that say where it comes from. The position has its
// own place.
var notMetrics = []string{"sequence", "capturedAt", "source", "protocolVersion", "vehicleRef", "position", "isDriving"}

// Metrics returns every known value of the sample. Unknown values are left out, which
// means the same as null and takes no space.
func (p *Point) Metrics() (json.RawMessage, error) {
	var all map[string]json.RawMessage
	if err := json.Unmarshal(p.Data, &all); err != nil {
		return nil, err
	}
	for _, k := range notMetrics {
		delete(all, k)
	}
	for k, v := range all {
		if bytes.Equal(v, []byte("null")) {
			delete(all, k)
		}
	}
	return json.Marshal(all)
}

// Downsample keeps a point every 5 seconds while the vehicle moves and every 30 seconds
// while it stands. An active trip gets its last point when it is completed.
func Downsample(pts []Point, final bool) []Point {
	const every, standing, minMove = 5 * time.Second, 30 * time.Second, 5.0
	var out []Point
	var via [][2]float64
	skip := func(p *Point) {
		if p.Pos != nil && (len(via) == 0 || math.Hypot(via[len(via)-1][0]-p.Pos.X, via[len(via)-1][1]-p.Pos.Y) >= minMove) {
			via = append(via, [2]float64{units.Round(p.Pos.X, 1), units.Round(p.Pos.Y, 1)})
		}
	}
	keep := func(p Point) {
		p.Via, via = via, nil
		out = append(out, p)
	}
	for i := range pts {
		if len(out) > 0 {
			last := &out[len(out)-1]
			dt := pts[i].At.Sub(last.At)
			if dt < every || (dt < standing && pts[i].Pos != nil && last.Pos != nil && Distance(pts[i].Pos, last.Pos) < minMove) {
				skip(&pts[i])
				continue
			}
		}
		keep(pts[i])
	}
	if n := len(pts); final && n > 0 && out[len(out)-1].Seq != pts[n-1].Seq {
		keep(pts[n-1])
	}
	return out
}

// Track turns points into track points.
func Track(pts []Point) ([]TrackPoint, error) {
	out := make([]TrackPoint, len(pts))
	for i := range pts {
		m, err := pts[i].Metrics()
		if err != nil {
			return nil, err
		}
		out[i] = TrackPoint{At: pts[i].At, Position: pts[i].Pos, Metrics: m, Via: pts[i].Via}
	}
	return out, nil
}

// Finish marks the breaks and thins a long track out. No break gets lost.
func Finish(points []TrackPoint, most int) []TrackPoint {
	for i := 1; i < len(points); i++ {
		a, b := &points[i-1], &points[i]
		dt := b.At.Sub(a.At).Seconds()
		b.Break = a.Position == nil || b.Position == nil || dt > 60 || Distance(b.Position, a.Position) > 140*math.Max(dt, 1)
		if b.Break {
			b.Via = nil
		}
	}
	step := (len(points) + most - 1) / most
	if step <= 1 {
		return points
	}
	out := make([]TrackPoint, 0, most+1)
	pending := false
	var via [][2]float64
	for i, p := range points {
		if p.Break {
			pending, via = true, nil
		}
		via = append(via, p.Via...)
		if i%step != 0 && i != len(points)-1 {
			if p.Position != nil {
				via = append(via, [2]float64{units.Round(p.Position.X, 1), units.Round(p.Position.Y, 1)})
			}
			continue
		}
		p.Break, p.Via, pending, via = pending, via, false, nil
		out = append(out, p)
	}
	return out
}

// StoredPosition is the position column of a stored point. The way to it is part of the
// position, so a hidden position has none.
type StoredPosition struct {
	protocol.Position
	Via [][2]float64 `json:"via,omitempty"`
}
