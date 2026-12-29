package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// Learned speeds, what the balance was used for, problem places, goals, badges and laps.
func init() {
	added := map[string][]string{"trips": {"learnedTo"}, "challenge_runs": {"trace"}}
	trace := func() *core.JSONField { return &core.JSONField{Name: "trace", MaxSize: 512 << 10, Hidden: true} }
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies", "users", "sessions", "trips"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		// How fast a road was driven, by driver, model and load. No rules: only the server
		// reads it. The driver is no relation, because rows must stay unique without them.
		s.create("road_speeds", func(c *core.Collection) {
			c.Fields.Add(s.company(), text("driver", 15, false), text("model", 128, false), text("load", 8, false),
				num("cx"), num("cy"), num("dir"), num("seconds"), num("metres"), num("passes"))
			c.AddIndex("idx_road_speeds_cell", true, "company, cx, cy, dir, driver, model, load", "")
		})
		s.create("road_problems", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("trip", "trips", true, true), text("kind", 12, true), num("cx"), num("cy"), num("x"), num("y"), num("n"), num("amount"), date("at", true))
			c.AddIndex("idx_road_problems_cell", true, "trip, kind, cx, cy", "")
			c.AddIndex("idx_road_problems_time", false, "company, kind, at", "")
		})
		s.create("ledger", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("session", "sessions", true, true), s.rel("driver", "users", false, false), num("sequence"), date("at", true),
				sel("kind", true, "delivery", "income", "fuel", "road", "repair", "other"), num("amount"), js("fuelL"), js("energyKwh"), text("place", 80, false), js("position"), boolean("open"))
			c.AddIndex("idx_ledger_once", true, "session, kind, sequence", "")
			c.AddIndex("idx_ledger_time", false, "company, at", "")
			readRules(c, memberRule) // written by the server only
		})
		s.create("goals", func(c *core.Collection) {
			c.Fields.Add(s.company(), text("name", 60, false), sel("measure", true, "delivered", "distance", "jobs", "deliveries", "earned"), num("target"),
				sel("period", true, "week", "month"), boolean("repeat"), date("startsAt", true), s.rel("createdBy", "users", false, false), text("reachedFor", 10, false), date("reachedAt", false))
			c.AddIndex("idx_goals_company", false, "company", "")
			readRules(c, memberRule) // written through custom routes only
		})
		s.create("badges", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("user", "users", true, true), text("badge", 24, true), num("level"), date("at", true))
			c.AddIndex("idx_badges_once", true, "company, user, badge, level", "")
			readRules(c, memberRule)
		})
		s.create("race_tracks", func(c *core.Collection) {
			c.Fields.Add(s.company(), text("name", 60, true), text("kind", 24, true), num("startX"), num("startY"), num("endX"), num("endY"), num("lengthM"), js("marks"))
			c.AddIndex("idx_race_tracks_company", false, "company", "")
			readRules(c, memberRule)
		})
		s.create("race_laps", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("track", "race_tracks", true, true), s.rel("session", "sessions", true, true), s.rel("driver", "users", false, false), num("sequence"),
				text("model", 128, false), date("startedAt", true), num("seconds"), num("lengthM"), js("number"), js("maxSpeedKmh"), trace())
			c.AddIndex("idx_race_laps_once", true, "session, sequence", "")
			c.AddIndex("idx_race_laps_best", false, "track, seconds", "")
			readRules(c, memberRule)
		})
		if s.err != nil {
			return s.err
		}
		for name, field := range map[string]core.Field{"trips": &core.NumberField{Name: "learnedTo", Hidden: true}, "challenge_runs": trace()} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.Add(field)
			if err := app.Save(c); err != nil {
				return err
			}
		}
		// Trips whose samples are still complete get the new values.
		_, err := app.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE WHERE [[samplesPurged]] = FALSE AND [[sampleCount]] > 0
			AND [[sampleCount]] = (SELECT COUNT(*) FROM {{telemetry_samples}} t WHERE t.[[session]] = {{sessions}}.[[id]])`).Execute()
		return err
	}, func(app core.App) error {
		for name, fields := range added {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			for _, f := range fields {
				c.Fields.RemoveByName(f)
			}
			if err := app.Save(c); err != nil {
				return err
			}
		}
		for _, name := range []string{"race_laps", "race_tracks", "badges", "goals", "ledger", "road_problems", "road_speeds"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			if err := app.Delete(c); err != nil {
				return err
			}
		}
		return nil
	})
}
