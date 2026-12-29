// Package voice decides what the app says while driving. It knows nothing about sound; the
// second screen of the website speaks by the same rules, and both are tested with the same
// cases (testdata/drives.json).
package voice

import (
	"math"
	"strings"

	"github.com/oldbear24/motortown-control/internal/shared/warn"
)

// Way is the answer of the server to a question for navigation.
type Way struct {
	Name    string       `json:"name"`
	X       float64      `json:"x"`
	Y       float64      `json:"y"`
	LengthM float64      `json:"lengthM"`
	Road    bool         `json:"road"`
	Path    [][2]float64 `json:"path"`
	Turns   []Turn       `json:"turns"`
	Seconds *float64     `json:"seconds"`
}

// Turn is an instruction at a junction.
type Turn struct {
	AtM float64 `json:"atM"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	To  string  `json:"to"` // left, right or back
}

// Place is a destination with a name.
type Place struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Label string  `json:"label"`
}

// Target is where the driver has to go.
type Target struct {
	Key     string `json:"key"` // changes when another way is needed
	What    string `json:"what"`
	To      *Place `json:"to,omitempty"`
	Nearest string `json:"nearest,omitempty"`
}

// Job is the part of a taken job that leads the way.
type Job struct {
	ID       string  `json:"id"`
	Mine     bool    `json:"mine"`
	LoadedAt string  `json:"loadedAt"`
	FromName string  `json:"fromName"`
	FromX    float64 `json:"fromX"`
	FromY    float64 `json:"fromY"`
	ToName   string  `json:"toName"`
	ToX      float64 `json:"toX"`
	ToY      float64 `json:"toY"`
}

// Modes of the guide. The driver chooses them on the second screen.
const (
	Auto    = "auto"
	ToJob   = "job"
	ForFuel = "fuel"
)

// Choose finds the target: the job, or a fuel station when the fuel gets low.
func Choose(mode string, job *Job, warnings []warn.Warning, electric bool) *Target {
	low := false
	for _, w := range warnings {
		low = low || w.Kind == warn.LowFuel || w.Kind == warn.FuelRange
	}
	if mode == ForFuel || (mode != ToJob && low) {
		if electric {
			return &Target{Key: "charger", What: "Charge at", Nearest: "charger"}
		}
		return &Target{Key: "fuel", What: "Refuel at", Nearest: "fuel"}
	}
	switch {
	case job == nil:
		return nil
	case job.LoadedAt != "":
		return &Target{Key: job.ID + "-to", What: "Deliver to", To: &Place{job.ToX, job.ToY, job.ToName}}
	}
	return &Target{Key: job.ID + "-from", What: "Load at", To: &Place{job.FromX, job.FromY, job.FromName}}
}

// Progress is where the vehicle is on the way.
type Progress struct {
	OffM, LeftM float64
	Next, Then  *Turn // the next two turns
	NextM       float64
	// DirectionDeg is the direction of the way here, like the heading of the vehicle.
	DirectionDeg float64
}

// Follow finds a position on a way.
func Follow(w *Way, x, y float64) Progress {
	along, best, bestAlong, at, bx, by := 0.0, math.Inf(1), 0.0, 1, w.X, w.Y
	for i := 1; i < len(w.Path); i++ {
		a, b := w.Path[i-1], w.Path[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		t := 0.0
		if l > 0 {
			t = min(1, max(0, ((x-a[0])*dx+(y-a[1])*dy)/(l*l)))
		}
		px, py := a[0]+dx*t, a[1]+dy*t
		if off := math.Hypot(x-px, y-py); off < best-0.01 {
			best, bestAlong, at, bx, by = off, along+l*t, i, px, py
		}
		along += l
	}
	p := Progress{OffM: best, LeftM: along - bestAlong}
	for i := range w.Turns {
		if w.Turns[i].AtM > bestAlong+5 {
			p.Next, p.NextM = &w.Turns[i], w.Turns[i].AtM-bestAlong
			if i+1 < len(w.Turns) {
				p.Then = &w.Turns[i+1]
			}
			break
		}
	}
	// Seen over some metres, because the first piece can be very short.
	for at < len(w.Path)-1 && math.Hypot(w.Path[at][0]-bx, w.Path[at][1]-by) < 15 {
		at++
	}
	if at < len(w.Path) {
		p.DirectionDeg = math.Atan2(w.Path[at][1]-by, w.Path[at][0]-bx) * 180 / math.Pi
	}
	return p
}

// Angle is the difference of two directions from -180 to 180 degrees.
func Angle(from, to float64) float64 {
	return math.Mod(math.Mod(to-from, 360)+540, 360) - 180
}

// Name is what a target is called.
func (t *Target) Name(w *Way) string {
	if w != nil && w.Name != "" {
		return w.Name
	}
	if t.To != nil {
		return t.To.Label
	}
	return ""
}

// clean keeps a sentence together: names may contain signs that are read aloud.
func clean(s string) string { return strings.Join(strings.Fields(s), " ") }
