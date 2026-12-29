package drive

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const circleM = 1000.0

// race drives rounds on a circle with one packet a second. Each lap has its own speed.
func race(speeds ...float64) []Point {
	var pts []Point
	var last, best *float64
	lap, elapsed, into, m := 1, 0.0, 0.0, 0.0 // seconds and metres of the current lap
	for n := 0; ; n++ {
		a := m / circleM * 2 * math.Pi
		v := speeds[min(lap, len(speeds))-1]
		pts = append(pts, Point{Seq: int64(n + 1), At: t0.Add(time.Duration(n) * time.Second), SpeedKmh: protocol.Ptr(v * 3.6),
			Pos:  &protocol.Position{X: 160 * math.Cos(a), Y: 160 * math.Sin(a)},
			Race: &protocol.Race{Kind: "event", Lap: protocol.Ptr(lap), Laps: protocol.Ptr(len(speeds)), ElapsedS: elapsed, LapS: into, LastLapS: last, BestLapS: best}})
		if lap > len(speeds) {
			return pts
		}
		elapsed, into, m = elapsed+1, into+1, m+v
		if m >= circleM {
			over := (m - circleM) / v
			t := into - over
			last, m, into, lap = &t, m-circleM, over, lap+1
		}
	}
}

func TestLaps(t *testing.T) {
	got := Laps(race(30, 33, 31), false)
	if len(got) != 3 {
		t.Fatalf("%d laps: %+v", len(got), got)
	}
	for i, v := range []float64{30, 33, 31} {
		l := got[i]
		if math.Abs(l.Seconds-circleM/v) > 0.1 || math.Abs(l.LengthM-circleM) > 12 || *l.Number != i+1 || l.Kind != "event" {
			t.Errorf("lap %d: %.3f s, %.0f m, number %d", i+1, l.Seconds, l.LengthM, *l.Number)
		}
		a, b := l.Trace[0], l.Trace[len(l.Trace)-1]
		if a.T != 0 || b.T != l.Seconds || math.Hypot(a.X-160, a.Y) > 4 || math.Hypot(b.X-160, b.Y) > 4 {
			t.Errorf("lap %d does not begin and end at the line: %+v %+v", i+1, a, b)
		}
		if i > 0 && got[i].At.Sub(got[i-1].At.Add(time.Duration(got[i-1].Seconds*float64(time.Second)))).Abs() > 20*time.Millisecond {
			t.Errorf("lap %d does not follow the one before", i+1)
		}
	}
	if got := Laps(race(25, 40, 25), false); len(got) != 3 || got[0].Seconds != 40 || got[1].Seconds != 25 { // the line is crossed exactly with a packet
		t.Fatalf("%+v", got)
	}
	raw, _ := json.Marshal(got[0].Trace[:2])
	var back Trace
	if err := json.Unmarshal(raw, &back); err != nil || len(back) != 2 || back[1].T != got[0].Trace[1].T || *back[1].Kmh != 108 {
		t.Fatalf("%s: %v", raw, err)
	}
}

// The number of the server may arrive a moment after the timer has started again.
func TestLapReportedLate(t *testing.T) {
	pts := race(30, 30)
	for i := len(pts) - 1; i > 0; i-- {
		pts[i].Race.LastLapS = pts[i-1].Race.LastLapS
	}
	if got := Laps(append(pts, pts[len(pts)-1]), false); len(got) != 1 || math.Abs(got[0].Seconds-circleM/30) > 0.05 || *got[0].Number != 1 {
		t.Fatalf("%+v", got)
	}
}

// While the session goes on, a lap waits for the point after its finish.
func TestLapWaitsForItsEnd(t *testing.T) {
	pts := race(30, 30)
	end := 0
	for i := 1; end == 0; i++ {
		if pts[i].Race.LastLapS != nil {
			end = i
		}
	}
	if got := Laps(pts[:end+1], true); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := Laps(pts[:end+2], true); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	if got := Laps(pts[:end+1], false); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
}

func TestSpoiledLaps(t *testing.T) {
	for name, spoil := range map[string]func(p []Point) []Point{
		"hole":         func(p []Point) []Point { return append(p[:10:10], p[17:]...) },
		"hidden":       func(p []Point) []Point { p[10].Pos = nil; return p },
		"disqualified": func(p []Point) []Point { p[10].Race.Disqualified = protocol.Ptr(true); return p },
		"joined later": func(p []Point) []Point { return p[8:] },
	} {
		if got := Laps(spoil(race(30, 30)), false); len(got) != 1 || *got[0].Number != 2 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	paused := race(30, 30)
	for i := 10; i < len(paused); i++ { // the timer stands while the game is paused
		paused[i].At = paused[i].At.Add(10 * time.Minute)
	}
	paused[10].Paused, paused[9].Paused = true, true
	if got := Laps(paused, false); len(got) != 2 {
		t.Errorf("a pause spoiled a lap: %+v", got)
	}
}

// A course of a single lap has no last lap. Its timer stops at the finish.
func TestCourse(t *testing.T) {
	course := func(passed int) []Point {
		pts := race(25)
		for i := range pts {
			pts[i].Race.Kind, pts[i].Race.Lap, pts[i].Race.Laps, pts[i].Race.LastLapS = "autocross", nil, nil, nil
			pts[i].Race.Checkpoints, pts[i].Race.Passed = protocol.Ptr(8), protocol.Ptr(min(passed, i*8/40))
		}
		finish := pts[len(pts)-1]
		finish.Race.LapS = 39.62
		pts[len(pts)-1] = finish
		for i := 1; i <= 8; i++ {
			p := finish
			p.Seq, p.At = finish.Seq+int64(i), finish.At.Add(time.Duration(i)*time.Second)
			pts = append(pts, p)
		}
		return pts
	}
	got := Laps(course(8), true)
	if len(got) != 1 || got[0].Seconds != 39.62 || got[0].Number != nil || got[0].Kind != "autocross" {
		t.Fatalf("%+v", got)
	}
	if got := Laps(course(6), true); len(got) != 0 {
		t.Fatalf("a course without all checkpoints counted: %+v", got)
	}
	if got := Laps(course(8)[:43], true); len(got) != 0 {
		t.Fatalf("decided too early: %+v", got)
	}
}
