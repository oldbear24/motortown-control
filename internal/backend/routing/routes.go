package routing

import (
	"encoding/json"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
)

const (
	bodyLimit    = 128 << 10
	graphLimit   = 20 << 20
	maxStops     = 100
	defaultSnapM = 100.0
	siteSnapM    = 200.0 // factories are large, and roads are recorded up to their gate only
)

var actions = []string{"", "stop", "load", "unload", "refuel", "waypoint"}

// Register installs the routes.
func Register(se *core.ServeEvent, agents *pairing.Service) {
	limit := kit.NewLimiter(200*time.Millisecond, 30)
	registerNavigation(se, agents, kit.NewLimiter(200*time.Millisecond, 60))
	g := se.Router.Group(kit.Prefix)
	g.POST("/routes/preview", kit.Handle(func(e *core.RequestEvent) error { return preview(e, limit) }))
	g.POST("/routes/save", kit.Handle(saveRoute))
	g.POST("/route-graphs", kit.Handle(uploadGraph))
	g.GET("/route-graphs/{id}/geometry", kit.Handle(geometry))
}

// RegisterHooks validates maps and graphs on every write. Transforms, residuals and
// checksums are always calculated here and never accepted from a client.
func RegisterHooks(app core.App) {
	dataset := func(e *core.RecordEvent) error {
		if err := calibrateRecord(e.Record); err != nil {
			return err
		}
		return e.Next()
	}
	// Learned speeds are kept by driver, but they are no relation of the account.
	app.OnRecordAfterDeleteSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if _, err := e.App.DB().Delete("road_speeds", dbx.HashExp{"driver": e.Record.Id}).Execute(); err != nil {
			return err
		}
		return e.Next()
	})
	app.OnRecordCreate("map_datasets").BindFunc(dataset)
	app.OnRecordUpdate("map_datasets").BindFunc(dataset)
	app.OnRecordCreate("route_graphs").BindFunc(func(e *core.RecordEvent) error {
		g, err := ParseGraph([]byte(e.Record.GetString("graph")))
		if err != nil {
			return apis.NewBadRequestError("Invalid road graph: "+err.Error()+".", nil)
		}
		e.Record.Set("checksum", g.Checksum)
		e.Record.Set("nodeCount", len(g.Nodes))
		e.Record.Set("edgeCount", g.Edges)
		return e.Next()
	})
}

func calibrateRecord(r *core.Record) error {
	var pts []ControlPoint
	if err := r.UnmarshalJSONField("calibrationPoints", &pts); err != nil {
		return apis.NewBadRequestError("Invalid calibration points.", nil)
	}
	if r.GetString("kind") != "image" || len(pts) == 0 {
		r.Set("transform", nil)
		r.Set("residualM", nil)
		r.Set("calibrationState", CalibrationNone)
		return nil
	}
	t, residual, state, err := Calibrate(pts)
	if err != nil {
		return apis.NewBadRequestError("Calibration failed: "+err.Error()+".", nil)
	}
	r.Set("transform", t)
	r.Set("residualM", residual)
	r.Set("calibrationState", state)
	return nil
}

func validateStops(stops []Stop) error {
	if len(stops) > maxStops {
		return kit.BadRequest("A route can have at most 100 stops.")
	}
	for _, s := range stops {
		if math.IsNaN(s.X) || math.IsNaN(s.Y) || math.Abs(s.X) > 1e7 || math.Abs(s.Y) > 1e7 {
			return kit.BadRequest("A stop is outside the supported coordinate range.")
		}
		if s.DwellSeconds < 0 || s.DwellSeconds > 86_400 || len(s.Label) > 80 || !slices.Contains(actions, s.Action) {
			return kit.BadRequest("A stop has an invalid label, dwell time or action.")
		}
		if len(s.Cargo) > 64 || (s.Amount != nil && (math.IsNaN(*s.Amount) || *s.Amount <= 0 || *s.Amount > 1e6)) {
			return kit.BadRequest("A stop has an invalid cargo or amount.")
		}
	}
	return nil
}

