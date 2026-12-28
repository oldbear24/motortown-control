// Package migrations creates the application schema. The committed migrations are the
// source of truth: do not change collections in the admin UI.
package migrations

import (
	"fmt"
	"strings"

	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
	"github.com/pocketbase/pocketbase/tools/types"
)

// Rules are evaluated by PocketBase for REST and for every realtime subscriber.
// Both conditions of a role rule use the same back-relation path, so PocketBase joins
// the memberships table once and they have to match the same membership row. The access
// tests cover this: a viewer in a company that also has an owner must be denied.
const memberRule = `@request.auth.id != "" && company.memberships_via_company.user ?= @request.auth.id`

func roleRule(roles ...string) string {
	parts := make([]string, len(roles))
	for i, r := range roles {
		parts[i] = fmt.Sprintf(`company.memberships_via_company.role ?= "%s"`, r)
	}
	return memberRule + " && (" + strings.Join(parts, " || ") + ")"
}

var (
	managers = roleRule("owner", "admin")
	planners = roleRule("owner", "admin", "dispatcher")
)

const sameCompany = ` && @request.body.company:changed = false`

func str(s string) *string { return types.Pointer(s) }

type schema struct {
	app core.App
	ids map[string]string
	err error
}

// create saves a base collection and remembers its id for relations.
func (s *schema) create(name string, build func(c *core.Collection)) {
	if s.err != nil {
		return
	}
	c := core.NewBaseCollection(name)
	build(c)
	c.Fields.Add(
		&core.AutodateField{Name: "created", OnCreate: true},
		&core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true},
	)
	if err := s.app.Save(c); err != nil {
		s.err = fmt.Errorf("create %s: %w", name, err)
		return
	}
	s.ids[name] = c.Id
}

func (s *schema) rel(name, target string, required, cascade bool) *core.RelationField {
	id, ok := s.ids[target]
	if !ok && s.err == nil {
		s.err = fmt.Errorf("unknown relation target %q", target)
	}
	return &core.RelationField{Name: name, CollectionId: id, MaxSelect: 1, Required: required, CascadeDelete: cascade}
}

// company is the tenant relation carried by every tenant-owned record.
func (s *schema) company() *core.RelationField { return s.rel("company", "companies", true, true) }

func text(name string, max int, required bool) *core.TextField {
	return &core.TextField{Name: name, Max: max, Required: required}
}
func sel(name string, required bool, values ...string) *core.SelectField {
	return &core.SelectField{Name: name, Values: values, MaxSelect: 1, Required: required}
}

// js is used for structured data and for every number that may be unknown (ADR 0003).
func js(name string) *core.JSONField             { return &core.JSONField{Name: name, MaxSize: 64 << 10} }
func num(name string) *core.NumberField          { return &core.NumberField{Name: name} }
func boolean(name string) *core.BoolField        { return &core.BoolField{Name: name} }
func date(name string, req bool) *core.DateField { return &core.DateField{Name: name, Required: req} }
func hidden(f *core.TextField) *core.TextField   { f.Hidden = true; return f }

func readRules(c *core.Collection, rule string) { c.ListRule, c.ViewRule = str(rule), str(rule) }

func init() {
	pbm.Register(up, down)
}

