package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// The condition of the vehicle (tyre wear, engine damage, highest temperatures) is kept
// with each trip, because tracks are removed after a while.
func init() {
	pbm.Register(func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("trips")
		if err != nil {
			return err
		}
		c.Fields.Add(js("condition"))
		if err := app.Save(c); err != nil {
			return err
		}
		// Trips whose samples all still exist are calculated again. The others keep what they have.
		_, err = app.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE WHERE [[samplesPurged]] = FALSE AND [[sampleCount]] > 0
			AND [[sampleCount]] = (SELECT COUNT(*) FROM {{telemetry_samples}} t WHERE t.[[session]] = {{sessions}}.[[id]])`).Execute()
		return err
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("trips")
		if err != nil {
			return err
		}
		c.Fields.RemoveByName("condition")
		return app.Save(c)
	})
}
