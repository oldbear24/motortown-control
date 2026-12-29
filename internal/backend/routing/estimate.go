package routing

import (
	"errors"
	"math"
)

// Stop is one ordered stop in game metres.
type Stop struct {
	X            float64 `json:"x"`
	Y            float64 `json:"y"`
	Label        string  `json:"label"`
	DwellSeconds float64 `json:"dwellSeconds"`
	Action       string  `json:"action"`
	Point        string  `json:"point"`
	// Cargo is what is loaded or unloaded, by its ID in an imported world.
	Cargo  string   `json:"cargo"`
	Amount *float64 `json:"amount"`
}

// Assumptions are entered by the user. nil means that no assumption was made; there are
// no hidden defaults, and no payment is ever taken from the game.
type Assumptions struct {
	AverageSpeedKmh   *float64 `json:"averageSpeedKmh"`
	LoadingMinutes    *float64 `json:"loadingMinutes"`
	TurnaroundMinutes *float64 `json:"turnaroundMinutes"`
	RevenuePerCycle   *float64 `json:"revenuePerCycle"`
	CostPerHour       *float64 `json:"costPerHour"`
}

// Validate checks the ranges.
func (a *Assumptions) Validate() error {
	for _, c := range []struct {
		v        *float64
		min, max float64
		msg      string
	}{
		{a.AverageSpeedKmh, 1, 500, "The average speed must be between 1 and 500 km/h."},
		{a.LoadingMinutes, 0, 10_000, "The loading time is out of range."},
		{a.TurnaroundMinutes, 0, 10_000, "The turnaround time is out of range."},
		{a.RevenuePerCycle, 0, 1e12, "The revenue is out of range."},
		{a.CostPerHour, 0, 1e12, "The hourly cost is out of range."},
	} {
		if c.v != nil && (math.IsNaN(*c.v) || *c.v < c.min || *c.v > c.max) {
			return errors.New(c.msg)
		}
	}
	return nil
}

// Methods of a leg.
const (
	MethodStraight = "straight_line" // lower bound, not a road
	MethodRoad     = "road_graph"
	MethodNone     = "unavailable"
)

// Leg connects two consecutive stops.
type Leg struct {
	From        int          `json:"from"` // stop indexes
	To          int          `json:"to"`
	Method      string       `json:"method"`
	LengthM     *float64     `json:"lengthM"`
	Seconds     *float64     `json:"seconds"`
	SnapFromM   *float64     `json:"snapFromM"`
	SnapToM     *float64     `json:"snapToM"`
	Problem     string       `json:"problem,omitempty"`
	Coordinates [][2]float64 `json:"coordinates"`
	// Measured is the part of the way on which somebody has driven before. It is set when the
	// time comes from drives and not from an assumption or the speeds of an imported network.
	Measured *float64 `json:"measured,omitempty"`
}

// Preview is a complete estimate. Any total is nil when one of its parts is unknown.
type Preview struct {
	Legs         []Leg    `json:"legs"`
	RoadRoute    bool     `json:"roadRoute"` // true only if every leg follows the road graph
	LengthM      *float64 `json:"lengthM"`
	TravelS      *float64 `json:"travelS"`
	CycleMinutes *float64 `json:"cycleMinutes"`
	GrossPerHour *float64 `json:"grossPerHour"`
	NetPerHour   *float64 `json:"netPerHour"`
}

// Build calculates legs and estimates. graph may be nil. Points further than snapM from
// the graph are reported instead of being attached to a distant road. With fallback, legs
// without a known road are straight lines, because the network is still growing.
// speeds may be nil. They are used when the user has made no assumption of their own.
func Build(stops []Stop, loop bool, graph *Graph, byTime bool, snapM float64, fallback bool, a Assumptions, speeds *Speeds) Preview {
	var p Preview
	n := len(stops)
	legs := n - 1
	if loop && n > 1 {
		legs = n
	}
	for i := range max(legs, 0) {
		leg := buildLeg(stops, i, (i+1)%n, graph, byTime, snapM, a)
		if fallback && leg.Method == MethodNone {
			leg = buildLeg(stops, i, (i+1)%n, nil, false, snapM, a)
			leg.Problem = "not_driven_yet"
		}
		if leg.Method == MethodRoad && a.AverageSpeedKmh == nil {
			way := Way{Road: true, LengthM: *leg.LengthM, Path: leg.Coordinates}
			if way.clock(speeds, Who{}); way.Seconds != nil {
				leg.Seconds, leg.Measured = way.Seconds, &way.Measured
			}
		}
		p.Legs = append(p.Legs, leg)
	}
	if len(p.Legs) == 0 {
		return p
	}
	length, travel, known, timed := 0.0, 0.0, true, true
	p.RoadRoute = true
	for _, l := range p.Legs {
		p.RoadRoute = p.RoadRoute && l.Method == MethodRoad
		if l.LengthM == nil {
			known = false
		} else {
			length += *l.LengthM
		}
		if l.Seconds == nil {
			timed = false
		} else {
			travel += *l.Seconds
		}
	}
	if known {
		p.LengthM = &length
	}
	if !timed {
		return p
	}
	p.TravelS = &travel
	cycle := travel / 60
	for _, s := range stops {
		cycle += s.DwellSeconds / 60
	}
	cycle += value(a.LoadingMinutes) + value(a.TurnaroundMinutes)
	p.CycleMinutes = &cycle
	if a.RevenuePerCycle != nil && cycle > 0 {
		gross := *a.RevenuePerCycle * 60 / cycle
		p.GrossPerHour = &gross
		if a.CostPerHour != nil {
			net := gross - *a.CostPerHour
			p.NetPerHour = &net
		}
	}
	return p
}

func value(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func buildLeg(stops []Stop, from, to int, g *Graph, byTime bool, snapM float64, a Assumptions) Leg {
	s, e := stops[from], stops[to]
	leg := Leg{From: from, To: to, Method: MethodStraight, Coordinates: [][2]float64{{s.X, s.Y}, {e.X, e.Y}}}
	if g == nil {
		d := math.Hypot(s.X-e.X, s.Y-e.Y)
		leg.LengthM = &d
		leg.Seconds = travelTime(d, a.AverageSpeedKmh)
		return leg
	}
	start, end := g.Snap(s.X, s.Y), g.Snap(e.X, e.Y)
	leg.SnapFromM, leg.SnapToM = &start.DistM, &end.DistM
	fail := func(problem string) Leg {
		leg.Method, leg.Problem, leg.Coordinates = MethodNone, problem, nil
		return leg
	}
	if start.DistM > snapM || end.DistM > snapM {
		return fail("stop_too_far_from_road")
	}
	path, err := g.ShortestPath(start, end, byTime && g.Timed)
	if err != nil {
		return fail("no_road_connection")
	}
	leg.Method, leg.LengthM = MethodRoad, &path.LengthM
	leg.Seconds = path.Seconds
	if a.AverageSpeedKmh != nil { // the user's own assumption wins
		leg.Seconds = travelTime(path.LengthM, a.AverageSpeedKmh)
	}
	leg.Coordinates = path.Coordinates
	return leg
}

func travelTime(m float64, kmh *float64) *float64 {
	if kmh == nil {
		return nil
	}
	s := m / (*kmh / 3.6)
	return &s
}
