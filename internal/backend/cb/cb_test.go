package cb

import (
	"math"
	"testing"
)

func TestReception(t *testing.T) {
	for _, c := range []struct {
		m      float64
		signal int
		loss   float64
	}{{0, 9, 0}, {100, 9, 0}, {3000, 5, 0}, {4500, 3, 0.4}, {6000, 1, 0.8}, {6001, 0, 1}, {math.Inf(1), 0, 1}} {
		if signal, loss := reception(c.m); signal != c.signal || math.Abs(loss-c.loss) > 1e-9 {
			t.Errorf("%v m: signal %d, loss %v", c.m, signal, loss)
		}
	}
}

func TestNoise(t *testing.T) {
	dice := func(rolls ...float64) func() float64 {
		return func() float64 { r := rolls[0]; rolls = rolls[1:]; return r }
	}
	if s := noise("bear ahead at the bridge", 0, nil); s != "bear ahead at the bridge" {
		t.Errorf("%q", s)
	}
	if s := noise("bear ahead at the bridge", 0.5, dice(0.9, 0.1, 0.2, 0.5, 0.4)); s != "bear … the …" {
		t.Errorf("%q", s)
	}
	if s := noise("hello there", 0.8, dice(0, 0)); s != "…" {
		t.Errorf("%q", s)
	}
}

func TestClean(t *testing.T) {
	if s := clean(" 10-4,\n\tgood\u202e  buddy\x00 "); s != "10-4, good buddy" {
		t.Errorf("%q", s)
	}
}
