package runner

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/voice"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
)

// The app speaks by itself, without its window and without any sound in this test.
func TestVoiceLeadsTheDriver(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	company, err := w.env.App.FindFirstRecordByData("companies", "name", "Org")
	if err != nil {
		t.Fatal(err)
	}
	job := map[string]any{"cargoName": "Coal", "from": map[string]any{"name": "Mine", "x": 90_000, "y": 0}, "to": map[string]any{"name": "Mill", "x": 0, "y": 0}}
	id := w.env.Must(201, "POST", kit.Prefix+"/orders", w.owner.Token, map[string]any{"company": company.Id, "orders": []any{job}}).JSON["ids"].([]any)[0].(string)
	w.env.Must(204, "POST", kit.Prefix+"/orders/"+id+"/take", w.owner.Token, nil)
	w.env.Must(200, "POST", "/api/collections/map_points/records", w.owner.Token, map[string]any{"company": company.Id, "label": "Pump 7", "type": "fuel", "x": -90_000, "y": 0, "source": "manual"})

	var mu sync.Mutex
	var spoken []string
	said := func(part string) func() bool {
		return func() bool {
			mu.Lock()
			defer mu.Unlock()
			return slices.ContainsFunc(spoken, func(s string) bool { return strings.Contains(s, part) })
		}
	}
	e, err := Open(Options{Dir: w.dir, Version: "test", Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Say: func(s string) {
		mu.Lock()
		defer mu.Unlock()
		spoken = append(spoken, s)
	}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Run(ctx) }()
	defer func() { stop(); <-done }()
	w.game()
	w.eventually("first samples", func() bool { return w.samples() > 3 })
	time.Sleep(time.Second)
	if said("")() {
		t.Fatalf("spoken although the voice is off: %q", spoken)
	}
	if err := e.Configure(func(c *config.Config) { c.Voice = true }); err != nil {
		t.Fatal(err)
	}
	w.eventually("the way to the job", said("Load at Mine. "))
	if err := e.SetGuide(voice.Choice{Fuel: voice.FuelNow}); err != nil {
		t.Fatal(err)
	}
	w.eventually("the way to fuel", said("Refuel at Pump 7. "))
	if err := e.SetGuide(voice.Choice{To: &voice.Place{X: 0, Y: 80_000, Label: "Lighthouse"}}); err != nil {
		t.Fatal(err)
	}
	w.eventually("the way to a chosen place", said("Drive to Lighthouse. "))
	if e.SetGuide(voice.Choice{Fuel: "beer"}) == nil || e.Guide().To == nil {
		t.Fatal("an unknown choice was accepted")
	}
	mu.Lock()
	if len(spoken) != 3 {
		t.Fatalf("%q", spoken)
	}
	mu.Unlock()

	// The CB radio: only the tuned channel is read, and nothing that is older.
	messages, err := w.env.App.FindCollectionByNameOrId("cb_messages")
	if err != nil {
		t.Fatal(err)
	}
	friend := w.env.User("Anna")
	hear := func(channel int, text string) {
		t.Helper()
		m := core.NewRecord(messages)
		m.Load(map[string]any{"company": company.Id, "user": w.owner.ID, "sender": friend.ID, "channel": channel, "text": text, "signal": 7})
		if err := w.env.App.Save(m); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(radioEvery + time.Second) // the first answer has arrived
	hear(7, "wrong channel")
	hear(19, "10-4 good buddy")
	w.eventually("the message on channel 19", said("Anna on the CB: ten 4 good buddy"))
	if said("wrong channel")() {
		t.Fatal("another channel was read")
	}
}
