package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// Time challenges, notifications on phones, and what deliveries paid.
func init() {
	added := map[string][]string{"handlings": {"paid", "fromId", "fromName", "loadedAt"}, "orders": {"earned"}}
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies", "users", "sessions"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		s.create("challenges", func(c *core.Collection) {
			c.Fields.Add(s.company(), text("name", 60, true), num("startX"), num("startY"), num("endX"), num("endY"), js("via"), num("radiusM"), s.rel("createdBy", "users", false, false))
			c.AddIndex("idx_challenges_company", false, "company", "")
			readRules(c, memberRule) // written through custom routes only
		})
		s.create("challenge_runs", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("challenge", "challenges", true, true), s.rel("session", "sessions", true, true), s.rel("driver", "users", false, false),
				num("sequence"), text("model", 128, false), date("startedAt", true), num("seconds"), num("lengthM"), js("maxSpeedKmh"))
			c.AddIndex("idx_challenge_runs_once", true, "challenge, session, sequence", "")
			c.AddIndex("idx_challenge_runs_best", false, "challenge, seconds", "")
			readRules(c, memberRule)
		})
		// A subscription belongs to a browser of a user. Nobody can read it through the API.
		s.create("push_subscriptions", func(c *core.Collection) {
			c.Fields.Add(s.rel("user", "users", true, true), text("endpoint", 1000, true), hidden(text("p256dh", 100, true)), hidden(text("auth", 40, true)), js("kinds"))
			c.AddIndex("idx_push_endpoint", true, "endpoint", "")
			c.AddIndex("idx_push_user", false, "user", "")
		})
		// Secrets that the server creates for itself, by their purpose.
		s.create("server_keys", func(c *core.Collection) {
			c.Fields.Add(text("purpose", 40, true), hidden(text("secret", 100, true)))
			c.AddIndex("idx_server_keys_purpose", true, "purpose", "")
		})
		if s.err != nil {
			return s.err
		}
		for name, fields := range map[string][]core.Field{
			"handlings": {js("paid"), text("fromId", 64, false), text("fromName", 80, false), date("loadedAt", false)},
			"orders":    {js("earned")},
		} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.Add(fields...)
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
		for _, name := range []string{"server_keys", "push_subscriptions", "challenge_runs", "challenges"} {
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
