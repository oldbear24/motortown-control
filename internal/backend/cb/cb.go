// Package cb is the CB radio of an organization: short messages that only drivers in range
// hear. With the distance, more and more words are lost in the noise. Every listener gets
// an own copy, so that nobody can read what they did not hear.
package cb

import (
	"encoding/json"
	"math"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	bodyLimit = 4 << 10
	channels  = 40
	maxText   = 120 // characters
	clearM    = 3000.0
	rangeM    = 6000.0
	worstLoss = 0.8 // part of the words that is lost at the end of the range
	strongest = 9   // the S meter of a radio goes from 1 to 9
	recent    = 10 * time.Minute
	listed    = 50
	lost      = "…"
)

// Keep is how long messages are stored.
const Keep = 12 * time.Hour

var errNotDriving = kit.Fail(http.StatusConflict, "not_driving", "The CB works while you drive and share your position.")

// Service answers the website and the app.
type Service struct {
	cfg   kit.Config
	limit *kit.Limiter
}

type input struct {
	Company string `json:"company"`
	Channel int    `json:"channel"`
	Text    string `json:"text"`
}

// Register installs the routes.
func Register(se *core.ServeEvent, cfg kit.Config, agents *pairing.Service) {
	s := &Service{cfg: cfg, limit: kit.NewLimiter(2*time.Second, 5)}
	g := se.Router.Group(kit.Prefix)
	g.POST("/cb", kit.Handle(func(e *core.RequestEvent) error {
		var in input
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		user, _, err := kit.Require(e, in.Company)
		if err != nil {
			return err
		}
		return s.talk(e, in.Company, user.Id, &in)
	})).BindFunc(kit.NoActivityLog())
	g.POST("/agents/cb", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		var in input
		if err := kit.Decode(e, bodyLimit, &in); err != nil {
			return err
		}
		return s.talk(e, a.Company.Id, a.Record.GetString("registeredBy"), &in)
	})).BindFunc(kit.NoActivityLog())
	g.GET("/agents/cb", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return heard(e, a.Company.Id, a.Record.GetString("registeredBy"))
	})).BindFunc(kit.NoActivityLog())
}

// clean makes one line of a text and removes signs that cannot be seen.
func clean(s string) string {
	return strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, s)), " ")
}

func (s *Service) talk(e *core.RequestEvent, company, user string, in *input) error {
	text := clean(in.Text)
	if in.Channel < 1 || in.Channel > channels {
		return kit.BadRequest("Choose a channel from 1 to 40.")
	}
	if text == "" || utf8.RuneCountInString(text) > maxText {
		return kit.BadRequest("Write a message of up to 120 characters.")
	}
	if !s.limit.Allow(user) {
		return kit.ErrRateLimited
	}
	where, err := s.drivers(e.App, company)
	if err != nil {
		return err
	}
	me, ok := where[user]
	if !ok {
		return errNotDriving
	}
	delete(where, user)
	n := 0
	err = e.App.RunInTransaction(func(tx core.App) error {
		c, err := tx.FindCachedCollectionByNameOrId("cb_messages")
		if err != nil {
			return err
		}
		store := func(listener, text string, signal *int) error {
			r := core.NewRecord(c)
			r.Load(map[string]any{"company": company, "user": listener, "sender": user, "channel": in.Channel, "text": text, "signal": signal})
			return tx.Save(r)
		}
		for listener, p := range where {
			signal, loss := reception(math.Hypot(p.X-me.X, p.Y-me.Y))
			if signal == 0 {
				continue
			}
			if err := store(listener, noise(text, loss, rand.Float64), &signal); err != nil {
				return err
			}
			n++
		}
		return store(user, text, nil)
	})
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]int{"inRange": n})
}

// drivers returns where the members are who drive now and share their position.
func (s *Service) drivers(app core.App, company string) (map[string]protocol.Position, error) {
	after := time.Now().Add(-s.cfg.LostAfter).UTC().Format(types.DefaultDateLayout)
	// The oldest first, so that the latest vehicle of a person counts.
	live, err := app.FindRecordsByFilter("live_vehicle_states", "company = {:c} && status != 'ended' && observedAt >= {:t}", "observedAt", 500, 0,
		dbx.Params{"c": company, "t": after})
	if err != nil {
		return nil, err
	}
	out := map[string]protocol.Position{}
	for _, l := range live {
		var p *protocol.Position
		if l.UnmarshalJSONField("position", &p) == nil && p != nil {
			out[l.GetString("driver")] = *p
		}
	}
	return out, nil
}

// reception returns the signal from 9 to 1 and the part of the words that is lost. Out of
// range, the signal is 0.
func reception(m float64) (signal int, loss float64) {
	if m > rangeM {
		return 0, 1
	}
	signal = max(1, strongest-int(m/rangeM*strongest))
	return signal, max(0, (m-clearM)/(rangeM-clearM)) * worstLoss
}

// noise replaces lost words. Several in a row are one gap.
func noise(text string, loss float64, random func() float64) string {
	if loss <= 0 {
		return text
	}
	var out []string
	for _, w := range strings.Fields(text) {
		if random() >= loss {
			out = append(out, w)
		} else if len(out) == 0 || out[len(out)-1] != lost {
			out = append(out, lost)
		}
	}
	return strings.Join(out, " ")
}

// Message is what a driver has heard, or said.
type Message struct {
	ID      string          `json:"id"`
	Channel int             `json:"channel"`
	From    string          `json:"from"`
	Own     bool            `json:"own"`
	Text    string          `json:"text"`
	Signal  json.RawMessage `json:"signal"` // null for an own message
	At      time.Time       `json:"at"`
}

// heard lists the latest messages for the app, the oldest first.
func heard(e *core.RequestEvent, company, user string) error {
	list, err := e.App.FindRecordsByFilter("cb_messages", "company = {:c} && user = {:u} && created >= {:t}", "-created", listed, 0,
		dbx.Params{"c": company, "u": user, "t": time.Now().Add(-recent).UTC().Format(types.DefaultDateLayout)})
	if err != nil {
		return err
	}
	e.App.ExpandRecords(list, []string{"sender"}, nil)
	out := make([]Message, 0, len(list))
	for i := len(list) - 1; i >= 0; i-- {
		r := list[i]
		m := Message{ID: r.Id, Channel: r.GetInt("channel"), Own: r.GetString("sender") == user, Text: r.GetString("text"), Signal: json.RawMessage("null"), At: r.GetDateTime("created").Time()}
		if s := r.GetString("signal"); s != "" {
			m.Signal = json.RawMessage(s)
		}
		if s := r.ExpandedOne("sender"); s != nil {
			m.From = s.GetString("name")
		}
		out = append(out, m)
	}
	return e.JSON(http.StatusOK, map[string]any{"messages": out})
}
