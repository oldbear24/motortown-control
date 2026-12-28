package routing

import (
	"errors"
	"math"
	"testing"

	"github.com/oldbear24/motortown-control/data/demo"
)

const square = `{"nodes":[{"id":"a","x":0,"y":0},{"id":"b","x":100,"y":0},{"id":"c","x":100,"y":100},{"id":"d","x":0,"y":100},{"id":"island","x":900,"y":900},{"id":"isle","x":950,"y":900}],
"edges":[{"from":"a","to":"b","speedKmh":36,"twoWay":true},{"from":"b","to":"c","speedKmh":36},{"from":"c","to":"d","speedKmh":36},{"from":"d","to":"a","speedKmh":36},
{"from":"a","to":"c","lengthM":150,"speedKmh":9},{"from":"island","to":"isle","speedKmh":36,"twoWay":true}]}`

func graph(t *testing.T, raw string) *Graph {
	t.Helper()
	g, err := ParseGraph([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func f(v float64) *float64 { return &v }

func TestShortestPath(t *testing.T) {
	g := graph(t, square)
	at := func(x, y float64) Snap { return g.Snap(x, y) }
	p, err := g.ShortestPath(at(0, 0), at(100, 100), false)
	if err != nil || p.LengthM != 150 {
		t.Fatalf("shortest: %+v %v", p, err)
	}
	p, err = g.ShortestPath(at(0, 0), at(100, 100), true)
	if err != nil || p.LengthM != 200 || math.Abs(*p.Seconds-20) > 1e-9 {
		t.Fatalf("fastest: %+v %v", p, err)
	}
	if p, err = g.ShortestPath(at(100, 100), at(100, 0), false); err != nil || p.LengthM != 300 { // one-way: c-d-a-b
		t.Fatalf("directed: %+v %v", p, err)
	}
	if _, err = g.ShortestPath(at(0, 0), at(900, 900), false); !errors.Is(err, ErrDisconnected) {
		t.Fatalf("disconnected: %v", err)
	}
}

func TestSnapsAlongRoads(t *testing.T) {
	g := graph(t, square)
	s := g.Snap(100, 40) // the middle of the one-way road from b to c
	if s.DistM > 1e-9 {
		t.Fatalf("%+v", s)
	}
	near := g.Snap(110, 60)
	if math.Abs(near.DistM-10) > 1e-9 || near.X != 100 || near.Y != 60 {
		t.Fatalf("%+v", near)
	}
	if p, err := g.ShortestPath(s, near, false); err != nil || math.Abs(p.LengthM-20) > 1e-9 || len(p.Coordinates) != 2 {
		t.Fatalf("along the road: %+v %v", p, err)
	}
	// Against the one-way direction it is the long way round: 40 to c, c-d, d-a, a-b, 40.
	if p, err := g.ShortestPath(near, s, false); err != nil || math.Abs(p.LengthM-380) > 1e-9 {
		t.Fatalf("around: %+v %v", p, err)
	}
	two := g.Snap(70, 0) // a road in both directions
	if p, err := g.ShortestPath(two, g.Snap(20, 0), false); err != nil || math.Abs(p.LengthM-50) > 1e-9 {
		t.Fatalf("backwards on a two-way road: %+v %v", p, err)
	}
	if p, err := g.ShortestPath(two, two, false); err != nil || p.LengthM != 0 {
		t.Fatalf("same place: %+v %v", p, err)
	}
}

// A* must find the same lengths as an exhaustive search.
func TestShortestPathMatchesBruteForce(t *testing.T) {
	g := graph(t, string(demo.Roads))
	n := len(g.Nodes)
	d := make([][]float64, n)
	for i := range d {
		d[i] = make([]float64, n)
		for j := range d[i] {
			if i != j {
				d[i][j] = math.Inf(1)
			}
		}
		for _, l := range g.links[i] {
			d[i][l.to] = math.Min(d[i][l.to], l.lengthM)
		}
	}
	for k := range n {
		for i := range n {
			for j := range n {
				d[i][j] = math.Min(d[i][j], d[i][k]+d[k][j])
			}
		}
	}
	for i := 0; i < n; i += 7 {
		for j := 0; j < n; j += 5 {
			p, err := g.ShortestPath(g.Snap(g.Nodes[i].X, g.Nodes[i].Y), g.Snap(g.Nodes[j].X, g.Nodes[j].Y), false)
			if err != nil || math.Abs(p.LengthM-d[i][j]) > 1e-6 {
				t.Fatalf("%s to %s: %v, want %v (%v)", g.Nodes[i].ID, g.Nodes[j].ID, p, d[i][j], err)
			}
		}
	}
}

func TestParseGraphRejects(t *testing.T) {
	for name, raw := range map[string]string{
		"syntax":       `{`,
		"empty":        `{"nodes":[],"edges":[]}`,
		"unknown node": `{"nodes":[{"id":"a"},{"id":"b","x":1}],"edges":[{"from":"a","to":"z"}]}`,
		"duplicate":    `{"nodes":[{"id":"a"},{"id":"a","x":1}],"edges":[{"from":"a","to":"a"}]}`,
		"too short":    `{"nodes":[{"id":"a"},{"id":"b","x":100}],"edges":[{"from":"a","to":"b","lengthM":5}]}`,
		"bad speed":    `{"nodes":[{"id":"a"},{"id":"b","x":100}],"edges":[{"from":"a","to":"b","speedKmh":0}]}`,
	} {
		if _, err := ParseGraph([]byte(raw)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStraightLineIsNeverARoad(t *testing.T) {
	stops := []Stop{{X: 0, Y: 0}, {X: 3000, Y: 4000, DwellSeconds: 60}}
	p := Build(stops, false, nil, false, 75, Assumptions{})
	if p.RoadRoute || p.Legs[0].Method != MethodStraight || *p.LengthM != 5000 {
		t.Fatalf("%+v", p)
	}
	if p.TravelS != nil || p.CycleMinutes != nil || p.GrossPerHour != nil {
		t.Fatal("no time may be claimed without a speed assumption")
	}
}

func TestDisconnectedAndDistantStops(t *testing.T) {
	g := graph(t, square)
	p := Build([]Stop{{X: 1, Y: 1}, {X: 900, Y: 900}}, false, g, false, 75, Assumptions{AverageSpeedKmh: f(50)})
	if p.RoadRoute || p.LengthM != nil || p.TravelS != nil || p.Legs[0].Problem != "no_road_connection" || p.Legs[0].Coordinates != nil {
		t.Fatalf("%+v", p)
	}
	p = Build([]Stop{{X: 1, Y: 1}, {X: 400, Y: 400}}, false, g, false, 75, Assumptions{})
	if p.Legs[0].Problem != "stop_too_far_from_road" || *p.Legs[0].SnapToM < 300 {
		t.Fatalf("%+v", p.Legs[0])
	}
}

func TestLoopAndProfit(t *testing.T) {
	g := graph(t, square)
	stops := []Stop{{X: 0, Y: 0, DwellSeconds: 60}, {X: 100, Y: 100, DwellSeconds: 120}}
	p := Build(stops, true, g, true, 75, Assumptions{LoadingMinutes: f(5), TurnaroundMinutes: f(1), RevenuePerCycle: f(1000), CostPerHour: f(500)})
	if len(p.Legs) != 2 || !p.RoadRoute || *p.LengthM != 400 {
		t.Fatalf("%+v", p)
	}
	cycle := 40.0/60 + 3 + 6
	if math.Abs(*p.CycleMinutes-cycle) > 1e-9 || math.Abs(*p.GrossPerHour-60000/cycle) > 1e-6 || math.Abs(*p.NetPerHour-(60000/cycle-500)) > 1e-6 {
		t.Fatalf("cycle %v gross %v net %v", *p.CycleMinutes, *p.GrossPerHour, *p.NetPerHour)
	}
	p = Build(stops, true, g, true, 75, Assumptions{RevenuePerCycle: f(1000)})
	if p.NetPerHour != nil {
		t.Fatal("net earnings need a cost")
	}
}

func TestCalibrate(t *testing.T) {
	truth := Transform{A: 2, B: 0.5, C: -1000, D: -0.5, E: 2, F: 300}
	at := func(px, py float64) ControlPoint {
		x, y := truth.Apply(px, py)
		return ControlPoint{px, py, x, y}
	}
	check := func(name string, pts []ControlPoint, state string) *float64 {
		t.Helper()
		got, residual, s, err := Calibrate(pts)
		if err != nil || s != state {
			t.Fatalf("%s: %v %v", name, s, err)
		}
		x, y := got.Apply(777, 333)
		wx, wy := truth.Apply(777, 333)
		if math.Hypot(x-wx, y-wy) > 1e-6 {
			t.Fatalf("%s: got %v,%v want %v,%v", name, x, y, wx, wy)
		}
		return residual
	}
	three := []ControlPoint{at(0, 0), at(1000, 0), at(0, 1000)}
	if check("two", three[:2], CalibrationApproximate) != nil || check("three", three, CalibrationApproximate) != nil {
		t.Fatal("an exact fit must not claim a residual")
	}
	if r := check("four", append(three, at(900, 800)), CalibrationValidated); r == nil || *r > 1e-6 {
		t.Fatalf("residual %v", r)
	}
	wrong := at(900, 800)
	wrong.X += 100
	if _, r, _, err := Calibrate(append(three, wrong)); err != nil || r == nil || *r < 10 {
		t.Fatalf("a wrong point must show up in the residual: %v %v", r, err)
	}
	for name, pts := range map[string][]ControlPoint{
		"none": nil, "one": three[:1], "same point": {at(5, 5), at(5, 5)}, "line": {at(0, 0), at(10, 10), at(500, 500)},
	} {
		if _, _, s, err := Calibrate(pts); err == nil || s != CalibrationNone {
			t.Errorf("%s: expected an error", name)
		}
	}
}
