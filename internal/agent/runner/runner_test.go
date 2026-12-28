package runner

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/credentials"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// The variable is needed on Linux only. It is set here because t.Setenv would prevent the
// tests from running in parallel.
func TestMain(m *testing.M) {
	os.Setenv("MTFLEET_INSECURE_CREDENTIALS", "1")
	os.Exit(m.Run())
}

type world struct {
	t      *testing.T
	env    *testutil.Env
	agent  testutil.Agent
	owner  testutil.User
	outage atomic.Bool
	dir    string
	port   string
	server string
}

// setup pairs an agent with a real backend behind a proxy that can fail on demand.
func setup(t *testing.T, demo bool) *world {
	t.Helper()
	w := &world{t: t, env: testutil.New(t, nil), dir: t.TempDir()}
	w.owner = w.env.User("owner")
	w.agent = w.env.Pair(w.env.Company(w.owner, "Org", demo), w.owner)
	target, _ := url.Parse(w.env.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if w.outage.Load() {
			http.Error(rw, "<html>Bad gateway</html>", http.StatusBadGateway) // what a reverse proxy answers
			return
		}
		proxy.ServeHTTP(rw, r)
	}))
	t.Cleanup(srv.Close)
	w.server = srv.URL
	free, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	w.port = free.LocalAddr().String()
	free.Close()
	cfg := config.Default()
	cfg.ServerURL, cfg.AgentID, cfg.Demo, cfg.ListenAddress = w.server, w.agent.ID, demo, w.port
	cfg.SampleMillis, cfg.UploadMillis = 200, 500
	if err := config.Save(w.dir, cfg); err != nil {
		t.Fatal(err)
	}
	if err := credentials.Save(w.dir, credentials.Credential{Token: w.agent.Token, ExpiresAt: time.Now().Add(80 * 24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) start(demo bool) (stop func(), status func() diagnostics.Status) {
	ctx, cancel := context.WithCancel(context.Background())
	var last atomic.Pointer[diagnostics.Status]
	last.Store(&diagnostics.Status{})
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Options{Dir: w.dir, Version: "test", Demo: demo, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
			OnStatus: func(s diagnostics.Status) { last.Store(&s) }})
	}()
	stopped := false
	stop = func() {
		if stopped {
			return
		}
		stopped = true
		cancel()
		select {
		case err := <-done:
			if err != nil {
				w.t.Error(err)
			}
		case <-time.After(15 * time.Second):
			w.t.Error("the agent did not stop")
		}
	}
	w.t.Cleanup(stop)
	return stop, func() diagnostics.Status { return *last.Load() }
}

func (w *world) samples() int64 {
	n, err := w.env.App.CountRecords("telemetry_samples")
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) eventually(what string, ok func() bool) {
	w.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			w.t.Fatal("timeout: " + what)
		}
	}
}

// game sends packets like the game until the test ends.
func (w *world) game() (pause *atomic.Bool) {
	sim, err := providers.NewSimulator(0)
	if err != nil {
		w.t.Fatal(err)
	}
	conn, err := net.Dial("udp4", w.port)
	if err != nil {
		w.t.Fatal(err)
	}
	pause = new(atomic.Bool)
	ctx, cancel := context.WithCancel(context.Background())
	w.t.Cleanup(func() { cancel(); conn.Close() })
	go func() {
		for last := time.Now(); ctx.Err() == nil; time.Sleep(20 * time.Millisecond) {
			now := time.Now() // timers are coarse on Windows, so the real time is used
			if !pause.Load() {
				_, _ = conn.Write(sim.Step(now.Sub(last).Seconds()))
			}
			last = now
		}
	}()
	return pause
}

