package routing

import (
	"cmp"
	"encoding/json"
	"math"
	"net/http"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	turnAheadM   = 20.0 // over which way the direction before and after a junction is measured
	turnMinDeg   = 35.0
	turnBackDeg  = 150.0
	turnTogether = 15.0 // two junctions so close to each other are one turn
	nearestTried = 8
)

// Turn is an instruction at a junction. Curves without a junction have none.
type Turn struct {
	AtM float64 `json:"atM"` // from the start of the way
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	To  string  `json:"to"` // left, right or back
}

// Way leads to a place. Without a known road it is a straight line.
type Way struct {
	Name    string       `json:"name"`
	X       float64      `json:"x"`
	Y       float64      `json:"y"`
	LengthM float64      `json:"lengthM"`
	Road    bool         `json:"road"`
	Path    [][2]float64 `json:"path"`
	Turns   []Turn       `json:"turns"`
	// Seconds is how long earlier drives took on these roads. It is nil when too little has
	// been driven. Times are the seconds at every point of the path.
	Seconds *float64  `json:"seconds"`
	Times   []float64 `json:"times,omitempty"`
	// Measured is the part of the way, from 0 to 1, on which somebody has driven before.
	Measured float64 `json:"measured"`
}

// clock adds the time that the way takes. A straight line is no way, so it has no time.
func (w *Way) clock(s *Speeds, who Who) {
	if !w.Road {
		return
	}
	if times, known := s.Along(w.Path, who); times != nil {
		// The length of a road can be longer than its drawn line.
		drawn := 0.0
		for i := 1; i < len(w.Path); i++ {
			drawn += math.Hypot(w.Path[i][0]-w.Path[i-1][0], w.Path[i][1]-w.Path[i-1][1])
		}
		if drawn > 0 && w.LengthM > drawn {
			for i := range times {
				times[i] = units.Round(times[i]*w.LengthM/drawn, 1)
			}
		}
		w.Seconds, w.Times, w.Measured = &times[len(times)-1], times, known
	}
}

// Turns lists where a path leaves the direction of its road.
func (g *Graph) Turns(p *Path) []Turn {
	out := []Turn{}
	along := make([]float64, len(p.Coordinates))
	for i := 1; i < len(along); i++ {
		a, b := p.Coordinates[i-1], p.Coordinates[i]
		along[i] = along[i-1] + math.Hypot(b[0]-a[0], b[1]-a[1])
	}
	// at returns the place on the path at a distance from its start.
	at := func(m float64) [2]float64 {
		i, _ := slices.BinarySearch(along, m)
		i = min(max(i, 1), len(along)-1)
		a, b, l := p.Coordinates[i-1], p.Coordinates[i], along[i]-along[i-1]
		if l <= 0 {
			return b
		}
		t := min(max((m-along[i-1])/l, 0), 1)
		return [2]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t}
	}
	for i, n := range p.nodes {
		here, m := p.Coordinates[i+1], along[i+1] // the first coordinate is the start itself
		if g.degree[n] < 3 {
			continue
		}
		before, after := at(m-turnAheadM), at(m+turnAheadM)
		if before == here || after == here {
			continue
		}
		d := math.Atan2(after[1]-here[1], after[0]-here[0]) - math.Atan2(here[1]-before[1], here[0]-before[0])
		d = math.Mod(d*180/math.Pi+540, 360) - 180 // Y grows to the south, so clockwise is positive
		if math.Abs(d) < turnMinDeg || (len(out) > 0 && m-out[len(out)-1].AtM < turnTogether) {
			continue
		}
		t := Turn{AtM: m, X: here[0], Y: here[1], To: "right"}
		if d < 0 {
			t.To = "left"
		}
		if math.Abs(d) > turnBackDeg {
			t.To = "back"
		}
		out = append(out, t)
	}
	return out
}

