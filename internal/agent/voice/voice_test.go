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
	bridge := Choice{To: &Place{X: 10.4, Y: -20, Label: "Bridge"}}
	for _, c := range []struct {
		choice   Choice
		job      *Job
		warnings []warn.Warning
		electric bool
		want     string
	}{
		{Choice{}, nil, nil, false, ""}, {Choice{}, job, nil, false, "j-from"}, {Choice{}, job, low, false, "fuel"}, {Choice{Fuel: FuelNo}, job, low, false, "j-from"},
		{Choice{Fuel: FuelNow}, job, nil, true, "charger"}, {Choice{Fuel: FuelNo}, nil, low, false, ""}, {Choice{Off: "j"}, job, nil, false, ""}, {Choice{Off: "earlier"}, job, nil, false, "j-from"},
		{bridge, nil, nil, false, "to-10,-20"}, {bridge, job, nil, false, "to-10,-20"}, {bridge, job, low, false, "fuel"}, {Choice{To: bridge.To, Off: "j"}, job, nil, false, "to-10,-20"},
	} {
		got := ""
		if x := Choose(c.choice, c.job, c.warnings, c.electric); x != nil {
			got = x.Key
		}
		if got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	job.LoadedAt = "2026-12-29 12:00:00.000Z"
	if x := Choose(Choice{}, job, nil, false); x.Key != "j-to" || x.What != "Deliver to" || x.To.X != 5 {
		t.Errorf("%+v", x)
	}
}

func TestUpkeep(t *testing.T) {
	percent := func(v float64) *float64 { return &v }
	var u Upkeep
	c := Choice{Fuel: FuelNo}
	for _, s := range []struct {
		fuel *float64
		want string
	}{{percent(14), FuelNo}, {percent(12), FuelNo}, {nil, FuelNo}, {percent(16), FuelNo}, {percent(17), FuelAuto}, {percent(80), FuelAuto}} {
		if c = u.Next(c, s.fuel, 0, 0); c.Fuel != s.want {
			t.Fatalf("%v: %q, want %q", s, c.Fuel, s.want)
		}
	}
	c = Choice{To: &Place{X: 1000, Label: "Bridge"}}
	for _, s := range []struct {
		x    float64
		want bool
	}{{0, true}, {900, true}, {1300, true}, {1501, false}} { // there at 900, and gone at 1501
		if c = u.Next(c, nil, s.x, 0); (c.To != nil) != s.want {
			t.Fatalf("at %v: %+v", s.x, c)
		}
	}
	if c = u.Next(Choice{To: &Place{X: 1000, Label: "Bridge"}}, nil, 1600, 0); c.To == nil {
		t.Fatal("the same place chosen again was given up at once")
	}
	for _, bad := range []Choice{{Fuel: "beer"}, {To: &Place{}}, {To: &Place{X: 1e9, Label: "Far"}}} {
		if bad.Check() == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
}

// The same cases test the second screen of the website.
func TestRadio(t *testing.T) {
	for text, want := range map[string]string{"10-4,  good buddy": "Anna on the CB: ten 4, good buddy", "bear … the bridge": "Anna on the CB: bear … the bridge", "…": "", "at 110-4": "Anna on the CB: at 110-4"} {
		if got := Radio("Anna", text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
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
