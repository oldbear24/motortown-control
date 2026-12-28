package auth

import (
	"encoding/json"
	"math"

	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/data/demo"
)

// seedDemo fills a demo organization with the fictional world, so that every page has
// something to show. Demo organizations accept simulated telemetry only.
func seedDemo(tx core.App, company, user string) error {
	create := func(collection string, values map[string]any) (*core.Record, error) {
		c, err := tx.FindCachedCollectionByNameOrId(collection)
		if err != nil {
			return nil, err
		}
		r := core.NewRecord(c)
		r.Set("company", company)
		r.Load(values)
		return r, tx.Save(r)
	}
	graph, err := create("route_graphs", map[string]any{"name": "Lomnice Bay roads", "version": "1", "graph": string(demo.Roads),
		"source": "Fictional demo world of this project", "license": "Part of this project"})
	if err != nil {
		return err
	}
	var g struct {
		Nodes []struct {
			ID   string
			X, Y float64
		}
	}
	if err := json.Unmarshal(demo.Roads, &g); err != nil {
		return err
	}
	at := map[string][2]float64{}
	for _, n := range g.Nodes {
		at[n.ID] = [2]float64{n.X, n.Y}
	}
	points, labels := map[string]string{}, map[string]string{}
	for _, p := range demo.Places {
		r, err := create("map_points", map[string]any{"label": p.Label, "type": p.Type, "x": at[p.Node][0], "y": at[p.Node][1], "source": "import"})
		if err != nil {
			return err
		}
		points[p.Node], labels[p.Node] = r.Id, p.Label
	}
	route := func(name, kind string, dwell float64, assumptions map[string]any, nodes ...string) (*core.Record, error) {
		r, err := create("routes", map[string]any{"name": name, "type": kind, "status": "active", "loop": true, "graph": graph.Id,
			"assumptions": assumptions, "stopCount": len(nodes), "updatedBy": user})
		if err != nil {
			return nil, err
		}
		for i, n := range nodes {
			if _, err := create("route_stops", map[string]any{"route": r.Id, "order": i, "x": math.Round(at[n][0]), "y": math.Round(at[n][1]),
				"label": labels[n], "dwellSeconds": dwell, "action": "stop", "point": points[n]}); err != nil {
				return nil, err
			}
		}
		return r, nil
	}
	bus, err := route("Line 7 Town loop", "bus", 20, map[string]any{}, "harbor", "market", "station", "mill", "depot")
	if err != nil {
		return err
	}
	gravel, err := route("Quarry run", "cargo", 60, map[string]any{"loadingMinutes": 3, "revenuePerCycle": 2400, "costPerHour": 900}, "depot", "quarry", "lake")
	if err != nil {
		return err
	}
	for _, v := range []map[string]any{
		{"label": "City bus 7", "model": "DEMO City Bus", "type": "bus", "driverType": "self", "assignedRoute": bus.Id, "capacity": 60,
			"gameVehicleKey": "DEMO_City_Bus", "gameVehicleId": "9001", "autoLink": true},
		{"label": "Tipper 2", "model": "DEMO Tipper", "type": "truck", "driverType": "human", "assignedRoute": gravel.Id,
			"gameVehicleKey": "DEMO_Tipper", "gameVehicleId": "9002", "autoLink": true},
		{"label": "Semi 1", "model": "DEMO Semi Truck", "type": "truck", "driverType": "self",
			"gameVehicleKey": "DEMO_Semi_Truck", "gameVehicleId": "9003", "autoLink": true},
		{"label": "Company bus 12", "model": "DEMO City Bus", "type": "bus", "driverType": "ai", "assignedRoute": bus.Id},
	} {
		v["active"] = true
		if _, err := create("vehicles", v); err != nil {
			return err
		}
	}
	return nil
}
