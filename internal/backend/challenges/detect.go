package challenges

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	maxStep  = 5 * time.Second // a longer hole in the data makes a time invalid
	maxTime  = 2 * time.Hour
	lapM     = 200.0 // start and finish so close together are a lap
	minWayM  = 100.0
	nearVia  = 2.0 // the point in between has a wider circle, because nothing is measured there
	stepMinM = 0.01
)

// XY is a place on the map.
type XY struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Course is what has to be driven: out of the start circle, past the point in between if
// there is one, and into the finish circle.
type Course struct {
	Start, End XY
	Via        *XY
	RadiusM    float64
}

// Lap reports whether the course ends where it starts.
func (c *Course) Lap() bool { return math.Hypot(c.Start.X-c.End.X, c.Start.Y-c.End.Y) < lapM }

// Run is one valid time.
type Run struct {
	Seq         int64 // of the sample before the start
	At          time.Time
	Seconds     float64
	LengthM     float64
	MaxSpeedKmh *float64
	Trace       drive.Trace
}

// circle returns where the way from a to b enters and leaves a circle, as shares of the
// way. A fast vehicle may cross a circle between two samples.
func circle(a, b *protocol.Position, c XY, r float64) (in, out float64, enters, leaves bool) {
	dx, dy, fx, fy := b.X-a.X, b.Y-a.Y, a.X-c.X, a.Y-c.Y
	l := dx*dx + dy*dy
	if l < stepMinM*stepMinM {
		return 0, 0, false, false
	}
	p := (fx*dx + fy*dy) / l
	d := p*p - (fx*fx+fy*fy-r*r)/l
	if d < 0 {
		return 0, 0, false, false
	}
	in, out = -p-math.Sqrt(d), -p+math.Sqrt(d)
	return in, out, in > 0 && in <= 1, out > 0 && out <= 1
}

// Runs finds all valid times in the points of a session. The moments of start and finish
// are interpolated between two samples. A pause, the autopilot, a respawn or a hole in the
// data makes the current attempt invalid.
func Runs(pts []drive.Point, c Course) []Run {
	var out []Run
	var started time.Time
	var seq int64
	var way float64
	var top *float64
	var trace drive.Trace
	passed := false
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		dt := b.At.Sub(a.At)
		if a.Pos == nil || b.Pos == nil || dt <= 0 || dt > maxStep || a.Paused || b.Paused || a.AI || b.AI || drive.Distance(a.Pos, b.Pos) > drive.PlausibleM(a, b, dt.Seconds()) {
			started = time.Time{}
			continue
		}
		moment := func(share float64) time.Time { return a.At.Add(time.Duration(share * float64(dt))) }
		step := math.Hypot(b.Pos.X-a.Pos.X, b.Pos.Y-a.Pos.Y)
		// place returns the point at a share of the way from a to b.
		place := func(share float64) drive.TracePoint {
			p := drive.TracePoint{X: a.Pos.X + (b.Pos.X-a.Pos.X)*share, Y: a.Pos.Y + (b.Pos.Y-a.Pos.Y)*share, Kmh: b.SpeedKmh}
			if !started.IsZero() {
				p.T = moment(share).Sub(started).Seconds()
			}
			return p
		}
		if !started.IsZero() {
			if c.Via != nil && !passed {
				_, _, enters, leaves := circle(a.Pos, b.Pos, *c.Via, c.RadiusM*nearVia)
				passed = enters || leaves
			}
			if b.SpeedKmh != nil && (top == nil || *b.SpeedKmh > *top) {
				top = b.SpeedKmh
			}
			if in, _, enters, _ := circle(a.Pos, b.Pos, c.End, c.RadiusM); enters && (c.Via == nil || passed) && way+in*step >= minWayM {
				if took := moment(in).Sub(started); took <= maxTime {
					out = append(out, Run{Seq: seq, At: started, Seconds: units.Round(took.Seconds(), 2), LengthM: units.Round(way+in*step, 0), MaxSpeedKmh: top,
						Trace: append(trace, place(in))})
				}
				started = time.Time{}
			}
			way += step
			trace = append(trace, place(1))
		}
		// Whoever comes back to the start begins again.
		if _, exit, _, leaves := circle(a.Pos, b.Pos, c.Start, c.RadiusM); leaves {
			started, seq, way, top, passed = moment(exit), a.Seq, (1-exit)*step, b.SpeedKmh, c.Via == nil
			trace = drive.Trace{place(exit), place(1)}
		}
	}
	return out
}
