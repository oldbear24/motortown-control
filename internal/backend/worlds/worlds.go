// Package worlds imports a description of the game world that an organization provides:
// map images with their place in the world, cargo, production sites and stops. The
// project itself contains no data of the game (ADR 0007).
package worlds

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/routing"
)

// Format is the newest version of the file that this server reads. Version 2 added places.
const Format = 2

const (
	fileLimit  = 64 << 20
	dataLimit  = 4 << 20
	imageLimit = 40 << 20
	dataName   = "world.json"
)

// World is the content of world.json. Coordinates are the game's, in metres.
type World struct {
	Format      int     `json:"format"`
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	Source      string  `json:"source"`
	License     string  `json:"license"`
	Attribution string  `json:"attribution"`
	Images      []Image `json:"images"`
	// Roads is a network in the form of an imported road file (format 2).
	Roads json.RawMessage `json:"roads,omitempty"`
	Data
}

// Data is the part that the pages use.
type Data struct {
	Cargos []Cargo `json:"cargos"`
	Sites  []Site  `json:"sites"`
	Stops  []Stop  `json:"stops"`
	Places []Place `json:"places"`
}

// Image is a map image. Its edges are parallel to the axes of the world.
type Image struct {
	File     string  `json:"file"`
	WidthPx  int     `json:"widthPx"`
	HeightPx int     `json:"heightPx"`
	MinX     float64 `json:"minX"` // left edge
	MinY     float64 `json:"minY"` // upper edge
	MaxX     float64 `json:"maxX"`
	MaxY     float64 `json:"maxY"`
}

// Cargo is something that can be transported.
type Cargo struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	MassKg *float64 `json:"massKg,omitempty"`
}

// Site is a place that makes, needs or stores cargo.
type Site struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Area    string   `json:"area,omitempty"`
	X       float64  `json:"x"`
	Y       float64  `json:"y"`
	Recipes []Recipe `json:"recipes,omitempty"`
	Accepts []string `json:"accepts,omitempty"` // cargo that can be delivered here
	Feeds   []string `json:"feeds,omitempty"`   // sites that use what is delivered here
}

// Recipe turns inputs into outputs. Without inputs it runs by itself. Without outputs the
// inputs are used up, or make the site faster when Speed is above 1.
type Recipe struct {
	In      []Amount `json:"in,omitempty"`
	Out     []Amount `json:"out,omitempty"`
	Seconds float64  `json:"seconds,omitempty"`
	Speed   float64  `json:"speed,omitempty"`
}

// Amount is a number of pieces of one of several kinds of cargo.
type Amount struct {
	Of []string `json:"of"`
	N  float64  `json:"n"`
}

// Stop is a bus stop or another named place.
type Stop struct {
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Place is a point of interest, such as a fuel station or a town.
type Place struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Note string  `json:"note,omitempty"`
}

var placeKind = regexp.MustCompile(`^[a-z_]{1,24}$`)

// Register installs the routes.
func Register(se *core.ServeEvent) {
	se.Router.Group(kit.Prefix).POST("/worlds/import", kit.Handle(importWorld)).Bind(apis.BodyLimit(fileLimit))
}

func bad(format string, args ...any) error {
	return kit.BadRequest("The file cannot be imported: " + fmt.Sprintf(format, args...) + ".")
}

func word(name, s string, most int, required bool) error {
	if len(s) > most || (required && s == "") {
		return bad("%s is missing or too long", name)
	}
	return nil
}

func within(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.Abs(v) > 1e7 {
			return false
		}
	}
	return true
}

