package runner

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/voice"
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

// SetGuideMode is what the driver has chosen on the second screen: auto, job or fuel.
func (e *Engine) SetGuideMode(mode string) error {
	if !slices.Contains([]string{voice.Auto, voice.ToJob, voice.ForFuel}, mode) {
		return errors.New("unknown mode")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.guideMode = mode
	return nil
}

// TestVoice says a sentence, so that the driver knows how loud it is.
func (e *Engine) TestVoice() {
	if e.Say != nil {
		e.Say(voiceIsOnText)
	}
}

// lead says the next turn when it is time for it.
func (e *Engine) lead(ctx context.Context) {
	e.mu.Lock()
	on, mode, warnings, started := e.cfg.Voice && e.Say != nil, e.guideMode, e.warnings, e.status.StartedAt
	e.mu.Unlock()
	l := e.current()
	if !on || l == nil {
		e.pilot = pilot{}
		return
	}
	if e.pilot.link != l { // another organization
		e.pilot = pilot{link: l}
	}
	p, now := &e.pilot, e.Live()
	s := now.Sample
	if s == nil || time.Since(s.CapturedAt) > staleAfter || (s.Paused != nil && *s.Paused) || s.Position == nil {
		return
	}
	if time.Since(p.jobAt) >= jobEvery {
		p.jobAt = time.Now()
		if job, err := myJob(ctx, l); err == nil {
			p.job = job
		}
	}
	target := voice.Choose(mode, p.job, warnings, s.EnergyKwh != nil)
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
