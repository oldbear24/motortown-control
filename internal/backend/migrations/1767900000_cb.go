package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// The CB radio. Every listener has an own copy of a message, as it was heard.
func init() {
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies", "users"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		s.create("cb_messages", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("user", "users", true, true), s.rel("sender", "users", true, true), num("channel"), text("text", 256, true), js("signal"))
			c.AddIndex("idx_cb_messages_user", false, "company, user, created", "")
			readRules(c, memberRule+` && user = @request.auth.id`) // written through custom routes only
		})
		return s.err
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("cb_messages")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