func up(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}
	s := &schema{app: app, ids: map[string]string{"users": users.Id}}

	s.create("companies", func(c *core.Collection) {
		c.Fields.Add(
			text("name", 80, true), s.rel("owner", "users", true, false), text("timezone", 64, false),
			text("currencyLabel", 12, false), text("defaultMap", 15, false), boolean("isDemo"),
		)
	})
	s.create("memberships", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("user", "users", true, true),
			sel("role", true, "owner", "admin", "dispatcher", "viewer"), boolean("shareLocation"),
		)
		c.AddIndex("idx_memberships_company_user", true, "company, user", "")
		c.AddIndex("idx_memberships_user", false, "user", "")
	})
	s.create("invitations", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("createdBy", "users", true, true), sel("role", true, "admin", "dispatcher", "viewer"),
			text("label", 80, false), text("selector", 32, true), hidden(text("digest", 64, true)),
			date("expiresAt", true), num("maxUses"), num("useCount"), date("revokedAt", false),
		)
		c.AddIndex("idx_invitations_selector", true, "selector", "")
		c.AddIndex("idx_invitations_company", false, "company", "")
	})
	s.create("agents", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("registeredBy", "users", true, true), text("name", 60, true),
			text("platform", 40, false), text("version", 40, false), js("capabilities"),
			date("lastSeen", false), sel("gameState", false, "no_data", "invalid", "receiving", "interrupted"),
			js("health"), num("clockOffsetMs"), date("revokedAt", false),
		)
		c.AddIndex("idx_agents_company", false, "company", "")
	})
	s.create("pairing_codes", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("createdBy", "users", true, true), text("selector", 32, true),
			hidden(text("digest", 64, true)), date("expiresAt", true), num("attemptCount"), date("usedAt", false),
		)
		c.AddIndex("idx_pairing_selector", true, "selector", "")
	})
	s.create("agent_credentials", func(c *core.Collection) {
		c.Fields.Add(
			s.rel("agent", "agents", true, true), hidden(text("digest", 64, true)),
			date("expiresAt", true), date("firstUsedAt", false), date("revokedAt", false),
		)
		c.AddIndex("idx_credentials_agent", false, "agent", "")
	})
	s.create("game_servers", func(c *core.Collection) {
		c.Fields.Add(s.company(), text("name", 80, true), sel("mode", true, "public", "private"), text("notes", 1000, false))
		c.AddIndex("idx_servers_company", false, "company", "")
	})
	s.create("map_datasets", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), text("name", 80, true), text("version", 40, false), sel("kind", true, "image", "grid"),
			&core.FileField{Name: "image", MaxSelect: 1, MaxSize: 40 << 20, Protected: true,
				MimeTypes: []string{"image/png", "image/jpeg", "image/webp"}},
			num("widthPx"), num("heightPx"), text("source", 300, true), text("license", 200, true),
			text("attribution", 300, false), js("calibrationPoints"), js("transform"),
			js("residualM"), sel("calibrationState", false, "none", "approximate", "validated"),
		)
		c.AddIndex("idx_maps_company", false, "company", "")
	})
	s.create("map_points", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), text("label", 80, true),
			sel("type", true, "depot", "bus_stop", "delivery", "fuel", "garage", "taxi", "landmark", "other"),
			num("x"), num("y"), js("z"), sel("source", true, "manual", "telemetry", "import"), boolean("verified"),
			text("notes", 500, false),
		)
		c.AddIndex("idx_points_company", false, "company", "")
	})
	s.create("route_graphs", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), text("name", 80, true), text("version", 40, false), text("source", 300, true),
			text("license", 200, true), text("checksum", 64, false), num("nodeCount"), num("edgeCount"),
			&core.JSONField{Name: "graph", MaxSize: 20 << 20, Hidden: true},
		)
		c.AddIndex("idx_graphs_company", false, "company", "")
	})
	s.create("routes", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), text("name", 80, true), sel("type", true, "bus", "cargo", "taxi", "other"), boolean("loop"),
			sel("status", true, "draft", "active", "archived"), js("assumptions"), text("notes", 2000, false),
			s.rel("graph", "route_graphs", false, false), num("stopCount"), s.rel("updatedBy", "users", false, false),
		)
		c.AddIndex("idx_routes_company", false, "company", "")
	})
	s.create("route_stops", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("route", "routes", true, true), num("order"), num("x"), num("y"), text("label", 80, false),
			num("dwellSeconds"), sel("action", false, "stop", "load", "unload", "refuel", "waypoint"),
			s.rel("point", "map_points", false, false),
		)
		c.AddIndex("idx_stops_route_order", true, "`route`, `order`", "")
	})
	s.create("vehicles", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), text("label", 60, true), text("model", 80, false),
			sel("type", true, "car", "truck", "bus", "taxi", "trailer", "emergency", "other"),
			sel("driverType", true, "self", "human", "ai", "unassigned"), s.rel("assignedUser", "users", false, false),
			js("capacity"), boolean("active"), s.rel("assignedRoute", "routes", false, false), text("notes", 2000, false),
			// Set by the user when linking a live session. autoLink applies only to an exact match.
			text("gameVehicleKey", 64, false), text("gameVehicleId", 24, false), boolean("autoLink"),
			// Manual observation. The author and time are filled in by the server.
			sel("observedStatus", false, "driving", "idle", "loading", "stuck", "parked", "unknown"),
			text("observedNote", 300, false), date("observedAt", false), s.rel("observedBy", "users", false, false),
		)
		c.AddIndex("idx_vehicles_company", false, "company", "")
	})
	s.create("sessions", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("agent", "agents", true, true), s.rel("driver", "users", false, false),
			text("agentSessionId", 64, true), num("ordinal"), s.rel("server", "game_servers", false, false),
			s.rel("vehicle", "vehicles", false, false), sel("vehicleLink", false, "manual", "remembered"),
			js("vehicleRef"), sel("source", true, "native_udp", "synthetic_demo"), text("protocolVersion", 16, false),
			date("startedAt", true), date("endedAt", false), sel("endReason", false, "agent", "timeout"),
			date("lastCapturedAt", false), date("lastReceivedAt", false), num("lastSequence"), num("sampleCount"),
			num("clockOffsetMs"), boolean("dirty"), boolean("rebuild"), boolean("samplesPurged"), js("excludedTrips"),
		)
		c.AddIndex("idx_sessions_agent_sid", true, "agent, agentSessionId", "")
		c.AddIndex("idx_sessions_company_started", false, "company, startedAt", "")
		c.AddIndex("idx_sessions_dirty", false, "dirty", "dirty = TRUE")
	})
	s.create("live_vehicle_states", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("agent", "agents", true, true), s.rel("driver", "users", false, false),
			s.rel("vehicle", "vehicles", false, false), s.rel("session", "sessions", false, true),
			sel("source", true, "native_udp", "synthetic_demo"), js("vehicleRef"), js("metrics"), js("position"),
			sel("status", true, "driving", "stopped", "paused", "ended"), num("ordinal"), num("sequence"),
			date("observedAt", true), date("receivedAt", true), boolean("positionWithheld"),
		)
		c.AddIndex("idx_live_agent", true, "agent", "")
		c.AddIndex("idx_live_company", false, "company", "")
	})
	s.create("telemetry_samples", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("agent", "agents", true, true), s.rel("session", "sessions", true, true),
			num("sequence"), date("capturedAt", true), date("receivedAt", true), js("data"),
		)
		c.AddIndex("idx_samples_dedup", true, "session, sequence", "")
		c.AddIndex("idx_samples_captured", false, "capturedAt", "")
	})
	s.create("trips", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("session", "sessions", true, true), s.rel("driver", "users", false, false),
			s.rel("vehicle", "vehicles", false, false), js("vehicleRef"), num("tripIndex"),
			sel("state", true, "active", "completed"), sel("source", true, "native_udp", "synthetic_demo"),
			num("startSequence"), num("endSequence"), date("startedAt", true), date("endedAt", true),
			num("durationS"), num("movingS"), num("pausedS"), num("sampleCount"),
			js("distanceM"), sel("distanceMethod", false, "position", "odometer", "speed_estimate"),
			js("odometerDistanceM"), js("maxSpeedKmh"), js("avgMovingSpeedKmh"), js("fuelUsedL"), js("energyUsedKwh"),
			js("balanceChange"), js("quality"), js("earnings"), js("costs"), text("notes", 2000, false),
		)
		c.AddIndex("idx_trips_session_index", true, "session, tripIndex", "")
		c.AddIndex("idx_trips_company_started", false, "company, startedAt", "")
	})
	s.create("trip_breadcrumbs", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("trip", "trips", true, true), num("sequence"), date("capturedAt", true),
			js("position"), js("metrics"),
		)
		c.AddIndex("idx_breadcrumbs_trip_seq", true, "trip, sequence", "")
		c.AddIndex("idx_breadcrumbs_captured", false, "capturedAt", "")
	})
	s.create("notifications", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("recipient", "users", true, true), text("type", 40, true), text("dedupKey", 120, true),
			sel("severity", true, "info", "warning", "critical"), text("message", 300, true),
			text("sourceType", 40, false), text("sourceId", 15, false), date("readAt", false),
		)
		c.AddIndex("idx_notifications_recipient", false, "recipient, created", "")
		c.AddIndex("idx_notifications_dedup", false, "recipient, dedupKey, created", "")
	})
	s.create("integration_configs", func(c *core.Collection) {
		c.Fields.Add(s.company(), sel("type", true, "discord"), boolean("enabled"), hidden(text("secret", 4000, false)))
		c.AddIndex("idx_integrations_company_type", true, "company, type", "")
	})
	s.create("audit_events", func(c *core.Collection) {
		c.Fields.Add(
			s.company(), s.rel("actor", "users", false, false), text("action", 60, true),
			text("objectType", 40, false), text("objectId", 64, false), text("detail", 300, false),
		)
		c.AddIndex("idx_audit_company", false, "company, created", "")
	})
	if s.err != nil {
		return s.err
	}
	return applyRules(app)
}

