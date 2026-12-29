package drive

import (
	"encoding/json"
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	lapHole      = 5 * time.Second // more missing data makes a lap useless for a comparison
	lapReported  = 10 * time.Second
	lapSettled   = 5 * time.Second
	lapMinS      = 5.0
	lapCorrected = 2.0 // after the finish, the time of the server replaces the one of this PC
	lapMaxS      = 3600.0
	lapMinM      = 100.0
	lapEvent     = "event" // a race with others; the other kinds are courses of a single lap
)

// Trace is a driven way with times: seconds since its start, x, y and km/h. An unknown
// speed is null.
type Trace []TracePoint

// TracePoint is one moment of a trace.
type TracePoint struct {
	T, X, Y float64
	Kmh     *float64
}

// MarshalJSON writes a short list, because a lap has hundreds of points.
func (p TracePoint) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{units.Round(p.T, 2), units.Round(p.X, 1), units.Round(p.Y, 1), p.Kmh})
}

// UnmarshalJSON reads the list.
func (p *TracePoint) UnmarshalJSON(raw []byte) error {
	var v [4]*float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	for i, dst := range []*float64{&p.T, &p.X, &p.Y} {
		if v[i] != nil {
			*dst = *v[i]
		}
	}
	p.Kmh = v[3]
	return nil
}

// Lap is one lap or run that the timer of the game has measured. The times are not official
// results.
type Lap struct {
	Seq         int64 // of its first sample
	Kind        string
	Number      *int
	At          time.Time
	Seconds     float64
	LengthM     float64
	MaxSpeedKmh *float64
	Trace       Trace
}

// between returns the place at a moment between two points.
func between(a, b *Point, at time.Time) TracePoint {
	share := 0.0
	if dt := b.At.Sub(a.At); dt > 0 {
		share = min(1, max(0, float64(at.Sub(a.At))/float64(dt)))
	}
	p := TracePoint{X: a.Pos.X + (b.Pos.X-a.Pos.X)*share, Y: a.Pos.Y + (b.Pos.Y-a.Pos.Y)*share}
	if a.SpeedKmh != nil && b.SpeedKmh != nil {
		p.Kmh = protocol.Ptr(units.Round(*a.SpeedKmh+(*b.SpeedKmh-*a.SpeedKmh)*share, 0))
	}
	return p
}

// timer is a stretch of points over which the lap timer runs without starting again.
type timer struct {
	first, last int
	stopped     bool // the timer stands although the game goes on
	stoppedAt   int
}

func timers(pts []Point) []timer {
	var out []timer
	open := false
	for i := range pts {
		r := pts[i].Race
		if r == nil || (r.LapS <= 0 && !open) { // open: it may start again at exactly 0
			open = false
			continue
		}
		if open {
			a := pts[i-1].Race
			switch cur := &out[len(out)-1]; {
			case a.Kind != r.Kind || (r.LapS < a.LapS-0.05 && !(cur.stopped && a.LapS-r.LapS <= lapCorrected)):
				open = false
			default:
				if r.LapS == a.LapS && !pts[i].Paused && !pts[i-1].Paused && !cur.stopped {
					cur.stopped, cur.stoppedAt = true, i-1
				} else if r.LapS != a.LapS {
					cur.stopped = false // the official time arrived, or it goes on
				}
				if a.LapS <= 0 && r.LapS > 0 { // it stood at 0 until now
					cur.first = i - 1
				}
				cur.last = i
			}
		}
		if !open {
			out, open = append(out, timer{first: i, last: i}), true
		}
	}
	return out
}

