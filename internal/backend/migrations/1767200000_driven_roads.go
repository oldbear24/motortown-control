package migrations

import (
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// driven_roads is the map that an organization draws by driving. A row is a short piece of
// a driven path. There is one row per 10 m cell, so it grows with the road network and not
// with the number of trips, and it does not say who drove there or when.
func init() {
	pbm.Register(func(app core.App) error {
		companies, err := app.FindCollectionByNameOrId("companies")
		if err != nil {
			return err
		}
		c := core.NewBaseCollection("driven_roads") // no rules: available through a custom route only
		c.Fields.Add(
			&core.RelationField{Name: "company", CollectionId: companies.Id, MaxSelect: 1, Required: true, CascadeDelete: true},
			num("cx"), num("cy"), num("x"), num("y"), num("px"), num("py"),
		)
		c.AddIndex("idx_driven_cell", true, "company, cx, cy", "")
		if err := app.Save(c); err != nil {
			return err
		}
		// Drives whose samples still exist are processed again, so that they appear on the map.
		_, err = app.DB().NewQuery("UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE WHERE [[samplesPurged]] = FALSE").Execute()
		return err
	}, func(app core.App) error {
		c, err := app.FindCollectionByNameOrId("driven_roads")
		if err != nil {
			return err
		}
		return app.Delete(c)
	})
}