// applyRules runs after every collection exists because rules reference back-relations.
// A nil rule means superusers only; such data is reachable only through custom routes.
func applyRules(app core.App) error {
	rules := map[string]func(c *core.Collection){
		"companies": func(c *core.Collection) {
			readRules(c, `@request.auth.id != "" && memberships_via_company.user ?= @request.auth.id`)
			c.UpdateRule = str(`@request.auth.id != "" && memberships_via_company.user ?= @request.auth.id && ` +
				`(memberships_via_company.role ?= "owner" || memberships_via_company.role ?= "admin") && ` +
				`@request.body.owner:changed = false && @request.body.isDemo:changed = false`)
		},
		"memberships":  func(c *core.Collection) { readRules(c, memberRule) },
		"invitations":  func(c *core.Collection) { readRules(c, managers) },
		"agents":       func(c *core.Collection) { readRules(c, memberRule) },
		"game_servers": func(c *core.Collection) { crud(c, planners) },
		"map_datasets": func(c *core.Collection) { crud(c, managers) },
		"map_points":   func(c *core.Collection) { crud(c, planners) },
		"route_graphs": func(c *core.Collection) { // uploaded through a custom endpoint, then immutable
			readRules(c, memberRule)
			c.DeleteRule = str(managers)
		},
		"vehicles": func(c *core.Collection) { crud(c, planners) },
		"routes": func(c *core.Collection) { // writes go through the transactional save endpoint
			readRules(c, memberRule)
			c.DeleteRule = str(planners)
		},
		"route_stops":         func(c *core.Collection) { readRules(c, memberRule) },
		"sessions":            func(c *core.Collection) { readRules(c, memberRule) },
		"live_vehicle_states": func(c *core.Collection) { readRules(c, memberRule) },
		"trips": func(c *core.Collection) {
			readRules(c, memberRule)
			c.DeleteRule = str(`(` + managers + `) || (` + memberRule + ` && driver = @request.auth.id)`)
		},
		"notifications": func(c *core.Collection) {
			readRules(c, memberRule+` && recipient = @request.auth.id`)
			c.DeleteRule = str(memberRule + ` && recipient = @request.auth.id`)
		},
		"audit_events": func(c *core.Collection) { readRules(c, managers) },
		"users": func(c *core.Collection) {
			// Members of a shared company see each other's name. E-mail stays hidden because
			// emailVisibility is forced off.
			readRules(c, `@request.auth.id != "" && (id = @request.auth.id || `+
				`memberships_via_user.company.memberships_via_company.user ?= @request.auth.id)`)
			c.ListRule = str(`id = @request.auth.id`)
			c.Fields.RemoveByName("avatar") // unused; no need to accept image uploads from everybody
			c.CreateRule = nil              // registration uses custom routes
			c.UpdateRule = str(`id = @request.auth.id && @request.body.verified:changed = false`)
			c.DeleteRule = nil
			c.PasswordAuth.Enabled = true
			c.OTP.Enabled = false
			if f, ok := c.Fields.GetByName("password").(*core.PasswordField); ok {
				f.Min = 10
			}
		},
	}
	for name, apply := range rules {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			return err
		}
		apply(c)
		if err := app.Save(c); err != nil {
			return fmt.Errorf("rules of %s: %w", name, err)
		}
	}
	return nil
}

func crud(c *core.Collection, write string) {
	readRules(c, memberRule)
	c.CreateRule, c.UpdateRule, c.DeleteRule = str(write), str(write+sameCompany), str(write)
}

func down(app core.App) error {
	for _, name := range []string{"audit_events", "integration_configs", "notifications", "trip_breadcrumbs", "trips",
		"telemetry_samples", "live_vehicle_states", "sessions", "vehicles", "route_stops", "routes", "route_graphs",
		"map_points", "map_datasets", "game_servers", "agent_credentials", "pairing_codes", "agents", "invitations",
		"memberships", "companies"} {
		c, err := app.FindCollectionByNameOrId(name)
		if err != nil {
			continue
		}
		if err := app.Delete(c); err != nil {
			return err
		}
	}
	return nil
}