// Laps finds the finished laps. The game sends no message for it, so a lap counts when the
// time of the last lap changes, or when the timer stops at the finish.
func Laps(pts []Point, sessionOpen bool) []Lap {
	var out []Lap
	runs := timers(pts)
	done := map[int]bool{}
	of := func(i int) int {
		for n := range runs {
			if i >= runs[n].first && i <= runs[n].last {
				return n
			}
		}
		return -1
	}
	add := func(n int, seconds float64) {
		if done[n] {
			return
		}
		if l, ok := cut(pts, runs[n], seconds); ok {
			done[n] = true
			out = append(out, l)
		}
	}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1].Race, pts[i].Race
		if a == nil || b == nil || b.LastLapS == nil || a.Kind != b.Kind || (a.LastLapS != nil && *a.LastLapS == *b.LastLapS) {
			continue
		}
		if sessionOpen && i == len(pts)-1 {
			continue // the next point tells exactly where the finish was
		}
		n, last := of(i), *b.LastLapS
		// The number may arrive a moment before or after the timer starts again.
		fits := func(n int) bool {
			t := pts[runs[n].last].Race.LapS
			return last >= t-0.5 && last <= t+2
		}
		switch {
		case n > 0 && pts[i].At.Sub(pts[runs[n].first].At) <= lapReported && runs[n-1].last == runs[n].first-1 && fits(n-1):
			add(n-1, last)
		case n >= 0 && math.Abs(last-b.LapS) <= 2:
			add(n, last)
		}
	}
	for n, r := range runs {
		end := pts[r.last].Race
		if done[n] || !r.stopped || (end.Disqualified != nil && *end.Disqualified) {
			continue
		}
		finished := end.Finished != nil && *end.Finished
		if end.Kind != lapEvent { // a single lap over all checkpoints
			finished = finished || (end.Passed != nil && end.Checkpoints != nil && *end.Checkpoints > 0 && *end.Passed >= *end.Checkpoints)
		}
		if !finished || (sessionOpen && r.last == len(pts)-1 && pts[r.last].At.Sub(pts[r.stoppedAt].At) < lapSettled) {
			continue // the time of the last lap may still arrive
		}
		add(n, end.LapS)
	}
	return out
}

// cut takes a lap out of the points. A lap without all of its positions is left out.
func cut(pts []Point, r timer, seconds float64) (Lap, bool) {
	first := &pts[r.first]
	seconds = units.Round(seconds, 3)
	if seconds < lapMinS || seconds > lapMaxS || first.Race.LapS > lapHole.Seconds() || first.Pos == nil {
		return Lap{}, false // the recording began during the lap
	}
	l := Lap{Seq: first.Seq, Kind: first.Race.Kind, Seconds: seconds, At: first.At.Add(-time.Duration(first.Race.LapS * float64(time.Second)))}
	if n := pts[r.last].Race.Lap; n != nil {
		l.Number = n
	}
	begin := TracePoint{X: first.Pos.X, Y: first.Pos.Y, Kmh: first.SpeedKmh}
	if r.first > 0 {
		if p := &pts[r.first-1]; p.Pos != nil && first.At.Sub(p.At) <= lapHole && !l.At.Before(p.At) && Distance(p.Pos, first.Pos) <= PlausibleM(p, first, first.At.Sub(p.At).Seconds()) {
			begin = between(p, first, l.At)
		}
	}
	l.Trace = Trace{begin}
	for i := r.first; i <= r.last; i++ {
		p := &pts[i]
		if p.Race.Disqualified != nil && *p.Race.Disqualified {
			return Lap{}, false
		}
		if p.Pos == nil || (i > r.first && p.At.Sub(pts[i-1].At) > lapHole && !p.Paused && !pts[i-1].Paused) {
			return Lap{}, false
		}
		t := p.Race.LapS
		if t >= seconds {
			break
		}
		if t > l.Trace[len(l.Trace)-1].T {
			l.Trace = append(l.Trace, TracePoint{T: t, X: p.Pos.X, Y: p.Pos.Y, Kmh: p.SpeedKmh})
			highest(&l.MaxSpeedKmh, p.SpeedKmh)
		}
		if i == r.last || pts[i+1].Race.LapS >= seconds {
			// The finish lies between this point and the next one.
			end := TracePoint{X: p.Pos.X, Y: p.Pos.Y, Kmh: p.SpeedKmh}
			if i+1 < len(pts) && pts[i+1].Pos != nil && pts[i+1].At.Sub(p.At) <= lapHole {
				end = between(p, &pts[i+1], p.At.Add(time.Duration((seconds-t)*float64(time.Second))))
			}
			end.T = seconds
			l.Trace = append(l.Trace, end)
			break
		}
	}
	if n := len(l.Trace); n < 3 || l.Trace[n-1].T != seconds {
		return Lap{}, false
	}
	for i := 1; i < len(l.Trace); i++ {
		a, b := l.Trace[i-1], l.Trace[i]
		if d := math.Hypot(b.X-a.X, b.Y-a.Y); d <= 140*max(b.T-a.T, 1) { // a respawn is no way
			l.LengthM += d
		}
	}
	l.LengthM = units.Round(l.LengthM, 0)
	return l, l.LengthM >= lapMinM
}