func preview(e *core.RequestEvent, limit *kit.Limiter) error {
	var in struct {
		Company     string      `json:"company"`
		Stops       []Stop      `json:"stops"`
		Loop        bool        `json:"loop"`
		Graph       string      `json:"graph"`
		Objective   string      `json:"objective"`
		SnapM       *float64    `json:"snapM"`
		Assumptions Assumptions `json:"assumptions"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company)
	if err != nil {
		return err
	}
	if !limit.Allow(user.Id) {
		return kit.ErrRateLimited
	}
	if err := validateStops(in.Stops); err != nil {
		return err
	}
	if err := in.Assumptions.Validate(); err != nil {
		return kit.BadRequest(err.Error())
	}
	if !slices.Contains([]string{"", "distance", "time"}, in.Objective) {
		return kit.BadRequest("Unknown objective.")
	}
	snap := defaultSnapM
	if in.SnapM != nil {
		if snap = *in.SnapM; snap < 1 || snap > 1000 {
			return kit.BadRequest("The snapping distance must be between 1 and 1000 metres.")
		}
	}
	var graph *Graph
	fallback := in.Graph == Driven
	if fallback {
		if in.SnapM == nil {
			snap = siteSnapM
		}
		if graph, err = loadDriven(e.App, in.Company); err != nil {
			return err
		}
	} else if in.Graph != "" {
		r, err := e.App.FindRecordById("route_graphs", in.Graph)
		if err != nil || r.GetString("company") != in.Company {
			return kit.ErrNotFound
		}
		if graph, err = loadGraph(e.App, r); err != nil {
			return err
		}
	}
	if in.Objective == "time" && graph != nil && !graph.Timed {
		return kit.Fail(http.StatusUnprocessableEntity, "objective_unavailable",
			"These roads have no speeds, so the fastest route cannot be calculated.")
	}
	speeds, err := loadSpeeds(e.App, in.Company)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, Build(in.Stops, in.Loop, graph, in.Objective == "time", snap, fallback, in.Assumptions, speeds))
}

type cachedGraph struct {
	id    string
	graph *Graph
}

// loadGraph keeps the last used graph of every organization in memory, because navigation
// needs it every few seconds. Graph records are immutable.
func loadGraph(app core.App, r *core.Record) (*Graph, error) {
	key := "motortown.graph." + r.GetString("company")
	if c, ok := app.Store().Get(key).(cachedGraph); ok && c.id == r.Id {
		return c.graph, nil
	}
	g, err := ParseGraph([]byte(r.GetString("graph")))
	if err != nil {
		return nil, err
	}
	app.Store().Set(key, cachedGraph{r.Id, g})
	return g, nil
}

// saveRoute writes a route and all of its stops in one transaction.
func saveRoute(e *core.RequestEvent) error {
	var in struct {
		ID          string      `json:"id"`
		Company     string      `json:"company"`
		Name        string      `json:"name"`
		Type        string      `json:"type"`
		Status      string      `json:"status"`
		Loop        bool        `json:"loop"`
		Notes       string      `json:"notes"`
		Graph       string      `json:"graph"`
		Assumptions Assumptions `json:"assumptions"`
		Stops       []Stop      `json:"stops"`
		// Updated is the version the client edited; a mismatch means a concurrent change.
		Updated string `json:"updated"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Planners...)
	if err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 80 || len(in.Notes) > 2000 {
		return kit.BadRequest("Enter a route name of up to 80 characters.")
	}
	if !slices.Contains([]string{"bus", "cargo", "taxi", "other"}, in.Type) ||
		!slices.Contains([]string{"draft", "active", "archived"}, in.Status) {
		return kit.BadRequest("Unknown route type or status.")
	}
	if err := validateStops(in.Stops); err != nil {
		return err
	}
	if err := in.Assumptions.Validate(); err != nil {
		return kit.BadRequest(err.Error())
	}
	driven := in.Graph == Driven
	if driven {
		in.Graph = "" // the relation is for imported roads
	}
	var route *core.Record
	err = e.App.RunInTransaction(func(tx core.App) error {
		if in.ID == "" {
			c, err := tx.FindCachedCollectionByNameOrId("routes")
			if err != nil {
				return err
			}
			route = core.NewRecord(c)
			route.Set("company", in.Company)
		} else {
			var err error
			route, err = tx.FindRecordById("routes", in.ID)
			if err != nil || route.GetString("company") != in.Company {
				return kit.ErrNotFound
			}
			if in.Updated != "" && in.Updated != route.GetString("updated") {
				return kit.Fail(http.StatusConflict, "route_changed", "Someone else changed this route. Reload it before saving.")
			}
		}
		route.Load(map[string]any{"name": in.Name, "type": in.Type, "status": in.Status, "loop": in.Loop, "notes": in.Notes,
			"graph": in.Graph, "driven": driven, "assumptions": in.Assumptions, "stopCount": len(in.Stops), "updatedBy": user.Id})
		if err := tx.Save(route); err != nil {
			return err
		}
		if _, err := tx.DB().Delete("route_stops", dbx.HashExp{"route": route.Id}).Execute(); err != nil {
			return err
		}
		c, err := tx.FindCachedCollectionByNameOrId("route_stops")
		if err != nil {
			return err
		}
		for i, s := range in.Stops {
			r := core.NewRecord(c)
			r.Load(map[string]any{"company": in.Company, "route": route.Id, "order": i, "x": s.X, "y": s.Y, "label": s.Label,
				"dwellSeconds": s.DwellSeconds, "action": s.Action, "point": s.Point, "cargo": s.Cargo, "amount": s.Amount})
			if err := tx.Save(r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return AsClientError(err)
	}
	return e.JSON(http.StatusOK, map[string]string{"id": route.Id, "updated": route.GetString("updated")})
}

func geometry(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("route_graphs", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	if _, _, err := kit.Require(e, r.GetString("company")); err != nil {
		return err
	}
	g, err := loadGraph(e.App, r)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"id": r.Id, "timed": g.Timed, "lines": g.Lines()})
}

// uploadGraph stores a road graph the company owns or may use. The graph field is hidden
// from the collection API, which therefore cannot accept it.
func uploadGraph(e *core.RequestEvent) error {
	var in struct {
		Company string          `json:"company"`
		Name    string          `json:"name"`
		Version string          `json:"version"`
		Source  string          `json:"source"`
		License string          `json:"license"`
		Graph   json.RawMessage `json:"graph"`
	}
	if err := kit.Decode(e, graphLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Managers...)
	if err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.Source) == "" || strings.TrimSpace(in.License) == "" {
		return kit.BadRequest("Name, source and license of the road graph are required.")
	}
	c, err := e.App.FindCachedCollectionByNameOrId("route_graphs")
	if err != nil {
		return err
	}
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": in.Company, "name": in.Name, "version": in.Version, "source": in.Source,
		"license": in.License, "graph": string(in.Graph)})
	err = e.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(r); err != nil {
			return err
		}
		return kit.Audit(tx, in.Company, user.Id, "route_graph.upload", "route_graphs", r.Id, "")
	})
	if err != nil {
		return AsClientError(err)
	}
	return e.JSON(http.StatusCreated, map[string]any{"id": r.Id, "nodes": r.GetInt("nodeCount"), "edges": r.GetInt("edgeCount")})
}

// AsClientError converts validation errors of PocketBase hooks to the custom format.
func AsClientError(err error) error {
	if api, ok := err.(interface{ RawData() any }); ok && api != nil {
		return kit.BadRequest(strings.TrimSpace(err.Error()))
	}
	return err
}
