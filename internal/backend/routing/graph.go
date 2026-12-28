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
	sum := sha256.Sum256(raw)
	g.Checksum = hex.EncodeToString(sum[:])
	return g, nil
}

// Nearest returns the closest node and its distance.
func (g *Graph) Nearest(x, y float64) (int, float64) {
	best, bestD := -1, math.Inf(1)
	for i, n := range g.Nodes {
		if d := math.Hypot(n.X-x, n.Y-y); d < bestD {
			best, bestD = i, d
		}
	}
	return best, bestD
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
	Nodes   []int
	LengthM float64
	Seconds *float64 // nil when the graph has no speeds
}

// ShortestPath runs A*. byTime minimizes travel time and requires a timed graph.
func (g *Graph) ShortestPath(from, to int, byTime bool) (*Path, error) {
	if byTime && !g.Timed {
		return nil, errors.New("the graph has no speeds")
	}
	h := func(n int) float64 {
		d := math.Hypot(g.Nodes[n].X-g.Nodes[to].X, g.Nodes[n].Y-g.Nodes[to].Y) * 0.99
		if byTime {
			return d / g.maxMs
		}
		return d
	}
	cost := map[int]float64{from: 0}
	prev := map[int]int{}
	via := map[int]link{}
	done := map[int]bool{}
	q := &queue{{from, h(from)}}
	for q.Len() > 0 {
		n := heap.Pop(q).(item).node
		if n == to {
			break
		}
		if done[n] {
			continue
		}
		done[n] = true
		for _, l := range g.links[n] {
			c := cost[n] + l.lengthM
			if byTime {
				c = cost[n] + l.seconds
			}
			if old, ok := cost[l.to]; !ok || c < old {
				cost[l.to], prev[l.to], via[l.to] = c, n, l
				heap.Push(q, item{l.to, c + h(l.to)})
			}
		}
	}
	if _, ok := cost[to]; !ok {
		return nil, ErrDisconnected
	}
	p := &Path{Nodes: []int{to}}
	seconds := 0.0
	for n := to; n != from; n = prev[n] {
		p.LengthM += via[n].lengthM
		seconds += via[n].seconds
		p.Nodes = append(p.Nodes, prev[n])
	}
	for i, j := 0, len(p.Nodes)-1; i < j; i, j = i+1, j-1 {
		p.Nodes[i], p.Nodes[j] = p.Nodes[j], p.Nodes[i]
	}
	if g.Timed {
		p.Seconds = &seconds
	}
	return p, nil
}
