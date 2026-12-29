package migrations

import (
	"fmt"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	pbm "github.com/pocketbase/pocketbase/migrations"
)

// Jobs for members (called orders here, because "jobs" are the background jobs), cargo
// that was loaded and unloaded, driving style, warnings, and the weekly summary.
func init() {
	pbm.Register(func(app core.App) error {
		s := &schema{app: app, ids: map[string]string{}}
		for _, name := range []string{"companies", "users", "sessions", "vehicles"} {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			s.ids[name] = c.Id
		}
		s.create("orders", func(c *core.Collection) {
			c.Fields.Add(
				s.company(), sel("status", true, "open", "taken", "done"), text("cargo", 64, false), text("cargoName", 80, true), js("amount"), js("targetKg"),
				text("fromId", 64, false), text("fromName", 80, true), num("fromX"), num("fromY"),
				text("toId", 64, false), text("toName", 80, true), num("toX"), num("toY"),
				text("chain", 80, false), text("note", 300, false), s.rel("createdBy", "users", false, false), s.rel("assignee", "users", false, false),
				date("takenAt", false), date("loadedAt", false), date("doneAt", false), num("deliveredKg"), num("deliveries"), boolean("automatic"),
			)
			c.AddIndex("idx_orders_company_status", false, "company, status", "")
			readRules(c, memberRule) // written through custom routes only
		})
		s.create("handlings", func(c *core.Collection) {
			c.Fields.Add(
				s.company(), s.rel("session", "sessions", true, true), s.rel("driver", "users", false, false), s.rel("vehicle", "vehicles", false, false),
				num("sequence"), date("at", true), num("kg"), js("position"), text("siteId", 64, false), text("siteName", 80, false), boolean("open"),
				s.rel("order", "orders", false, false),
			)
			c.AddIndex("idx_handlings_session_seq", true, "session, sequence", "")
			c.AddIndex("idx_handlings_driver", false, "company, driver, at", "")
			readRules(c, memberRule)
		})
		if s.err != nil {
			return s.err
		}
		worlds, err := app.FindCollectionByNameOrId("worlds")
		if err != nil {
			return err
		}
		s.ids["worlds"] = worlds.Id
		add := map[string][]core.Field{
			"route_graphs":        {s.rel("world", "worlds", false, true)}, // roads that came with a world
			"trips":               {js("stats")},
			"live_vehicle_states": {js("warnings"), js("rangeM")},
			"routes":              {boolean("driven")},
			"integration_configs": {boolean("weekly"), text("lastWeekly", 10, false)},
		}
		for name, fields := range add {
			c, err := app.FindCollectionByNameOrId(name)
			if err != nil {
				return err
			}
			c.Fields.Add(fields...)
			if err := app.Save(c); err != nil {
				return err
			}
		}
		if err := linkByNumber(app); err != nil {
			return err
		}
		// The first summary comes next Monday and not in the middle of a week.
		year, week := time.Now().UTC().ISOWeek()
		if _, err := app.DB().NewQuery(`UPDATE {{integration_configs}} SET [[weekly]] = TRUE, [[lastWeekly]] = {:w}`).Bind(dbx.Params{"w": fmt.Sprintf("%d-W%02d", year, week)}).Execute(); err != nil {
			return err
		}
		_, err = app.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE WHERE [[samplesPurged]] = FALSE AND [[sampleCount]] > 0
			AND [[sampleCount]] = (SELECT COUNT(*) FROM {{telemetry_samples}} t WHERE t.[[session]] = {{sessions}}.[[id]])`).Execute()
		return err
	}, func(app core.App) error {
		if err := unlinkByNumber(app); err != nil {
			return err
		}
		for name, fields := range map[string][]string{"route_graphs": {"world"}, "trips": {"stats"}, "live_vehicle_states": {"warnings", "rangeM"}, "routes": {"driven"}, "integration_configs": {"weekly", "lastWeekly"}} {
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
		for _, name := range []string{"handlings", "orders"} {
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

// linkByNumber makes links depend on the driver, the model and the number of the vehicle.
// Until 0.3.0, a number was wrongly thought to mean the same vehicle for every driver
// (ADR 0010). Such links are kept for the drivers who have driven the vehicle.
func linkByNumber(app core.App) error {
	links, err := app.FindCollectionByNameOrId("vehicle_links")
	if err != nil {
		return err
	}
	links.Fields.Add(text("gameVehicleId", 24, false)) // empty: the vehicle has no number
	links.RemoveIndex("idx_vehicle_links_model")
	links.AddIndex("idx_vehicle_links_number", true, "company, user, gameVehicleKey, gameVehicleId", "")
	if err := app.Save(links); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`INSERT OR IGNORE INTO {{vehicle_links}} ([[id]], [[company]], [[user]], [[vehicle]], [[gameVehicleKey]], [[gameVehicleId]], [[created]], [[updated]])
		SELECT 'n' || lower(hex(randomblob(7))), v.[[company]], s.[[driver]], v.[[id]], v.[[gameVehicleKey]], v.[[gameVehicleId]], v.[[updated]], v.[[updated]]
		FROM {{vehicles}} v JOIN {{sessions}} s ON s.[[vehicle]] = v.[[id]] AND s.[[driver]] != '' AND json_extract(s.[[vehicleRef]], '$.key') = v.[[gameVehicleKey]]
			AND json_extract(s.[[vehicleRef]], '$.gameId') = v.[[gameVehicleId]]
		WHERE v.[[autoLink]] = TRUE AND v.[[gameVehicleKey]] != '' AND CAST(v.[[gameVehicleId]] AS INTEGER) > 0 GROUP BY v.[[id]], s.[[driver]]`).Execute(); err != nil {
		return err
	}
	vehicles, err := app.FindCollectionByNameOrId("vehicles")
	if err != nil {
		return err
	}
	vehicles.Fields.RemoveByName("gameVehicleId")
	vehicles.Fields.RemoveByName("autoLink")
	return app.Save(vehicles)
}

func unlinkByNumber(app core.App) error {
	if _, err := app.DB().NewQuery(`DELETE FROM {{vehicle_links}} WHERE [[gameVehicleId]] != ''`).Execute(); err != nil {
		return err
	}
	links, err := app.FindCollectionByNameOrId("vehicle_links")
	if err != nil {
		return err
	}
	links.RemoveIndex("idx_vehicle_links_number")
	links.Fields.RemoveByName("gameVehicleId")
	links.AddIndex("idx_vehicle_links_model", true, "company, user, gameVehicleKey", "")
	if err := app.Save(links); err != nil {
		return err
	}
	vehicles, err := app.FindCollectionByNameOrId("vehicles")
	if err != nil {
		return err
	}
	vehicles.Fields.Add(text("gameVehicleId", 24, false), boolean("autoLink"))
	return app.Save(vehicles)
}
