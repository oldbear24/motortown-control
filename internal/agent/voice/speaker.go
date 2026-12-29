package voice

import (
	"fmt"
	"math"
	"strconv"
)

const (
	offWayM    = 60.0
	thereM     = 120.0
	awayM      = 500.0
	thenM      = 150.0
	followM    = 2000.0
	wrongDeg   = 130.0
	wrongAfter = 3.0
	wrongAgain = 30.0
	repeatS    = 90.0
	leastKmh   = 5.0
)

// State is one moment of a drive.
type State struct {
	T      float64 // seconds of any clock
	Target *Target
	// Known is false while the way is being looked for. A known way of nil means that there is
	// no such place.
	Known      bool
	Way        *Way
	X, Y       float64
	HeadingDeg *float64
	SpeedKmh   float64
}

type said struct{ ahead, now float64 }

// Guide remembers what has been said. The zero value is ready.
type Guide struct {
	target  string
	arrived bool
	turns   map[[2]int]said
	last    [2]int // the turn that was announced last
	passed  bool   // it still has to be passed
	wrong   float64
	since   float64
	turned  bool
}

// Metres writes a distance as it is spoken.
func Metres(m float64) string {
	switch {
	case m >= 9950:
		return fmt.Sprintf("%.0f kilometres", m/1000)
	case m >= 950:
		s := strconv.FormatFloat(math.Round(m/100)/10, 'f', -1, 64)
		if s == "1" {
			return "1 kilometre"
		}
		return s + " kilometres"
	case m >= 100:
		return fmt.Sprintf("%.0f metres", math.Round(m/50)*50)
	}
	return fmt.Sprintf("%.0f metres", max(10, math.Round(m/10)*10))
}

// Minutes writes a time as it is spoken.
func Minutes(s float64) string {
	m := int(math.Round(s / 60))
	switch {
	case m <= 1:
		return "about a minute"
	case m < 60:
		return fmt.Sprintf("about %d minutes", m)
	case m%60 == 0:
		return fmt.Sprintf("about %d h", m/60)
	}
	return fmt.Sprintf("about %d h %d minutes", m/60, m%60)
}

var words = map[string]string{"left": "turn left", "right": "turn right", "back": "turn around"}

func capital(s string) string { return string(s[0]-'a'+'A') + s[1:] }

// Next returns what has to be said now, usually nothing.
func (g *Guide) Next(s State) []string {
	if s.Target == nil {
		*g = Guide{}
		return nil
	}
	if !s.Known {
		return nil
	}
	var out []string
	name := clean(s.Target.Name(s.Way))
	fresh := g.target != s.Target.Key
	if fresh {
		*g = Guide{target: s.Target.Key, turns: map[[2]int]said{}}
	}
	if s.Way == nil {
		if fresh && s.Target.Nearest == "charger" {
			return []string{"No charger is known."}
		} else if fresh {
			return []string{"No fuel station is known."}
		}
		return nil
	}
	p := Follow(s.Way, s.X, s.Y)
	straight := math.Hypot(s.Way.X-s.X, s.Way.Y-s.Y)
	there := p.LeftM < thereM && straight < thereM
	if fresh && !there {
		text := s.Target.What + " " + name + ". " + Metres(p.LeftM)
		switch {
		case !s.Way.Road:
			text += " in a straight line. No road is known there."
		case s.Way.Seconds != nil && s.Way.LengthM > 0:
			text += ", " + Minutes(*s.Way.Seconds*p.LeftM/s.Way.LengthM) + "."
		default:
			text += "."
		}
		out = append(out, text)
	}
	if there {
		if !g.arrived {
			g.arrived = true
			out = append(out, "You have arrived at "+name+".")
		}
		return out
	}
	if straight > awayM {
		g.arrived = false
	}
	if !s.Way.Road || p.OffM > offWayM || g.arrived {
		return out
	}

	if s.HeadingDeg != nil && s.SpeedKmh >= leastKmh && math.Abs(Angle(*s.HeadingDeg, p.DirectionDeg)) > wrongDeg {
		if !g.turned {
			g.turned, g.since = true, s.T
		}
		if s.T-g.since >= wrongAfter && (g.wrong == 0 || s.T-g.wrong >= wrongAgain) {
			g.wrong = s.T
			out = append(out, "Turn around when you can.")
		}
		return out
	}
	g.turned = false

	id := func(t *Turn) [2]int { return [2]int{int(math.Round(t.X / 10)), int(math.Round(t.Y / 10))} }
	if g.passed && (p.Next == nil || id(p.Next) != g.last) {
		g.passed = false
		free := p.LeftM
		if p.Next != nil {
			free = p.NextM
		}
		if free >= followM {
			out = append(out, "Follow the road for "+Metres(free)+".")
		}
	}
	if p.Next == nil {
		return out
	}
	then := ""
	if p.Then != nil && p.Then.AtM-p.Next.AtM <= thenM {
		then = ", then " + words[p.Then.To]
	}
	v, k := s.SpeedKmh/3.6, id(p.Next)
	near, ahead := min(max(v*4, 30), 120), min(max(v*15, 150), 500)
	was := g.turns[k]
	recent := func(t float64) bool { return t != 0 && s.T-t < repeatS }
	switch {
	case p.NextM <= near && !recent(was.now):
		out = append(out, capital(words[p.Next.To])+then+".")
		was.now, was.ahead = s.T, s.T
		g.last, g.passed = k, true
	case p.NextM > near*1.5 && p.NextM <= ahead && !recent(was.ahead):
		out = append(out, "In "+Metres(p.NextM)+", "+words[p.Next.To]+then+".")
		was.ahead = s.T
		if then != "" { // it has just been said
			next := g.turns[id(p.Then)]
			next.ahead = s.T
			g.turns[id(p.Then)] = next
		}
	}
	g.turns[k] = was
	return out
}
