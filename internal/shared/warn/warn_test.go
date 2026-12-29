package warn

import (
	"testing"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func TestCheck(t *testing.T) {
	p := protocol.Ptr[float64]
	for name, c := range map[string]struct {
		s      protocol.Sample
		rangeM *float64
		want   []string
	}{
		"nothing known":        {protocol.Sample{}, nil, nil},
		"all fine":             {protocol.Sample{FuelPercent: p(50), EngineOverheated: protocol.Ptr(false), EngineDamage: p(0.1), Wheels: []protocol.Wheel{{Damage: 0.69}}}, nil, nil},
		"low fuel":             {protocol.Sample{FuelPercent: p(14.9)}, nil, []string{LowFuel}},
		"worst tyre counts":    {protocol.Sample{Wheels: []protocol.Wheel{{Damage: 0.2}, {Damage: 0.75}}}, nil, []string{TireWorn}},
		"one tyre warning":     {protocol.Sample{Wheels: []protocol.Wheel{{Damage: 0.95}, {Damage: 0.75}}}, nil, []string{TireCritical}},
		"heat goes first":      {protocol.Sample{EngineOverheated: protocol.Ptr(true), CoolantTempC: p(121), FuelPercent: p(5)}, nil, []string{EngineHot, LowFuel}},
		"hot coolant":          {protocol.Sample{EngineOverheated: protocol.Ptr(false), CoolantTempC: p(100)}, nil, []string{CoolantHigh}},
		"normal coolant":       {protocol.Sample{CoolantTempC: p(99.9)}, nil, nil},
		"range is enough":      {protocol.Sample{DestinationDistanceM: p(10_000)}, p(11_001), nil},
		"range is short":       {protocol.Sample{DestinationDistanceM: p(10_000)}, p(10_900), []string{FuelRange}},
		"no destination":       {protocol.Sample{}, p(100), nil},
		"range is not known":   {protocol.Sample{DestinationDistanceM: p(10_000)}, nil, nil},
		"engine damage":        {protocol.Sample{EngineDamage: p(0.5)}, nil, []string{EngineDamage}},
		"at the destination":   {protocol.Sample{DestinationDistanceM: p(0)}, p(0), nil},
		"zero is a real level": {protocol.Sample{FuelPercent: p(0)}, nil, []string{LowFuel}},
	} {
		got := Check(&c.s, c.rangeM)
		if len(got) != len(c.want) {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		for i := range got {
			if got[i].Kind != c.want[i] || got[i].Message == "" || got[i].Severity == "" {
				t.Errorf("%s: %+v", name, got)
			}
		}
	}
}

func TestRange(t *testing.T) {
	p := protocol.Ptr[float64]
	fuel, battery := protocol.Sample{FuelL: p(100)}, protocol.Sample{EnergyKwh: p(50)}
	if r := Range(&fuel, p(2), nil, p(5000)); r == nil || *r != 250_000 {
		t.Errorf("%v", r)
	}
	if r := Range(&battery, nil, p(5), p(5000)); r == nil || *r != 50_000 {
		t.Errorf("%v", r)
	}
	for name, r := range map[string]*float64{
		"no level": Range(&protocol.Sample{}, p(2), nil, p(5000)), "short trip": Range(&fuel, p(2), nil, p(1999)),
		"nothing used": Range(&fuel, p(0), nil, p(5000)), "unknown use": Range(&fuel, nil, nil, p(5000)), "unknown distance": Range(&fuel, p(2), nil, nil),
	} {
		if r != nil {
			t.Errorf("%s: %v", name, *r)
		}
	}
}