// networks returns the known roads of an organization: imported ones first, then driven ones.
func networks(app core.App, company string) ([]*Graph, error) {
	var out []*Graph
	if r, err := app.FindRecordsByFilter("route_graphs", "company = {:c}", "-created", 1, 0, dbx.Params{"c": company}); err == nil && len(r) > 0 {
		g, err := loadGraph(app, r[0])
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	driven, err := loadDriven(app, company)
	if err != nil {
		return nil, err
	}
	if driven != nil {
		out = append(out, driven)
	}
	return out, nil
}

// lead finds the way by the first network that connects both places.
func lead(graphs []*Graph, from, to Stop) Way {
	w := Way{Name: to.Label, X: to.X, Y: to.Y, LengthM: math.Hypot(to.X-from.X, to.Y-from.Y), Path: [][2]float64{{from.X, from.Y}, {to.X, to.Y}}, Turns: []Turn{}}
	for _, g := range graphs {
		a, b := g.Snap(from.X, from.Y), g.Snap(to.X, to.Y)
		if a.DistM > siteSnapM || b.DistM > siteSnapM {
			continue
		}
		if p, err := g.ShortestPath(a, b, false); err == nil {
			w.LengthM, w.Road, w.Path, w.Turns = p.LengthM, true, p.Coordinates, g.Turns(p)
			break
		}
	}
	return w
}

// placesOf returns the points of interest of a kind, from the imported world and from the
// places that the organization has entered itself.
func placesOf(app core.App, company, kind string) []Stop {
	var out []Stop
	if w, err := app.FindRecordsByFilter("worlds", "company = {:c}", "-created", 1, 0, dbx.Params{"c": company}); err == nil && len(w) > 0 {
		var data struct {
			Places []struct {
				Kind, Name string
				X, Y       float64
			}
		}
		if json.Unmarshal([]byte(w[0].GetString("data")), &data) == nil {
			for _, p := range data.Places {
				if p.Kind == kind {
					out = append(out, Stop{X: p.X, Y: p.Y, Label: p.Name})
				}
			}
		}
	}
	if own, err := app.FindRecordsByFilter("map_points", "company = {:c} && type = {:k}", "", 500, 0, dbx.Params{"c": company, "k": kind}); err == nil {
		for _, p := range own {
			out = append(out, Stop{X: p.GetFloat("x"), Y: p.GetFloat("y"), Label: p.GetString("label")})
		}
	}
	return out
}

// PlaceNear returns the name of the closest place of one of the kinds, or "" when none is
// near enough.
func PlaceNear(app core.App, company string, x, y, within float64, kinds ...string) (name string) {
	for _, kind := range kinds {
		for _, p := range placesOf(app, company, kind) {
			if d := math.Hypot(p.X-x, p.Y-y); d <= within {
				within, name = d, p.Label
			}
		}
	}
	return name
}

// nearest finds the place with the shortest way, which is often not the one that is
// closest in a straight line.
func nearest(graphs []*Graph, from Stop, places []Stop) *Way {
	straight := func(s Stop) float64 { return math.Hypot(s.X-from.X, s.Y-from.Y) }
	slices.SortFunc(places, func(a, b Stop) int { return cmp.Compare(straight(a), straight(b)) })
	var best *Way
	for _, p := range places[:min(len(places), nearestTried)] {
		if best != nil && best.Road && best.LengthM <= straight(p) {
			break // no way is shorter than the straight line
		}
		w := lead(graphs, from, p)
		if best == nil || (w.Road && !best.Road) || (w.Road == best.Road && w.LengthM < best.LengthM) {
			best = &w
		}
	}
	return best
}

type navigation struct {
	Company string `json:"company"`
	From    Stop   `json:"from"`
	// To is the destination, or Nearest the kind of the wanted place.
	To      *Stop  `json:"to"`
	Nearest string `json:"nearest"`
	// Driver is whose drives say how long it takes. Empty means the person who asks.
	Driver string `json:"driver"`
}

// navigate calculates a way. The position is only used for the answer and never stored,
// because the driver may hide it.
func navigate(e *core.RequestEvent, company, driver string, in *navigation) error {
	stops := []Stop{in.From}
	if in.To != nil {
		stops = append(stops, *in.To)
	}
	if err := validateStops(stops); err != nil {
		return err
	}
	if (in.To == nil) == (in.Nearest == "") || (in.Nearest != "" && in.Nearest != "fuel" && in.Nearest != "charger") {
		return kit.BadRequest("Name a destination, or fuel or charger as the nearest place.")
	}
	graphs, err := networks(e.App, company)
	if err != nil {
		return err
	}
	var way *Way
	if in.To != nil {
		w := lead(graphs, in.From, *in.To)
		way = &w
	} else {
		way = nearest(graphs, in.From, placesOf(e.App, company, in.Nearest))
	}
	if way != nil {
		speeds, err := loadSpeeds(e.App, company)
		if err != nil {
			return err
		}
		way.clock(speeds, whoDrives(e.App, company, driver))
	}
	return e.JSON(http.StatusOK, map[string]any{"way": way})
}

// result is one measured distance.
type result struct {
	M        float64  `json:"m"`
	Road     bool     `json:"road"`
	Seconds  *float64 `json:"seconds"` // nil when it is not known
	Measured float64  `json:"measured"`
}

const maxPairs = 100

// measure measures several distances at once: by imported roads, else by driven ones,
// else in a straight line.
func measure(e *core.RequestEvent, company, driver string, in *pairsInput) error {
	pairs := in.Pairs
	if len(pairs) > maxPairs {
		return kit.BadRequest("At most 100 distances can be measured at once.")
	}
	if len(in.Loaded) > 0 && len(in.Loaded) != len(pairs) {
		return kit.BadRequest("Say for every distance whether the vehicle is loaded, or for none.")
	}
	graphs, err := networks(e.App, company)
	if err != nil {
		return err
	}
	speeds, err := loadSpeeds(e.App, company)
	if err != nil {
		return err
	}
	who := whoDrives(e.App, company, driver)
	out := make([]result, len(pairs))
	for i, p := range pairs {
		stops := []Stop{{X: p[0], Y: p[1]}, {X: p[2], Y: p[3]}}
		if err := validateStops(stops); err != nil {
			return err
		}
		w := lead(graphs, stops[0], stops[1])
		if len(in.Loaded) > 0 {
			who.Load = WithoutCargo
			if in.Loaded[i] {
				who.Load = WithCargo
			}
		}
		w.clock(speeds, who)
		out[i] = result{w.LengthM, w.Road, w.Seconds, w.Measured}
	}
	return e.JSON(http.StatusOK, map[string]any{"distances": out})
}

type pairsInput struct {
	Company string       `json:"company"`
	Pairs   [][4]float64 `json:"pairs"` // x1, y1, x2, y2
	// Loaded says for every pair whether the vehicle carries cargo there. Without it, the
	// current load counts.
	Loaded []bool `json:"loaded"`
}

func registerNavigation(se *core.ServeEvent, agents *pairing.Service, limit *kit.Limiter) {
	g := se.Router.Group(kit.Prefix)
	g.POST("/navigation", kit.Handle(func(e *core.RequestEvent) error {
		var in navigation
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		user, _, err := kit.Require(e, in.Company)
		if err != nil {
			return err
		}
		if !limit.Allow(user.Id) {
			return kit.ErrRateLimited
		}
		driver := user.Id
		if in.Driver != "" {
			driver = in.Driver // a second screen may show another member
		}
		return navigate(e, in.Company, driver, &in)
	})).BindFunc(kit.NoActivityLog())
	g.POST("/routes/distances", kit.Handle(func(e *core.RequestEvent) error {
		var in pairsInput
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		user, _, err := kit.Require(e, in.Company)
		if err != nil {
			return err
		}
		if !limit.Allow(user.Id) {
			return kit.ErrRateLimited
		}
		return measure(e, in.Company, user.Id, &in)
	})).BindFunc(kit.NoActivityLog())
	// The Windows app asks for its user. The organization follows from its access.
	agent := func(f func(e *core.RequestEvent, company, driver string) error) func(*core.RequestEvent) error {
		return kit.Handle(func(e *core.RequestEvent) error {
			a, err := agents.Authenticate(e)
			if err != nil {
				return err
			}
			if !limit.Allow(a.Record.Id) {
				return kit.ErrRateLimited
			}
			return f(e, a.Company.Id, a.Record.GetString("registeredBy"))
		})
	}
	g.POST("/agents/navigation", agent(func(e *core.RequestEvent, company, driver string) error {
		var in navigation
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		return navigate(e, company, driver, &in)
	})).BindFunc(kit.NoActivityLog())
	g.POST("/agents/distances", agent(func(e *core.RequestEvent, company, driver string) error {
		var in pairsInput
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		return measure(e, company, driver, &in)
	})).BindFunc(kit.NoActivityLog())
}
