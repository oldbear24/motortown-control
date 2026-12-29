// Package warn decides what a driver should be told. The server and the Windows app use
// the same rules.
package warn

import (
	"fmt"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Kinds of warnings.
const (
	LowFuel      = "low_fuel"
	FuelRange    = "fuel_range"
	EngineHot    = "engine_hot"
	CoolantHigh  = "coolant_high"
	EngineDamage = "engine_damage"
	TireWorn     = "tire_worn"
	TireCritical = "tire_critical"
)

// Limits of the warnings.
const (
	lowFuelPercent = 15
	coolantHighC   = 100 // our own early warning; the game does not document when it reports overheating
	engineDamage   = 0.5
	tireWorn       = 0.7
	tireCritical   = 0.9
	reserve        = 1.1 // the way to the destination plus some more
	minUseM        = 2000
)

// Warning is one message. Severity is "warning" or "critical".
type Warning struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// Range estimates how far the fuel lasts at the consumption of the current trip. It is nil
// without a level, or when the trip is too short for an estimate.
func Range(s *protocol.Sample, usedL, usedKwh, distanceM *float64) *float64 {
	level, used := s.FuelL, usedL
	if s.EnergyKwh != nil {
		level, used = s.EnergyKwh, usedKwh
	}
	if level == nil || used == nil || distanceM == nil || *distanceM < minUseM || *used <= 0 {
		return nil
	}
	return protocol.Ptr(*level / *used * *distanceM)
}

// Check returns the warnings for the current state, the most important first.
func Check(s *protocol.Sample, rangeM *float64) []Warning {
	out := []Warning{}
	add := func(kind, severity, format string, args ...any) {
		out = append(out, Warning{kind, severity, fmt.Sprintf(format, args...)})
	}
	if s.EngineOverheated != nil && *s.EngineOverheated {
		if s.CoolantTempC != nil {
			add(EngineHot, "critical", "The engine is overheating: %.0f °C.", *s.CoolantTempC)
		} else {
			add(EngineHot, "critical", "The engine is overheating.")
		}
	} else if s.CoolantTempC != nil && *s.CoolantTempC >= coolantHighC {
		add(CoolantHigh, "warning", "The coolant is getting hot: %.0f °C.", *s.CoolantTempC)
	}
	worst := 0.0
	for _, w := range s.Wheels {
		worst = max(worst, w.Damage)
	}
	switch {
	case worst >= tireCritical:
		add(TireCritical, "critical", "A tyre is almost finished: %.0f %% worn.", worst*100)
	case worst >= tireWorn:
		add(TireWorn, "warning", "A tyre is %.0f %% worn.", worst*100)
	}
	if rangeM != nil && s.DestinationDistanceM != nil && *s.DestinationDistanceM > 0 && *rangeM < *s.DestinationDistanceM*reserve {
		add(FuelRange, "warning", "The fuel lasts for about %.0f km, but the destination is %.0f km away.", *rangeM/1000, *s.DestinationDistanceM/1000)
	}
	if s.FuelPercent != nil && *s.FuelPercent < lowFuelPercent {
		add(LowFuel, "warning", "Fuel is at %.0f %%.", *s.FuelPercent)
	}
	if s.EngineDamage != nil && *s.EngineDamage >= engineDamage {
		add(EngineDamage, "warning", "The engine is damaged: %.0f %%.", *s.EngineDamage*100)
	}
	return out
}
