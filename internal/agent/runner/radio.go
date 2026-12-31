package runner

import (
	"context"
	"encoding/json"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/voice"
)

const radioEvery = 3 * time.Second

// radio reads the CB radio aloud. Only the radio loop uses it.
type radio struct {
	link  *link
	heard map[string]bool // nil until the first answer, whose messages are old
}

// listen reads new messages on the tuned channel aloud, also while the window is closed.
func (e *Engine) listen(ctx context.Context) {
	e.mu.Lock()
	on, channel := e.cfg.Voice && e.cfg.CB && e.Say != nil, e.cfg.CBChannel
	e.mu.Unlock()
	l := e.current()
	if !on || l == nil {
		e.radio = radio{}
		return
	}
	if e.radio.link != l {
		e.radio = radio{link: l}
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	raw, err := l.client.Radio(ctx)
	if err != nil {
		return // offline, or an older server without this
	}
	var out struct {
		Messages []struct {
			ID      string `json:"id"`
			Channel int    `json:"channel"`
			From    string `json:"from"`
			Own     bool   `json:"own"`
			Text    string `json:"text"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &out) != nil {
		return
	}
	heard := map[string]bool{}
	for _, m := range out.Messages {
		heard[m.ID] = true
		if e.radio.heard == nil || e.radio.heard[m.ID] || m.Own || m.Channel != channel {
			continue
		}
		if text := voice.Radio(m.From, m.Text); text != "" {
			e.Say(text)
		}
	}
	e.radio.heard = heard
}
