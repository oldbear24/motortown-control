// Package testutil starts complete backend instances for integration tests.
package testutil

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend"
	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/jobs"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Env is a running backend with its own database.
type Env struct {
	T    testing.TB
	App  core.App
	URL  string
	Jobs *jobs.Runner
	Dir  string
}

// The migrated database is created once per test binary and copied for each test.
var template = sync.OnceValues(func() (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "mtfleet-template-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
	if err := app.Bootstrap(); err != nil {
		return nil, err
	}
	if err := app.RunAllMigrations(); err != nil {
		return nil, err
	}
	// Merge the write-ahead logs, so that copying the main files is enough.
	for _, db := range []dbx.Builder{app.NonconcurrentDB(), app.AuxNonconcurrentDB()} {
		if _, err := db.NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute(); err != nil {
			return nil, err
		}
	}
	if err := app.ClearBootstrap(); err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, name := range []string{"data.db", "auxiliary.db"} {
		if files[name], err = os.ReadFile(filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	return files, nil
})

// New starts a backend. configure may be nil.
func New(t testing.TB, configure func(*kit.Config)) *Env {
	t.Helper()
	files, err := template()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return Open(t, dir, configure)
}

// Open starts a backend on an existing data directory.
func Open(t testing.TB, dir string, configure func(*kit.Config)) *Env {
	t.Helper()
	cfg := kit.DefaultConfig()
	cfg.DataDir = dir
	if configure != nil {
		configure(&cfg)
	}
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: dir})
	runner := backend.Register(app, cfg, "test")
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	if err := app.RunAllMigrations(); err != nil {
		t.Fatal(err)
	}
	router, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	var srv *httptest.Server
	event := &core.ServeEvent{App: app, Router: router, InstallerFunc: func(core.App, *core.Record, string) error { return nil }}
	err = app.OnServe().Trigger(event, func(e *core.ServeEvent) error {
		if e.InstallerFunc != nil {
			t.Error("starting the server would open the admin setup page")
		}
		mux, err := e.Router.BuildMux()
		if err != nil {
			return err
		}
		srv = httptest.NewServer(mux)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		srv.CloseClientConnections()
		srv.Close()
		if err := app.ClearBootstrap(); err != nil {
			t.Error(err)
		}
	})
	return &Env{T: t, App: app, URL: srv.URL, Jobs: runner, Dir: dir}
}

// Response is a decoded reply.
type Response struct {
	Status int
	Raw    string
	Header http.Header
	JSON   map[string]any
}

// Call sends a request. token may be empty; body may be nil.
func (e *Env) Call(method, path, token string, body any) Response {
	e.T.Helper()
	var reader io.Reader
	if body != nil {
		raw, ok := body.([]byte)
		if !ok {
			var err error
			if raw, err = json.Marshal(body); err != nil {
				e.T.Fatal(err)
			}
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.URL+path, reader)
	if err != nil {
		e.T.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.T.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		e.T.Fatal(err)
	}
	out := Response{Status: res.StatusCode, Raw: string(raw), Header: res.Header}
	_ = json.Unmarshal(raw, &out.JSON)
	return out
}

// Must is Call with an expected status.
func (e *Env) Must(status int, method, path, token string, body any) Response {
	e.T.Helper()
	res := e.Call(method, path, token, body)
	if res.Status != status {
		e.T.Fatalf("%s %s: status %d, want %d: %s", method, path, res.Status, status, res.Raw)
	}
	return res
}

// User is an account with a valid token.
type User struct{ ID, Token, Name string }

// User creates an account.
func (e *Env) User(name string) User {
	e.T.Helper()
	r, err := auth.CreateUser(e.App, auth.Account{Email: name + "@example.test", Name: name, Password: "correct horse " + name})
	if err != nil {
		e.T.Fatal(err)
	}
	token, err := r.NewAuthToken()
	if err != nil {
		e.T.Fatal(err)
	}
	return User{r.Id, token, name}
}

// Company creates an organization through the API.
func (e *Env) Company(owner User, name string, demo bool) string {
	e.T.Helper()
	return e.Must(201, "POST", kit.Prefix+"/companies", owner.Token, map[string]any{"name": name, "demo": demo}).JSON["id"].(string)
}

// Join adds a user with a role by using a real invitation.
func (e *Env) Join(company string, inviter, user User, role string) {
	e.T.Helper()
	inv := e.Must(201, "POST", kit.Prefix+"/invitations", inviter.Token, map[string]any{"company": company, "role": role, "maxUses": 1})
	e.Must(200, "POST", kit.Prefix+"/invitations/accept", user.Token, map[string]any{"token": inv.JSON["token"], "shareLocation": true})
}

// Agent is a paired agent.
type Agent struct{ ID, Token string }

// Pair enrolls an agent for the user.
func (e *Env) Pair(company string, user User) Agent {
	e.T.Helper()
	code := e.Must(201, "POST", kit.Prefix+"/pairing/codes", user.Token, map[string]any{"company": company}).JSON["code"]
	res := e.Must(201, "POST", kit.Prefix+"/agents/pair", "", map[string]any{"code": code, "name": "PC of " + user.Name, "platform": "test", "version": "1"})
	return Agent{res.JSON["agentId"].(string), res.JSON["token"].(string)}
}

// Batch builds n one-second samples ending at end. The vehicle drives along +X at 72 km/h.
func Batch(session string, ordinal, firstSeq int64, n int, end time.Time, source string) *protocol.Batch {
	b := &protocol.Batch{SchemaVersion: 1, BatchID: "batch-" + kit.RandomCode(12), AgentSessionID: session,
		SessionOrdinal: ordinal, SentAt: time.Now().UTC()}
	for i := range n {
		seq := firstSeq + int64(i)
		b.Samples = append(b.Samples, protocol.Sample{
			Sequence: seq, CapturedAt: end.Add(-time.Duration(n-1-i) * time.Second).UTC(), Source: source, IsDriving: true,
			ProtocolVersion: protocol.Ptr("1.2"), VehicleRef: &protocol.VehicleRef{Key: "FixtureTruck", Name: "Fixture Truck", GameID: "4711"},
			Position: &protocol.Position{X: 20 * float64(seq), Y: 5}, SpeedKmh: protocol.Ptr(72.0),
			FuelL: protocol.Ptr(200 - 0.01*float64(seq)), FuelPercent: protocol.Ptr(50.0), Paused: protocol.Ptr(false),
		})
	}
	return b
}
