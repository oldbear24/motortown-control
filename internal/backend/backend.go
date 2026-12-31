// Package backend wires the application into an embedded PocketBase instance.
package backend

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/hook"

	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/cb"
	"github.com/oldbear24/motortown-control/internal/backend/challenges"
	"github.com/oldbear24/motortown-control/internal/backend/fleet"
	"github.com/oldbear24/motortown-control/internal/backend/goals"
	"github.com/oldbear24/motortown-control/internal/backend/ingest"
	"github.com/oldbear24/motortown-control/internal/backend/integrations"
	"github.com/oldbear24/motortown-control/internal/backend/jobs"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	_ "github.com/oldbear24/motortown-control/internal/backend/migrations" // registers the schema
	"github.com/oldbear24/motortown-control/internal/backend/orders"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
	"github.com/oldbear24/motortown-control/internal/backend/push"
	"github.com/oldbear24/motortown-control/internal/backend/races"
	"github.com/oldbear24/motortown-control/internal/backend/routing"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
	"github.com/oldbear24/motortown-control/internal/backend/worlds"
)

// Register installs all hooks, routes and jobs.
func Register(app core.App, cfg kit.Config, version string) *jobs.Runner {
	fleet.Register(app)
	routing.RegisterHooks(app)
	trips.RegisterHooks(app)
	auth.RegisterHooks(app, cfg)
	discord := integrations.NewDiscord(cfg.EncryptionKey)
	notify := push.New(app, cfg)
	runner := jobs.New(app, cfg, discord, notify)
	app.OnRecordAfterCreateSuccess("notifications").BindFunc(func(e *core.RecordEvent) error {
		m := push.Message{Kind: push.Warnings, Title: "Motor Town Fleet", Body: e.Record.GetString("message"), Path: "/", Tag: e.Record.GetString("dedupKey")}
		switch e.Record.GetString("type") {
		case "job_done":
			m.Kind, m.Title, m.Path = push.Jobs, "Job done", "/jobs"
		case "record_beaten":
			m.Kind, m.Title, m.Path = push.Records, "Best time beaten", "/challenges"
		case "goal_reached":
			m.Kind, m.Title, m.Path = push.Goals, "Goal reached", "/goals"
		case "badge_earned":
			m.Kind, m.Title, m.Path = push.Goals, "New badge", "/goals"
		}
		notify.Send([]string{e.Record.GetString("recipient")}, m)
		return e.Next()
	})

	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		// PocketBase would open its admin setup page in a browser and print a setup link.
		// Administrators are created with "server superuser create" instead.
		se.InstallerFunc = nil
		if err := applySettings(se.App, cfg); err != nil {
			return err
		}
		if err := auth.ApplyDiscord(se.App, cfg); err != nil {
			return err
		}
		se.Router.Bind(securityHeaders())
		auth.Register(se, cfg, version)
		agents := pairing.Register(se, cfg)
		ingest.Register(se, cfg, agents, notify)
		trips.Register(se)
		trips.RegisterTeam(se, agents)
		routing.Register(se, agents)
		worlds.Register(se)
		orders.Register(se, agents, notify)
		challenges.Register(se)
		races.Register(se)
		goals.Register(se)
		cb.Register(se, cfg, agents)
		if err := notify.Register(se); err != nil {
			return err
		}
		discord.Register(se)
		g := se.Router.Group(kit.Prefix)
		g.GET("/health", kit.Handle(health)).BindFunc(kit.NoActivityLog())
		g.GET("/capabilities", kit.Handle(func(e *core.RequestEvent) error { return capabilities(e, cfg) }))
		g.POST("/notifications/read", kit.Handle(markRead))
		g.GET("/ops/metrics", kit.Handle(func(e *core.RequestEvent) error { return metrics(e, runner) }))
		serveFrontend(se, cfg.PublicDir)
		return se.Next()
	})
	return runner
}

