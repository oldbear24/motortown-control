package routing

import (
	"math"
	"net/http"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// Driven is the name of the road network that members have driven.
const Driven = "driven"

const (
	mergeM   = 6.0  // two lanes of one road
	bridgeM  = 20.0 // an open end next to a road that was driven before
	rebuild  = time.Minute
	maxPairs = 100
)

type drivenGraph struct {
	pieces, last int64
	built        time.Time
	graph        *Graph
}

// Network turns driven pieces (x1, y1, x2, y2) into a graph. Its roads can be used in both
// directions, because the pieces do not tell which one is allowed. The height is not known
// either, so a bridge looks like a crossing.
func Network(lines [][4]float64) *Graph {
	if len(lines) == 0 {
		return nil
	}
	g := &Graph{}
	cells := map[[2]int][]int{}
	cell := func(x, y, size float64) [2]int { return [2]int{int(math.Floor(x / size)), int(math.Floor(y / size))} }
	node := func(x, y float64) int {
		c, best, near := cell(x, y, mergeM), -1, mergeM
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, n := range cells[[2]int{c[0] + dx, c[1] + dy}] {
					if d := math.Hypot(g.Nodes[n].X-x, g.Nodes[n].Y-y); d < near {
						best, near = n, d
					}
				}
			}
		}
		if best >= 0 {
			return best
		}
		g.Nodes, g.links = append(g.Nodes, Node{X: x, Y: y}), append(g.links, nil)
		cells[c] = append(cells[c], len(g.Nodes)-1)
		return len(g.Nodes) - 1
	}
	connect := func(a, b int) {
		if a == b || g.link(a, b) != nil {
			return
		}
		l := math.Hypot(g.Nodes[a].X-g.Nodes[b].X, g.Nodes[a].Y-g.Nodes[b].Y)
		g.links[a], g.links[b] = append(g.links[a], link{to: b, lengthM: l}), append(g.links[b], link{to: a, lengthM: l})
		g.segments = append(g.segments, [2]int{min(a, b), max(a, b)})
		g.Edges += 2
	}
	for _, l := range lines {
		connect(node(l[0], l[1]), node(l[2], l[3]))
	}
	// A road that joins a known one ends a few metres before it, because the cell of the
	// known road had its piece already.
	wide := map[[2]int][]int{}
	for i, n := range g.Nodes {
		c := cell(n.X, n.Y, bridgeM)
		wide[c] = append(wide[c], i)
	}
	for i, n := range g.Nodes {
		if len(g.links[i]) != 1 {
			continue
		}
		before := g.Nodes[g.links[i][0].to]
		c, best, near := cell(n.X, n.Y, bridgeM), -1, bridgeM
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for _, k := range wide[[2]int{c[0] + dx, c[1] + dy}] {
					o := g.Nodes[k]
					ahead := (n.X-before.X)*(o.X-n.X)+(n.Y-before.Y)*(o.Y-n.Y) >= 0 // never back along the same road
					if d := math.Hypot(o.X-n.X, o.Y-n.Y); k != i && d < near && ahead && g.link(i, k) == nil {
						best, near = k, d
					}
				}
			}
		}
		if best >= 0 {
			connect(i, best)
		}
	}
	return g
}

// loadDriven returns the network of an organization, or nil when nobody has driven yet.
func loadDriven(app core.App, company string) (*Graph, error) {
	var now struct {
		N    int64 `db:"n"`
		Last int64 `db:"last"`
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) AS n, COALESCE(MAX(rowid), 0) AS last FROM {{driven_roads}} WHERE [[company]] = {:c}`).Bind(dbx.Params{"c": company}).One(&now); err != nil {
		return nil, err
	}
	key := "motortown.driven." + company
	old, ok := app.Store().Get(key).(drivenGraph)
	same := ok && old.pieces == now.N && old.last == now.Last
	// While somebody drives, the network changes every few seconds. Cleared roads count at once.
	if same || (ok && old.graph != nil && now.N >= old.pieces && time.Since(old.built) < rebuild) {
		return old.graph, nil
	}
	var rows []struct {
		PX float64 `db:"px"`
		PY float64 `db:"py"`
		X  float64 `db:"x"`
		Y  float64 `db:"y"`
	}
	if err := app.DB().NewQuery(`SELECT [[px]], [[py]], [[x]], [[y]] FROM {{driven_roads}} WHERE [[company]] = {:c} ORDER BY rowid`).Bind(dbx.Params{"c": company}).All(&rows); err != nil {
		return nil, err
	}
	lines := make([][4]float64, len(rows))
	for i, r := range rows {
		lines[i] = [4]float64{r.PX, r.PY, r.X, r.Y}
	}
	g := Network(lines)
	app.Store().Set(key, drivenGraph{now.N, now.Last, time.Now(), g})
	return g, nil
}

// distances measures several transports at once: by imported roads, else by driven ones,
// else in a straight line.
func distances(e *core.RequestEvent) error {
	var in struct {
		Company string       `json:"company"`
		Pairs   [][4]float64 `json:"pairs"` // x1, y1, x2, y2
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	if _, _, err := kit.Require(e, in.Company); err != nil {
		return err
	}
	if len(in.Pairs) > maxPairs {
		return kit.BadRequest("At most 100 distances can be measured at once.")
	}
	var graphs []*Graph
	if r, err := e.App.FindRecordsByFilter("route_graphs", "company = {:c}", "-created", 1, 0, dbx.Params{"c": in.Company}); err == nil && len(r) > 0 {
		g, err := loadGraph(e.App, r[0])
		if err != nil {
			return err
		}
		graphs = append(graphs, g)
	}
	driven, err := loadDriven(e.App, in.Company)
	if err != nil {
		return err
	}
	if driven != nil {
		graphs = append(graphs, driven)
	}
	type result struct {
		M    float64 `json:"m"`
		Road bool    `json:"road"`
	}
	out := make([]result, len(in.Pairs))
	for i, p := range in.Pairs {
		stops := []Stop{{X: p[0], Y: p[1]}, {X: p[2], Y: p[3]}}
		if err := validateStops(stops); err != nil {
			return err
		}
		out[i] = result{M: math.Hypot(p[2]-p[0], p[3]-p[1])}
		for _, g := range graphs {
			if l := buildLeg(stops, 0, 1, g, false, siteSnapM, Assumptions{}); l.Method == MethodRoad {
				out[i] = result{M: *l.LengthM, Road: true}
				break
			}
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"distances": out})
}
