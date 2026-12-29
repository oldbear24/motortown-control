// Package routing plans routes on user-provided road graphs and calibrates maps.
package routing

import (
	"container/heap"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
)

// Limits of an imported graph.
const (
	maxNodes = 100_000
	maxEdges = 400_000
)

// Node is an intersection in game metres.
type Node struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// Edge is a directed road segment. LengthM defaults to the distance between its nodes.
// SpeedKmh is optional: without it, no travel time can be calculated on this edge.
type Edge struct {
	From     string   `json:"from"`
	To       string   `json:"to"`
	LengthM  float64  `json:"lengthM"`
	SpeedKmh *float64 `json:"speedKmh"`
	Class    string   `json:"class,omitempty"`
	TwoWay   bool     `json:"twoWay,omitempty"`
}

type graphFile struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
}

type link struct {
	to      int
	lengthM float64
	seconds float64 // 0 = unknown
}

// Graph is a validated road graph.
type Graph struct {
	Nodes    []Node
	links    [][]link
	segments [][2]int // every connected pair of nodes once
	degree   []int    // number of roads at a node
	Edges    int
	Timed    bool    // every edge has a speed
	maxMs    float64 // fastest edge, for the time heuristic
	Checksum string
}

// ParseGraph validates an uploaded graph.
func ParseGraph(raw []byte) (*Graph, error) {
	var f graphFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, errors.New("the graph is not valid JSON")
	}
	if len(f.Nodes) < 2 || len(f.Nodes) > maxNodes || len(f.Edges) < 1 || len(f.Edges) > maxEdges {
		return nil, fmt.Errorf("a graph needs 2 to %d nodes and 1 to %d edges", maxNodes, maxEdges)
	}
	g := &Graph{Nodes: f.Nodes, links: make([][]link, len(f.Nodes)), Timed: true}
	index := make(map[string]int, len(f.Nodes))
	for i, n := range f.Nodes {
		if _, dup := index[n.ID]; n.ID == "" || dup {
			return nil, fmt.Errorf("node %d has a missing or duplicate id", i)
		}
		if math.Abs(n.X) > 1e7 || math.Abs(n.Y) > 1e7 {
			return nil, fmt.Errorf("node %q is out of range", n.ID)
		}
		index[n.ID] = i
	}
	for i, e := range f.Edges {
		a, okA := index[e.From]
		b, okB := index[e.To]
		if !okA || !okB {
			return nil, fmt.Errorf("edge %d references an unknown node", i)
		}
		straight := math.Hypot(f.Nodes[a].X-f.Nodes[b].X, f.Nodes[a].Y-f.Nodes[b].Y)
		length := e.LengthM
		if length == 0 {
			length = straight
		}
		if length < straight*0.99 || length > 1e6 {
			return nil, fmt.Errorf("edge %d is shorter than the straight line or too long", i)
		}
		l := link{lengthM: length}
		if e.SpeedKmh == nil {
			g.Timed = false
		} else {
			if *e.SpeedKmh <= 0 || *e.SpeedKmh > 500 {
				return nil, fmt.Errorf("edge %d has an invalid speed", i)
			}
			ms := *e.SpeedKmh / 3.6
			l.seconds = length / ms
			g.maxMs = math.Max(g.maxMs, ms)
		}
		l.to = b
		g.links[a] = append(g.links[a], l)
		g.Edges++
		if e.TwoWay {
			l.to = a
			g.links[b] = append(g.links[b], l)
			g.Edges++
		}
	}
	seen := make(map[[2]int]bool, g.Edges)
	for a, links := range g.links {
		for _, l := range links {
			if pair := [2]int{min(a, l.to), max(a, l.to)}; a != l.to && !seen[pair] {
				seen[pair] = true
				g.segments = append(g.segments, pair)
			}
		}
	}
	g.count()
	sum := sha256.Sum256(raw)
	g.Checksum = hex.EncodeToString(sum[:])
	return g, nil
}

// count finds out where roads meet.
func (g *Graph) count() {
	g.degree = make([]int, len(g.Nodes))
	for _, s := range g.segments {
		g.degree[s[0]]++
		g.degree[s[1]]++
	}
}

// Lines returns every road segment once as [x1, y1, x2, y2], for drawing.
func (g *Graph) Lines() [][4]float64 {
	out := make([][4]float64, len(g.segments))
	for i, s := range g.segments {
		a, b := g.Nodes[s[0]], g.Nodes[s[1]]
		out[i] = [4]float64{a.X, a.Y, b.X, b.Y}
	}
	return out
}

// Snap is the closest point on the road network.
type Snap struct {
	a, b  int     // the segment's nodes
	t     float64 // position on the segment, 0 at a and 1 at b
	X, Y  float64
	DistM float64
}

// Snap finds the closest point on any road, not only at intersections.
func (g *Graph) Snap(x, y float64) Snap {
	best := Snap{DistM: math.Inf(1)}
	for _, s := range g.segments {
		a, b := g.Nodes[s[0]], g.Nodes[s[1]]
		dx, dy := b.X-a.X, b.Y-a.Y
		t := 0.0
		if l := dx*dx + dy*dy; l > 0 {
			t = math.Min(1, math.Max(0, ((x-a.X)*dx+(y-a.Y)*dy)/l))
		}
		px, py := a.X+t*dx, a.Y+t*dy
		if d := math.Hypot(px-x, py-y); d < best.DistM {
			best = Snap{s[0], s[1], t, px, py, d}
		}
	}
	return best
}