func TestOutageRestartAndRevocation(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	stop, status := w.start(false)
	w.game()
	w.eventually("first samples", func() bool { return w.samples() > 3 })
	w.eventually("online heartbeat", func() bool {
		a, err := w.env.App.FindRecordById("agents", w.agent.ID)
		return err == nil && a.GetString("gameState") == "receiving" && strings.Contains(a.GetString("capabilities"), "coolantTempC")
	})

	w.outage.Store(true)
	w.eventually("offline status", func() bool { return status().Connection == diagnostics.Offline && status().QueuedSamples > 5 })
	during := w.samples()
	stop() // the PC is shut down during the outage
	w.outage.Store(false)
	if w.samples() != during {
		t.Fatal("samples arrived during the outage")
	}
	stop, status = w.start(false)
	w.eventually("replay", func() bool { return w.samples() > during+5 && status().Connection == diagnostics.Online })

	// Nothing may be missing or duplicated inside a session.
	type row struct {
		N       int64 `db:"n"`
		Highest int64 `db:"highest"`
	}
	var rows []row
	err := w.env.App.DB().NewQuery("SELECT COUNT(*) n, MAX(sequence) highest FROM telemetry_samples GROUP BY session").All(&rows)
	if err != nil || len(rows) != 2 {
		t.Fatalf("%d sessions, %v", len(rows), err)
	}
	for _, r := range rows {
		if r.N != r.Highest {
			t.Errorf("%d samples, highest sequence %d", r.N, r.Highest)
		}
	}

	w.env.Must(204, "POST", "/api/fleet/v1/agents/revoke", w.owner.Token, map[string]any{"agentId": w.agent.ID})
	w.eventually("unauthorized status", func() bool { return status().Connection == diagnostics.Unauthorized })
	after := w.samples()
	time.Sleep(700 * time.Millisecond)
	if w.samples() != after {
		t.Fatal("a revoked agent still uploads")
	}
	stop()
}

func TestGameStatesAndSecondInstance(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	_, status := w.start(false)
	w.eventually("no data", func() bool {
		return status().GameState == protocol.GameNoData && status().Connection == diagnostics.Online
	})
	if err := Run(context.Background(), Options{Dir: w.dir, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}); err == nil || !strings.Contains(err.Error(), "already running") {
		t.Fatalf("a second instance started: %v", err)
	}
	conn, err := net.Dial("udp4", w.port)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	for range 5 {
		_, _ = conn.Write(make([]byte, 311)) // the Forza-compatible format
	}
	w.eventually("invalid data", func() bool { return status().GameState == protocol.GameInvalidData })
	pause := w.game()
	w.eventually("receiving", func() bool { return status().GameState == protocol.GameReceiving })
	pause.Store(true)
	w.eventually("interrupted", func() bool { return status().GameState == protocol.GameInterrupted })
	if status().Connection != diagnostics.Online {
		t.Fatal("the agent itself is still online")
	}
}

func TestDemoModeIsExplicit(t *testing.T) {
	t.Parallel()
	w := setup(t, true)
	if err := Run(context.Background(), Options{Dir: w.dir, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}); err == nil {
		t.Fatal("a demo agent started without --demo")
	}
	stop, _ := w.start(true)
	w.eventually("demo samples", func() bool { return w.samples() > 3 })
	stop()
	n, err := w.env.App.CountRecords("sessions", dbx.HashExp{"source": protocol.SourceSynthetic, "endReason": "agent"})
	if err != nil || n != 1 {
		t.Fatalf("the simulated session was not labelled and closed: %d %v", n, err)
	}
}

// A flood must not grow memory: the channel and the invalid-packet counters are bounded.
func TestFloodIsBounded(t *testing.T) {
	t.Parallel()
	w := setup(t, false)
	_, status := w.start(false)
	w.eventually("online", func() bool { return status().Connection == diagnostics.Online })
	conn, err := net.Dial("udp4", w.port)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	junk := make([]byte, 900)
	for i := range 100_000 {
		junk[i%900]++
		_, _ = conn.Write(junk[:1+i%900])
	}
	w.eventually("flood counted", func() bool { return status().Packets > 1000 })
	if s := status(); len(s.Invalid) > 8 || s.QueuedSamples != 0 {
		t.Fatalf("%+v", s)
	}
}