// applySettings makes the environment the source of truth for security settings.
func applySettings(app core.App, cfg kit.Config) error {
	s := app.Settings()
	s.Meta.AppName = "Motor Town Fleet Manager"
	s.Meta.AppURL = cfg.PublicURL
	s.RateLimits.Enabled = true
	s.RateLimits.Rules = []core.RateLimitRule{
		{Label: "*:auth", MaxRequests: 10, Duration: 60},
		{Label: "*:create", MaxRequests: 60, Duration: 60},
		{Label: "/api/", MaxRequests: 600, Duration: 10},
	}
	s.TrustedProxy.Headers = nil
	if cfg.TrustedProxyHeader != "" {
		s.TrustedProxy.Headers = []string{cfg.TrustedProxyHeader}
	}
	s.TrustedProxy.UseLeftmostIP = false
	s.SuperuserIPs = cfg.SuperuserIPs
	s.Batch.Enabled = false
	s.Backups.Cron = cfg.BackupCron
	s.Backups.CronMaxKeep = cfg.BackupKeep
	return app.Save(s)
}

// csp allows inline styles because the map and chart libraries position elements with
// them. Scripts, connections and map images are limited to this origin.
const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; " +
	"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

func securityHeaders() *hook.Handler[*core.RequestEvent] {
	return &hook.Handler[*core.RequestEvent]{Id: "fleetSecurityHeaders", Func: func(e *core.RequestEvent) error {
		h := e.Response.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=()")
		if !strings.HasPrefix(e.Request.URL.Path, "/_/") { // the admin UI sets its own policy
			h.Set("Content-Security-Policy", csp)
		}
		if strings.HasPrefix(e.App.Settings().Meta.AppURL, "https://") {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		return e.Next()
	}}
}

// serveFrontend serves the built SPA. Unknown paths return index.html for client-side
// routing, while unknown API paths stay JSON errors.
func serveFrontend(se *core.ServeEvent, dir string) {
	if _, err := os.Stat(filepath.Join(dir, "index.html")); err != nil {
		se.App.Logger().Warn("frontend build not found; only the API is served", "dir", dir)
		return
	}
	var files fs.FS = os.DirFS(dir)
	se.Router.GET("/{path...}", apis.Static(files, true)).BindFunc(func(e *core.RequestEvent) error {
		if strings.HasPrefix(e.Request.URL.Path, "/api/") {
			return e.NotFoundError("", nil)
		}
		if name, ok := strings.CutPrefix(e.Request.URL.Path, "/download/"); ok { // never answer with the web page
			if info, err := fs.Stat(files, "download/"+name); err != nil || info.IsDir() {
				return e.NotFoundError("", nil)
			}
			e.Response.Header().Set("Content-Disposition", "attachment")
		}
		if strings.HasPrefix(e.Request.URL.Path, "/assets/") { // file names contain a content hash
			e.Response.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			e.Response.Header().Set("Cache-Control", "no-cache")
		}
		return e.Next()
	}).Bind(apis.Gzip())
}

func health(e *core.RequestEvent) error {
	var one int
	if err := e.App.DB().NewQuery("SELECT 1").Row(&one); err != nil {
		return kit.Fail(http.StatusServiceUnavailable, "unhealthy", "The database is not available.")
	}
	return e.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// Capability is one row of the feature matrix.
type Capability struct {
	Field  string `json:"field"`
	Group  string `json:"group"`
	Status string `json:"status"` // observed | documented | unsupported | manual
	Source string `json:"source"`
	Note   string `json:"note"`
}

// documented lists the fields of the native protocol. A field becomes "observed" only
// when an agent of this company has actually received it.
var documented = []string{"position", "headingDeg", "speedKmh", "rpm", "gear", "fuelL", "fuelPercent", "energyKwh", "odometerKm",
	"grossWeightKg", "cargoWeightKg", "trailerCargoWeightKg", "trailerCount", "speedLimitKmh", "destinationDistanceM",
	"engineDamage", "coolantTempC", "engineOverheated", "aiDriving", "moneyBalance",
	"engineOutput", "fuelRateLph", "wheels", "environment", "race"}

const noAISource = "The game does not provide this field through supported sources available to this installation."

func capabilities(e *core.RequestEvent, cfg kit.Config) error {
	company := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	c, err := e.App.FindRecordById("companies", company)
	if err != nil {
		return kit.ErrNotFound
	}
	agents, err := e.App.FindAllRecords("agents", dbx.HashExp{"company": company, "revokedAt": ""})
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, a := range agents {
		var caps []string
		_ = a.UnmarshalJSONField("capabilities", &caps)
		for _, f := range caps {
			seen[f] = true
		}
	}
	source := "native_udp"
	if c.GetBool("isDemo") {
		source = "synthetic_demo"
	}
	var out []Capability
	for _, f := range documented {
		row := Capability{Field: f, Group: "own_vehicle", Status: "documented", Source: "native_udp",
			Note: "Described by the game's protocol; not received by your agents yet."}
		if seen[f] {
			row.Status, row.Source, row.Note = "observed", source, "Received by an agent of this organization."
		}
		out = append(out, row)
	}
	for _, f := range []string{"position", "speed", "status", "fuel", "cargo", "revenue"} {
		out = append(out, Capability{Field: f, Group: "ai_fleet", Status: "unsupported", Source: "none", Note: noAISource})
	}
	for _, f := range []string{"identity", "assignedRoute", "observation"} {
		out = append(out, Capability{Field: f, Group: "ai_fleet", Status: "manual", Source: "manual", Note: "Entered by your team."})
	}
	return e.JSON(http.StatusOK, map[string]any{
		"serverTime": time.Now().UTC(), "capabilities": out, "demo": c.GetBool("isDemo"),
		"thresholds": map[string]float64{"staleSeconds": cfg.StaleAfter.Seconds(), "lostSeconds": cfg.LostAfter.Seconds(),
			"agentOfflineSeconds": cfg.AgentOfflineAfter.Seconds()},
		"retention": map[string]float64{"sampleHours": cfg.SampleRetention.Hours(), "trackHours": cfg.TrackRetention.Hours()},
	})
}

func markRead(e *core.RequestEvent) error {
	var in struct {
		Company string `json:"company"`
	}
	if err := kit.Decode(e, 1<<10, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company)
	if err != nil {
		return err
	}
	unread, err := e.App.FindRecordsByFilter("notifications", "company = {:c} && recipient = {:u} && readAt = ''", "", 500, 0,
		dbx.Params{"c": in.Company, "u": user.Id})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, n := range unread {
		n.Set("readAt", now)
		if err := e.App.Save(n); err != nil {
			return err
		}
	}
	return e.NoContent(http.StatusNoContent)
}

// metrics is for operators. It contains no tenant data.
func metrics(e *core.RequestEvent, runner *jobs.Runner) error {
	if !e.HasSuperuserAuth() {
		return kit.ErrForbidden
	}
	counts := map[string]int64{}
	for _, t := range []string{"companies", "users", "agents", "sessions", "telemetry_samples", "trips", "trip_breadcrumbs"} {
		n, err := e.App.CountRecords(t)
		if err != nil {
			return err
		}
		counts[t] = n
	}
	size := func(name string) int64 {
		info, err := os.Stat(filepath.Join(e.App.DataDir(), name))
		if err != nil {
			return 0
		}
		return info.Size()
	}
	var newest time.Time
	if entries, err := os.ReadDir(filepath.Join(e.App.DataDir(), core.LocalBackupsDirName)); err == nil {
		times := make([]time.Time, 0, len(entries))
		for _, f := range entries {
			if info, err := f.Info(); err == nil && strings.HasSuffix(f.Name(), ".zip") {
				times = append(times, info.ModTime())
			}
		}
		if len(times) > 0 {
			newest = slices.MaxFunc(times, time.Time.Compare)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"rows": counts, "jobs": runner.Stats(), "newestBackup": newest,
		"databaseBytes": size("data.db") + size("data.db-wal"), "logBytes": size("auxiliary.db") + size("auxiliary.db-wal")})
}
