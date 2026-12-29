package units

import (
	"math"
	"testing"
)

func TestYawDeg(t *testing.T) {
	h := math.Sqrt(0.5)
	cases := []struct {
		name       string
		x, y, z, w float64
		want       float64
		ok         bool
	}{
		{"identity faces +X", 0, 0, 0, 1, 0, true},
		{"quarter turn faces +Y", 0, 0, h, h, 90, true},
		{"negated quaternion is the same rotation", 0, 0, -h, -h, 90, true},
		{"half turn", 0, 0, 1, 0, 180, true},
		{"quarter turn back", 0, 0, -h, h, 270, true},
		{"zero quaternion has no heading", 0, 0, 0, 0, 0, false},
		{"unnormalised", 0, 0, 2, 2, 0, false},
	}
	for _, c := range cases {
		got, ok := YawDeg(c.x, c.y, c.z, c.w)
		if ok != c.ok || math.Abs(got-c.want) > 1e-6 {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestRound(t *testing.T) {
	if got := Round(12.3456, 2); got != 12.35 {
		t.Fatalf("got %v", got)
	}
}

func TestLeanDeg(t *testing.T) {
	s, c := math.Sin(5*math.Pi/180), math.Cos(5*math.Pi/180) // half of 10 degrees
	for name, x := range map[string]struct{ q, want [4]float64 }{
		"level":      {[4]float64{0, 0, 0, 1}, [4]float64{0, 0}},
		"nose up":    {[4]float64{0, -s, 0, c}, [4]float64{10, 0}},
		"lean right": {[4]float64{-s, 0, 0, c}, [4]float64{0, 10}},
		"yaw only":   {[4]float64{0, 0, s, c}, [4]float64{0, 0}},
	} {
		pitch, roll, ok := LeanDeg(x.q[0], x.q[1], x.q[2], x.q[3])
		if !ok || math.Abs(pitch-x.want[0]) > 1e-9 || math.Abs(roll-x.want[1]) > 1e-9 {
			t.Errorf("%s: pitch %v, roll %v", name, pitch, roll)
		}
	}
	if _, _, ok := LeanDeg(0, 0, 0, 0); ok {
		t.Error("an empty rotation has no lean")
	}
}