func (g *Graph) link(from, to int) *link {
	var best *link
	for i := range g.links[from] {
		if l := &g.links[from][i]; l.to == to && (best == nil || l.lengthM < best.lengthM) {
			best = l
		}
	}
	return best
}

// access is a way between a snapped point and a node, along the direction of travel.
type access struct {
	node             int
	lengthM, seconds float64
}

// accesses lists how to leave (or reach) a snapped point. One-way roads are respected.
func (g *Graph) accesses(s Snap, leaving bool) []access {
	const atNode = 1e-9
	var out []access
	add := func(node, from, to int, share float64) {
		if share <= atNode {
			out = append(out, access{node: node})
		} else if l := g.link(from, to); l != nil {
			out = append(out, access{node, l.lengthM * share, l.seconds * share})
		}
	}
	if leaving {
		add(s.a, s.b, s.a, s.t)
		add(s.b, s.a, s.b, 1-s.t)
	} else {
		add(s.a, s.a, s.b, s.t)
		add(s.b, s.b, s.a, 1-s.t)
	}
	return out
}

type item struct {
	node     int
	priority float64
}
type queue []item

func (q queue) Len() int           { return len(q) }
func (q queue) Less(i, j int) bool { return q[i].priority < q[j].priority }
func (q queue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *queue) Push(x any)        { *q = append(*q, x.(item)) }
func (q *queue) Pop() any {
	old := *q
	v := old[len(old)-1]
	*q = old[:len(old)-1]
	return v
}

// ErrDisconnected means that no directed path exists.
var ErrDisconnected = errors.New("no road connection")

// Path is a found road path.
type Path struct {
	Coordinates [][2]float64
	LengthM     float64
	Seconds     *float64 // nil when the graph has no speeds
	nodes       []int    // between the first and the last coordinate
}

// ShortestPath runs A* between two points on the network. byTime minimizes travel time
// and requires a timed graph.
func (g *Graph) ShortestPath(from, to Snap, byTime bool) (*Path, error) {
	if byTime && !g.Timed {
		return nil, errors.New("the graph has no speeds")
	}
	weigh := func(lengthM, seconds float64) float64 {
		if byTime {
			return seconds
		}
		return lengthM
	}
	h := func(n int) float64 {
		d := math.Hypot(g.Nodes[n].X-to.X, g.Nodes[n].Y-to.Y) * 0.99
		if byTime {
			return d / g.maxMs
		}
		return d
	}
	type state struct {
		cost, lengthM, seconds float64
		prev                   int
		done                   bool
	}
	states := map[int]*state{}
	q := &queue{}
	reach := func(n, prev int, lengthM, seconds float64) {
		c := weigh(lengthM, seconds)
		if s := states[n]; s == nil || c < s.cost {
			states[n] = &state{cost: c, lengthM: lengthM, seconds: seconds, prev: prev}
			heap.Push(q, item{n, c + h(n)})
		}
	}
	best, bestCost := Path{}, math.Inf(1)
	bestSeconds, last := 0.0, -1
	// Both points on the same road, in a permitted direction.
	if from.a == to.a && from.b == to.b {
		l, share := g.link(from.a, from.b), to.t-from.t
		if share < 0 {
			l, share = g.link(from.b, from.a), -share
		}
		if l != nil || share == 0 {
			if l != nil {
				best.LengthM, bestSeconds = l.lengthM*share, l.seconds*share
			}
			bestCost = weigh(best.LengthM, bestSeconds)
		}
	}
	for _, a := range g.accesses(from, true) {
		reach(a.node, -1, a.lengthM, a.seconds)
	}
	goals := map[int]access{}
	for _, a := range g.accesses(to, false) {
		if old, ok := goals[a.node]; !ok || a.lengthM < old.lengthM {
			goals[a.node] = a
		}
	}
	for q.Len() > 0 {
		it := heap.Pop(q).(item)
		if it.priority >= bestCost {
			break
		}
		s := states[it.node]
		if s.done {
			continue
		}
		s.done = true
		if end, ok := goals[it.node]; ok {
			if c := s.cost + weigh(end.lengthM, end.seconds); c < bestCost {
				bestCost, last = c, it.node
				best.LengthM, bestSeconds = s.lengthM+end.lengthM, s.seconds+end.seconds
			}
		}
		for _, l := range g.links[it.node] {
			reach(l.to, it.node, s.lengthM+l.lengthM, s.seconds+l.seconds)
		}
	}
	if math.IsInf(bestCost, 1) {
		return nil, ErrDisconnected
	}
	for n := last; n >= 0; n = states[n].prev {
		best.Coordinates, best.nodes = append(best.Coordinates, [2]float64{g.Nodes[n].X, g.Nodes[n].Y}), append(best.nodes, n)
	}
	slices.Reverse(best.Coordinates)
	slices.Reverse(best.nodes)
	best.Coordinates = append(append([][2]float64{{from.X, from.Y}}, best.Coordinates...), [2]float64{to.X, to.Y})
	if g.Timed {
		best.Seconds = &bestSeconds
	}
	return &best, nil
}
