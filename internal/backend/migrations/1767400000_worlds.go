package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// worlds holds what an organization imported about its game world: cargo, production
// sites and stops. Images of the same import are map datasets that belong to it. Stops of
// a route can say which cargo is loaded or unloaded.
func init() {
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		s.create("worlds", func(c *core.Collection) {
			c.Fields.Add(
				s.company(), text("name", 80, true), text("version", 40, false), text("source", 300, true), text("license", 200, true),
				text("attribution", 300, false), num("cargoCount"), num("siteCount"), &core.JSONField{Name: "data", MaxSize: 4 << 20},
			)
			c.AddIndex("idx_worlds_company_name", true, "company, name", "")
			readRules(c, memberRule) // written by the import only
			c.DeleteRule = str(managers)
		})
		if s.err != nil {
			return s.err
		}
		maps, err := app.FindCollectionByNameOrId("map_datasets")
		if err != nil {
			return err
		}
		maps.Fields.Add(s.rel("world", "worlds", false, true))
		if err := app.Save(maps); err != nil {
			return err
		}
		stops, err := app.FindCollectionByNameOrId("route_stops")
		if err != nil {
			return err
		}
		stops.Fields.Add(text("cargo", 64, false), js("amount"))
		return app.Save(stops)
	}, func(app core.App) error {
		for name, fields := range map[string][]string{"map_datasets": {"world"}, "route_stops": {"cargo", "amount"}} {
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
		c, err := app.FindCollectionByNameOrId("worlds")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
