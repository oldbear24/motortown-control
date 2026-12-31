package runner

import (
	"context"
	"encoding/json"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/voice"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	voiceEvery    = 500 * time.Millisecond
	jobEvery      = 10 * time.Second
	askAgain      = 4 * time.Second
	askStraight   = 20 * time.Second
	askTimeout    = 5 * time.Second
	leftTheWayM   = 60.0
	voiceIsOnText = "Voice directions are on."
)

// pilot leads the driver by voice. It works without the window, because the game usually
// covers it. Only the voice loop uses it.
type pilot struct {
	guide  voice.Guide
	target string
	way    *voice.Way
	known  bool
	asked  time.Time
	job    *voice.Job
	jobAt  time.Time
	link   *link
}

// Guide is what the driver has chosen: a place, fuel, or nothing for the way to the job.
func (e *Engine) Guide() voice.Choice {
	e.mu.Lock()
	defer e.mu.Unlock()
	c := e.guide
	if c.Fuel == "" {
		c.Fuel = voice.FuelAuto
	}
	return c
}

// SetGuide changes it. It counts until it is fulfilled or the app ends, also while the
// window is closed.
func (e *Engine) SetGuide(c voice.Choice) error {
	if err := c.Check(); err != nil {
		return err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.guide = c
	return nil
}

// keepGuide ends a choice that has been fulfilled.
func (e *Engine) keepGuide(s *protocol.Sample) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.guide = e.upkeep.Next(e.guide, s.FuelPercent, s.Position.X, s.Position.Y)
}

// TestVoice says a sentence, so that the driver knows how loud it is.
func (e *Engine) TestVoice() {
	if e.Say != nil {
		e.Say(voiceIsOnText)
	}
}

// lead says the next turn when it is time for it.
func (e *Engine) lead(ctx context.Context) {
	s := e.Live().Sample
	ready := s != nil && time.Since(s.CapturedAt) <= staleAfter && (s.Paused == nil || !*s.Paused) && s.Position != nil
	if ready {
		e.keepGuide(s)
	}
	e.mu.Lock()
	on, choice, warnings, started := e.cfg.Voice && e.Say != nil, e.guide, e.warnings, e.status.StartedAt
	e.mu.Unlock()
	l := e.current()
	if !on || l == nil {
		e.pilot = pilot{}
		return
	}
	if e.pilot.link != l { // another organization
		e.pilot = pilot{link: l}
	}
	if !ready {
		return
	}
	p := &e.pilot
	if time.Since(p.jobAt) >= jobEvery {
		p.jobAt = time.Now()
		if job, err := myJob(ctx, l); err == nil {
			p.job = job
		}
	}
	target := voice.Choose(choice, p.job, warnings, s.EnergyKwh != nil)
	if target == nil {
		p.guide.Next(voice.State{})
		p.target, p.way, p.known = "", nil, false
		return
	}
	if p.target != target.Key {
		p.target, p.way, p.known, p.asked = target.Key, nil, false, time.Time{}
	}
	at := voice.Place{X: s.Position.X, Y: s.Position.Y}
	if p.outdated(at) {
		p.asked = time.Now()
		if way, err := find(ctx, l, at, target); err == nil {
			p.way, p.known = way, true
		}
	}
	speed := 0.0
	if s.SpeedKmh != nil {
		speed = *s.SpeedKmh
	}
	for _, text := range p.guide.Next(voice.State{T: time.Since(started).Seconds() + 1, Target: target, Known: p.known, Way: p.way, X: at.X, Y: at.Y, HeadingDeg: s.HeadingDeg, SpeedKmh: speed}) {
		e.Say(text)
	}
}

// outdated reports whether another way is needed: there is none yet, or the driver has left it.
func (p *pilot) outdated(at voice.Place) bool {
	since := time.Since(p.asked)
	switch {
	case !p.known:
		return since >= askAgain
	case p.way == nil || !p.way.Road:
		return since >= askStraight
	}
	return since >= askAgain && voice.Follow(p.way, at.X, at.Y).OffM > leftTheWayM
}

func myJob(ctx context.Context, l *link) (*voice.Job, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	raw, err := l.client.Orders(ctx)
	if err != nil {
		return nil, err
	}
	var out struct {
		Orders []voice.Job `json:"orders"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	for i := range out.Orders {
		if out.Orders[i].Mine {
			return &out.Orders[i], nil
		}
	}
	return nil, nil
}

func find(ctx context.Context, l *link, from voice.Place, t *voice.Target) (*voice.Way, error) {
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	body := map[string]any{"from": map[string]float64{"x": from.X, "y": from.Y}}
	if t.To != nil {
		body["to"] = t.To
	} else {
		body["nearest"] = t.Nearest
	}
	in, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	raw, err := l.client.Navigate(ctx, in)
	if err != nil {
		return nil, err
	}
	var out struct {
		Way *voice.Way `json:"way"`
	}
	err = json.Unmarshal(raw, &out)
	return out.Way, err
}
