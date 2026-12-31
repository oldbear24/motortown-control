package backend_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/routing"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/backend/worlds"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// smallWorld is fictional: a mine feeds a mill through its ore ramp.
func smallWorld(name string) *worlds.World {
	of := func(n float64, ids ...string) worlds.Amount { return worlds.Amount{Of: ids, N: n} }
	return &worlds.World{Format: 2, Name: name, Version: "1", Source: "own drawing", License: "own",
		Images: []worlds.Image{{File: "west.png", WidthPx: 40, HeightPx: 20, MinX: -400, MinY: -100, MaxX: 0, MaxY: 100}, {File: "east.png", WidthPx: 40, HeightPx: 20, MaxX: 400, MinY: -100, MaxY: 100}},
		Data: worlds.Data{
			Cargos: []worlds.Cargo{{ID: "Ore", Name: "Ore", MassKg: protocol.Ptr(1000.0)}, {ID: "Coil", Name: "Coil"}, {ID: "Fuel", Name: "Fuel"}},
			Sites: []worlds.Site{
				{ID: "mine", Name: "North Mine", Kind: "Mine", X: -100, Y: 20, Accepts: []string{"Fuel"}, Recipes: []worlds.Recipe{{Out: []worlds.Amount{of(1, "Ore")}, Seconds: 60}, {In: []worlds.Amount{of(1, "Fuel")}, Speed: 2, Seconds: 600}}},
				{ID: "ramp", Name: "Ore Ramp", Kind: "Drop", X: 200, Y: 30, Accepts: []string{"Ore"}, Feeds: []string{"mill"}},
				{ID: "mill", Name: "Mill", Kind: "Mill", X: 210, Y: 40, Recipes: []worlds.Recipe{{In: []worlds.Amount{of(20, "Ore")}, Out: []worlds.Amount{of(1, "Coil")}, Seconds: 120}}},
			},
			Stops:  []worlds.Stop{{Name: "Town Hall", X: 5, Y: 5}},
			Places: []worlds.Place{{Kind: "fuel", Name: "Fuel station", X: 50, Y: 0, Note: "Diesel"}, {Kind: "town", Name: "Northtown", X: 0, Y: 0}},
		}}
}

func picture() []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 20))); err != nil {
		panic(err)
	}
	return b.Bytes()
}

func zipOf(t testing.TB, files map[string][]byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, content := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func worldFile(t testing.TB, w *worlds.World) []byte {
	t.Helper()
	raw, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"world.json": raw}
	for _, i := range w.Images {
		files[i.File] = picture()
	}
	return zipOf(t, files)
}

