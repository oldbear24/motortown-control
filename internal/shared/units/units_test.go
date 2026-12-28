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