// Validate checks everything that the pages rely on.
func (w *World) Validate() error {
	if w.Format < 1 || w.Format > Format {
		return bad("its format %d is not supported", w.Format)
	}
	if err := errors.Join(word("the name", w.Name, 80, true), word("the version", w.Version, 40, false), word("the source", w.Source, 300, true),
		word("the license", w.License, 200, true), word("the attribution", w.Attribution, 300, false)); err != nil {
		return err
	}
	if len(w.Images) > 40 || len(w.Cargos) > 2000 || len(w.Sites) > 5000 || len(w.Stops) > 5000 || len(w.Places) > 5000 {
		return bad("it contains too many entries")
	}
	for _, i := range w.Images {
		if !within(i.MinX, i.MinY, i.MaxX, i.MaxY) || i.MaxX-i.MinX < 1 || i.MaxY-i.MinY < 1 || i.WidthPx < 1 || i.HeightPx < 1 || i.WidthPx > 20_000 || i.HeightPx > 20_000 {
			return bad("the place of the image %q is not valid", i.File)
		}
	}
	cargos, sites := map[string]bool{}, map[string]bool{}
	for _, c := range w.Cargos {
		if cargos[c.ID] || word("", c.ID, 64, true) != nil || word("", c.Name, 80, true) != nil || (c.MassKg != nil && (!within(*c.MassKg) || *c.MassKg < 0)) {
			return bad("the cargo %q is not valid", c.ID)
		}
		cargos[c.ID] = true
	}
	for _, s := range w.Sites {
		if sites[s.ID] || word("", s.ID, 64, true) != nil {
			return bad("the site %q is not valid", s.ID)
		}
		sites[s.ID] = true
	}
	known := func(ids []string, in map[string]bool) bool {
		return len(ids) <= 500 && !slices.ContainsFunc(ids, func(id string) bool { return !in[id] })
	}
	for _, s := range w.Sites {
		ok := word("", s.Name, 80, true) == nil && word("", s.Kind, 60, true) == nil && word("", s.Area, 60, false) == nil && within(s.X, s.Y) &&
			len(s.Recipes) <= 100 && known(s.Accepts, cargos) && known(s.Feeds, sites)
		for _, r := range s.Recipes {
			ok = ok && within(r.Seconds, r.Speed) && r.Seconds >= 0 && r.Speed >= 0 && len(r.In)+len(r.Out) > 0 && len(r.In)+len(r.Out) <= 40
			for _, a := range slices.Concat(r.In, r.Out) {
				ok = ok && len(a.Of) > 0 && known(a.Of, cargos) && within(a.N) && a.N > 0
			}
		}
		if !ok {
			return bad("the site %q is not valid", s.ID)
		}
	}
	for _, p := range w.Places {
		if !placeKind.MatchString(p.Kind) || word("", p.Name, 80, true) != nil || word("", p.Note, 200, false) != nil || !within(p.X, p.Y) {
			return bad("the place %q is not valid", p.Name)
		}
	}
	for _, s := range w.Stops {
		if word("", s.Name, 80, true) != nil || !within(s.X, s.Y) {
			return bad("the stop %q is not valid", s.Name)
		}
	}
	return nil
}

// Read opens a file and returns the world with its images. The sizes in a zip file are
// claims, so every entry is read with a limit.
func Read(file []byte) (*World, map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		return nil, nil, bad("it is not a zip file")
	}
	read := func(name string, limit int64) ([]byte, error) {
		f, err := z.Open(name)
		if err != nil {
			return nil, bad("it does not contain %q", name)
		}
		defer f.Close()
		raw, err := io.ReadAll(io.LimitReader(f, limit+1))
		if err != nil {
			return nil, bad("%q is damaged", name)
		}
		if int64(len(raw)) > limit {
			return nil, bad("%q is too large", name)
		}
		return raw, nil
	}
	raw, err := read(dataName, dataLimit)
	if err != nil {
		return nil, nil, err
	}
	var w World
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err := d.Decode(&w); err != nil {
		return nil, nil, bad("%s is not readable", dataName)
	}
	if err := w.Validate(); err != nil {
		return nil, nil, err
	}
	images, sum := map[string][]byte{}, 0
	for _, i := range w.Images {
		img, err := read(i.File, imageLimit)
		if err != nil {
			return nil, nil, err
		}
		if t := http.DetectContentType(img); !slices.Contains([]string{"image/png", "image/jpeg", "image/webp"}, t) {
			return nil, nil, bad("%q is not a PNG, JPEG or WebP image", i.File)
		}
		if sum += len(img); sum > fileLimit {
			return nil, nil, bad("the images are too large")
		}
		images[i.File] = img
	}
	return &w, images, nil
}

