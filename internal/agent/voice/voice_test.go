package voice

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/oldbear24/motortown-control/internal/shared/warn"
)

// The same cases test the second screen of the website (web/src/features/cockpit).
func TestDrives(t *testing.T) {
	raw, err := os.ReadFile("testdata/drives.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name   string
		Target *Target
		Way    *Way
		Steps  []struct {
			T, X, Y, Kmh float64
			Heading      *float64
			Target       *Target
			Way          *Way
			Looking      bool
			Say          []string
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		var g Guide
		target, way := c.Target, c.Way
		for _, s := range c.Steps {
			if s.Target != nil {
				target = s.Target
			}
			if s.Way != nil {
				way = s.Way
			}
			got := g.Next(State{T: s.T, Target: target, Known: !s.Looking, Way: way, X: s.X, Y: s.Y, HeadingDeg: s.Heading, SpeedKmh: s.Kmh})
			if !slices.Equal(got, s.Say) {
				t.Errorf("%s, second %.0f: %q, want %q", c.Name, s.T, got, s.Say)
			}
		}
	}
}

func TestChoose(t *testing.T) {
	job := &Job{ID: "j", FromName: "Mine", ToName: "Mill", ToX: 5}
	low := []warn.Warning{{Kind: warn.LowFuel}}
	for _, c := range []struct {
		mode     string
		job      *Job
		warnings []warn.Warning
		electric bool
		want     string
	}{
		{Auto, nil, nil, false, ""}, {Auto, job, nil, false, "j-from"}, {Auto, job, low, false, "fuel"}, {ToJob, job, low, false, "j-from"}, {ForFuel, job, nil, true, "charger"}, {ToJob, nil, low, false, ""},
	} {
		got := ""
		if x := Choose(c.mode, c.job, c.warnings, c.electric); x != nil {
			got = x.Key
		}
		if got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	job.LoadedAt = "2026-12-29 12:00:00.000Z"
	if x := Choose(Auto, job, nil, false); x.Key != "j-to" || x.What != "Deliver to" || x.To.X != 5 {
		t.Errorf("%+v", x)
	}
}

func TestNumbers(t *testing.T) {
	for m, want := range map[float64]string{3: "10 metres", 96: "100 metres", 130: "150 metres", 949: "950 metres", 990: "1 kilometre", 1490: "1.5 kilometres", 9940: "9.9 kilometres", 12_400: "12 kilometres"} {
		if got := Metres(m); got != want {
			t.Errorf("%v m: %q, want %q", m, got, want)
		}
	}
	for s, want := range map[float64]string{5: "about a minute", 400: "about 7 minutes", 3600: "about 1 h", 5000: "about 1 h 23 minutes"} {
		if got := Minutes(s); got != want {
			t.Errorf("%v s: %q, want %q", s, got, want)
		}
	}
	if a := []float64{Angle(350, 10), Angle(10, 350), Angle(0, 180), Angle(-90, 90)}; !slices.Equal(a, []float64{20, -20, -180, -180}) || math.Abs(Angle(0, 90)) != 90 {
		t.Errorf("%v", a)
	}
}