func TestWorldImport(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company, other := e.Company(owner, "Org", false), e.Company(owner, "Other", false)
	path := api + "/worlds/import?company=" + company
	island := smallWorld("Island")
	island.Roads = []byte(`{"nodes":[{"id":"a","x":-100,"y":0},{"id":"b","x":-100,"y":300},{"id":"c","x":200,"y":300},{"id":"d","x":200,"y":0}],"edges":[{"from":"a","to":"b","twoWay":true},{"from":"b","to":"c","twoWay":true},{"from":"c","to":"d","twoWay":true}]}`)
	for _, c := range []string{company, other} {
		r := e.Must(201, "POST", api+"/worlds/import?company="+c, owner.Token, worldFile(t, island))
		if r.JSON["roads"] != 6.0 {
			t.Fatalf("%s", r.Raw)
		}
		if r.JSON["images"] != 2.0 || r.JSON["sites"] != 3.0 || r.JSON["cargos"] != 3.0 || r.JSON["stops"] != 1.0 {
			t.Fatalf("%s", r.Raw)
		}
	}
	maps, err := e.App.FindAllRecords("map_datasets", dbx.HashExp{"company": company})
	if err != nil || len(maps) != 2 {
		t.Fatalf("%d images, %v", len(maps), err)
	}
	for _, m := range maps {
		var transform routing.Transform
		if err := m.UnmarshalJSONField("transform", &transform); err != nil || m.GetString("calibrationState") != "validated" || transform.A != 10 || transform.E != 10 ||
			(transform.C != -400 && transform.C != 0) || transform.F != -100 {
			t.Fatalf("%s: %s %+v %v", m.GetString("name"), m.GetString("calibrationState"), transform, err)
		}
	}
	world := e.Must(200, "GET", records("worlds")+"?filter="+"(company='"+company+"')", owner.Token, nil)
	if !strings.Contains(world.Raw, `"feeds":["mill"]`) || total(t, world) != 1 {
		t.Fatalf("%s", world.Raw)
	}

	way := e.Must(200, "POST", api+"/routes/distances", owner.Token, map[string]any{"company": company, "pairs": []any{[]any{-100, 20, 200, 30}}}).JSON["distances"].([]any)[0].(map[string]any)
	if way["road"] != true || way["m"].(float64) != 850 {
		t.Fatalf("%v", way)
	}

	// Importing it again replaces the old version of this organization only.
	next := smallWorld("Island")
	next.Version, next.Images = "2", next.Images[:1]
	e.Must(201, "POST", path, owner.Token, worldFile(t, next))
	for c, want := range map[string]int64{company: 1, other: 2} {
		if n, _ := e.App.CountRecords("map_datasets", dbx.HashExp{"company": c}); n != want {
			t.Fatalf("%d images, want %d", n, want)
		}
	}
	if n, _ := e.App.CountRecords("route_graphs", dbx.HashExp{"company": company}); n != 0 {
		t.Fatal("the roads of the old version are left")
	}
	id := e.Must(200, "GET", records("worlds")+"?filter="+"(company='"+company+"')", owner.Token, nil).JSON["items"].([]any)[0].(map[string]any)["id"].(string)
	e.Must(204, "DELETE", records("worlds")+"/"+id, owner.Token, nil)
	if n, _ := e.App.CountRecords("map_datasets", dbx.HashExp{"company": company}); n != 0 {
		t.Fatalf("%d images left", n)
	}

	raw := func(edit func(w *worlds.World)) []byte {
		w := smallWorld("Island")
		edit(w)
		return worldFile(t, w)
	}
	valid, _ := json.Marshal(smallWorld("Island"))
	for name, file := range map[string][]byte{
		"no zip":            []byte("hello"),
		"no description":    zipOf(t, map[string][]byte{"x.txt": []byte("x")}),
		"missing image":     zipOf(t, map[string][]byte{"world.json": valid}),
		"image is a script": zipOf(t, map[string][]byte{"world.json": valid, "west.png": []byte("<svg onload=alert(1)>"), "east.png": picture()}),
		"unknown field":     zipOf(t, map[string][]byte{"world.json": []byte(`{"format":1,"evil":1}`)}),
		"huge description":  zipOf(t, map[string][]byte{"world.json": bytes.Repeat([]byte(" "), 5<<20)}),
		"format":            raw(func(w *worlds.World) { w.Format = 3 }),
		"no name":           raw(func(w *worlds.World) { w.Name = "" }),
		"unknown cargo":     raw(func(w *worlds.World) { w.Sites[0].Accepts = []string{"Gold"} }),
		"unknown site":      raw(func(w *worlds.World) { w.Sites[1].Feeds = []string{"nowhere"} }),
		"double site":       raw(func(w *worlds.World) { w.Sites[1].ID = "mine" }),
		"empty recipe":      raw(func(w *worlds.World) { w.Sites[0].Recipes = []worlds.Recipe{{}} }),
		"nothing of it":     raw(func(w *worlds.World) { w.Sites[0].Recipes[0].Out[0].N = 0 }),
		"mirrored image":    raw(func(w *worlds.World) { w.Images[0].MaxX = -500 }),
		"broken roads":      raw(func(w *worlds.World) { w.Roads = []byte(`{"nodes":[{"id":"a"}],"edges":[]}`) }),
		"strange place":     raw(func(w *worlds.World) { w.Places[0].Kind = "<b>" }),
		"far away":          raw(func(w *worlds.World) { w.Stops[0].X = 1e9 }),
	} {
		if r := e.Call("POST", path, owner.Token, file); r.Status != 400 || r.JSON["code"] != "invalid_request" {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	if n, _ := e.App.CountRecords("worlds", dbx.HashExp{"company": company}); n != 0 {
		t.Error("a refused file left something behind")
	}
}

// The Windows app gets the images of its own organization only.
func TestMapsOfTheApp(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, stranger := e.User("owner"), e.User("stranger")
	company, other := e.Company(owner, "Org", false), e.Company(stranger, "Other", false)
	mine, foreign := e.Pair(company, owner), e.Pair(other, stranger)
	e.Must(201, "POST", api+"/worlds/import?company="+company, owner.Token, worldFile(t, smallWorld("Island")))
	e.Must(200, "POST", records("map_points"), owner.Token, map[string]any{"company": company, "label": "Our yard", "type": "garage", "x": 7, "y": 8, "source": "manual"})
	answer := e.Must(200, "GET", api+"/agents/maps", mine.Token, nil).JSON
	places, sites := answer["places"].([]any), 0
	for _, p := range places {
		if p.(map[string]any)["kind"] == "site" {
			sites++
		}
	}
	if own := places[len(places)-1].(map[string]any); len(places) != 3+sites || sites == 0 || places[0].(map[string]any)["note"] != "Diesel" || own["kind"] != "garage" || own["name"] != "Our yard" || own["x"] != 7.0 {
		t.Fatalf("%v", places)
	}
	list := answer["maps"].([]any)
	if len(list) != 2 || list[0].(map[string]any)["transform"].(map[string]any)["a"] != 10.0 {
		t.Fatalf("%v", list)
	}
	path := api + "/agents/maps/" + list[0].(map[string]any)["id"].(string)
	if r := e.Must(200, "GET", path, mine.Token, nil); r.Raw != string(picture()) || r.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("%d bytes of %s", len(r.Raw), r.Header.Get("Content-Type"))
	}
	if n := len(e.Must(200, "GET", api+"/agents/maps", foreign.Token, nil).JSON["maps"].([]any)); n != 0 {
		t.Fatalf("%d images of another organization", n)
	}
	e.Must(404, "GET", path, foreign.Token, nil)
	for _, token := range []string{"", owner.Token} { // only a paired app may use this
		e.Must(401, "GET", path, token, nil)
		e.Must(401, "GET", api+"/agents/maps", token, nil)
	}
}

func TestRouteWithCargo(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	save := func(status int, cargo string, amount any) testutil.Response {
		return e.Must(status, "POST", api+"/routes/save", owner.Token, map[string]any{"company": company, "name": "Ore", "type": "cargo", "status": "active",
			"stops": []any{map[string]any{"x": 1, "y": 2, "label": "Mine", "action": "load", "cargo": cargo, "amount": amount}, map[string]any{"x": 3, "y": 4, "label": "Mill", "action": "unload", "cargo": cargo}}})
	}
	id := save(200, "Ore", 12).JSON["id"].(string)
	stops, err := e.App.FindRecordsByFilter("route_stops", "route = {:r}", "order", 0, 0, dbx.Params{"r": id})
	if err != nil || len(stops) != 2 || stops[0].GetString("cargo") != "Ore" || jsonNumber(t, stops[0], "amount") != 12 {
		t.Fatalf("%v %v", stops, err)
	}
	var unknown *float64
	if err := stops[1].UnmarshalJSONField("amount", &unknown); err != nil || unknown != nil {
		t.Fatal("an amount that was not entered must stay unknown")
	}
	save(400, "Ore", 0)
	save(400, strings.Repeat("x", 65), 1)
}

// An export has to be complete although it is written page by page.
func TestExportOfManyRecords(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f := populate(e, owner, "Org")
	err := e.App.RunInTransaction(func(tx core.App) error {
		for i := range 1203 {
			if _, err := tx.DB().Insert("trip_breadcrumbs", dbx.Params{"id": fmt.Sprintf("crumb%010d", i), "company": f.company, "trip": f.ids["trips"], "sequence": 10_000 + i,
				"capturedAt": "2026-12-28 15:00:00.000Z", "position": "null", "metrics": `{"speedKmh":1}`, "created": "2026-12-28 15:00:00.000Z", "updated": "2026-12-28 15:00:00.000Z"}).Execute(); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := e.App.CountRecords("trip_breadcrumbs", dbx.HashExp{"company": f.company})
	r := e.Must(200, "GET", api+"/companies/"+f.company+"/export", owner.Token, nil)
	if r.JSON == nil {
		t.Fatalf("the export is not valid JSON: %.200s", r.Raw)
	}
	seen := map[string]bool{}
	for _, row := range r.JSON["trip_breadcrumbs"].([]any) {
		seen[row.(map[string]any)["id"].(string)] = true
	}
	if int64(len(seen)) != want || len(r.JSON["vehicles"].([]any)) != 1 || len(r.JSON["worlds"].([]any)) != 1 || r.JSON["company"].(map[string]any)["name"] != "Org" {
		t.Fatalf("%d of %d points", len(seen), want)
	}
}