func importWorld(e *core.RequestEvent) error {
	company := e.Request.URL.Query().Get("company")
	user, _, err := kit.Require(e, company, kit.Managers...)
	if err != nil {
		return err
	}
	file, err := io.ReadAll(http.MaxBytesReader(e.Response, e.Request.Body, fileLimit))
	if err != nil {
		return kit.Fail(http.StatusRequestEntityTooLarge, "payload_too_large", "The file is too large. At most 64 MB can be imported.")
	}
	w, images, err := Read(file)
	if err != nil {
		return err
	}
	var record *core.Record
	roads := 0
	err = e.App.RunInTransaction(func(tx core.App) error {
		// A newer file with the same name replaces the older one with its images.
		if old, err := tx.FindFirstRecordByFilter("worlds", "company = {:c} && name = {:n}", dbx.Params{"c": company, "n": w.Name}); err == nil {
			if err := tx.Delete(old); err != nil {
				return err
			}
		}
		c, err := tx.FindCachedCollectionByNameOrId("worlds")
		if err != nil {
			return err
		}
		record = core.NewRecord(c)
		record.Load(map[string]any{"company": company, "name": w.Name, "version": w.Version, "source": w.Source, "license": w.License,
			"attribution": w.Attribution, "cargoCount": len(w.Cargos), "siteCount": len(w.Sites), "data": w.Data})
		if err := tx.Save(record); err != nil {
			return err
		}
		maps, err := tx.FindCachedCollectionByNameOrId("map_datasets")
		if err != nil {
			return err
		}
		for n, i := range w.Images {
			f, err := filesystem.NewFileFromBytes(images[i.File], i.File)
			if err != nil {
				return err
			}
			name := w.Name
			if len(w.Images) > 1 {
				name = fmt.Sprintf("%.70s, part %d", w.Name, n+1)
			}
			width, height := float64(i.WidthPx), float64(i.HeightPx)
			r := core.NewRecord(maps)
			r.Load(map[string]any{"company": company, "world": record.Id, "name": name, "version": w.Version, "kind": "image", "image": f,
				"widthPx": i.WidthPx, "heightPx": i.HeightPx, "source": w.Source, "license": w.License, "attribution": w.Attribution,
				"calibrationPoints": []routing.ControlPoint{{PX: 0, PY: 0, X: i.MinX, Y: i.MinY}, {PX: width, PY: 0, X: i.MaxX, Y: i.MinY},
					{PX: 0, PY: height, X: i.MinX, Y: i.MaxY}, {PX: width, PY: height, X: i.MaxX, Y: i.MaxY}}})
			if err := tx.Save(r); err != nil {
				return err
			}
		}
		if len(w.Roads) > 0 {
			graphs, err := tx.FindCachedCollectionByNameOrId("route_graphs")
			if err != nil {
				return err
			}
			r := core.NewRecord(graphs)
			r.Load(map[string]any{"company": company, "world": record.Id, "name": fmt.Sprintf("Roads of %.70s", w.Name), "version": w.Version,
				"source": w.Source, "license": w.License, "graph": string(w.Roads)})
			if err := tx.Save(r); err != nil {
				return err
			}
			roads = r.GetInt("edgeCount")
		}
		return kit.Audit(tx, company, user.Id, "world.import", "worlds", record.Id, w.Name)
	})
	if err != nil {
		return routing.AsClientError(err)
	}
	return e.JSON(http.StatusCreated, map[string]any{"id": record.Id, "name": w.Name, "images": len(w.Images), "cargos": len(w.Cargos), "sites": len(w.Sites), "stops": len(w.Stops), "places": len(w.Places), "roads": roads})
}
