package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// vehicle_links says which fleet vehicle a driver means with a model. Vehicles that a
// player owns often have a negative ID in the game, which identifies nothing, so the
// driver decides: "when I drive this model, it is this vehicle".
func init() {
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies", "users", "vehicles"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		s.create("vehicle_links", func(c *core.Collection) {
			c.Fields.Add(s.company(), s.rel("user", "users", true, true), s.rel("vehicle", "vehicles", true, true), text("gameVehicleKey", 64, true))
			c.AddIndex("idx_vehicle_links_model", true, "company, user, gameVehicleKey", "")
			readRules(c, memberRule) // written when a drive is linked
		})
		return s.err
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("vehicle_links")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
