// Package orders holds the jobs of an organization: transports that members take. A job
// completes itself when the telemetry shows that its driver loaded at one place and
// unloaded at the other.
package orders

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
	"github.com/oldbear24/motortown-control/internal/backend/push"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	bodyLimit = 128 << 10
	maxOpen   = 500
	nearM     = 250.0 // loading takes place near a site, not on its exact point
	enough    = 0.9   // the weight of a piece varies in the game
)

// States of a job.
const (
	Open  = "open"
	Taken = "taken"
	Done  = "done"
)

// Place is one end of a transport.
type Place struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

func (p *Place) valid() bool {
	p.Name = strings.TrimSpace(p.Name)
	return p.Name != "" && len(p.Name) <= 80 && len(p.ID) <= 64 && !math.IsNaN(p.X) && !math.IsNaN(p.Y) && math.Abs(p.X) <= 1e7 && math.Abs(p.Y) <= 1e7
}

// Register installs the routes.
func Register(se *core.ServeEvent, agents *pairing.Service, notify *push.Service) {
	g := se.Router.Group(kit.Prefix)
	g.POST("/orders", kit.Handle(func(e *core.RequestEvent) error { return create(e, notify) }))
	g.POST("/orders/{id}/{action}", kit.Handle(act))
	g.DELETE("/orders/{id}", kit.Handle(remove))
	g.GET("/agents/orders", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return agentList(e, a)
	})).BindFunc(kit.NoActivityLog())
	g.POST("/agents/orders/{id}/{action}", kit.Handle(func(e *core.RequestEvent) error {
		a, err := agents.Authenticate(e)
		if err != nil {
			return err
		}
		return change(e, a.Company.Id, a.Record.GetString("registeredBy"), a.Membership)
	}))
}

func create(e *core.RequestEvent, notify *push.Service) error {
	var in struct {
		Company string `json:"company"`
		Orders  []struct {
			Cargo     string   `json:"cargo"`
			CargoName string   `json:"cargoName"`
			Amount    *float64 `json:"amount"`
			MassKg    *float64 `json:"massKg"` // of one piece
			From      Place    `json:"from"`
			To        Place    `json:"to"`
			Chain     string   `json:"chain"`
			Note      string   `json:"note"`
		} `json:"orders"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Planners...)
	if err != nil {
		return err
	}
	if n := len(in.Orders); n < 1 || n > 50 {
		return kit.BadRequest("Create 1 to 50 jobs at once.")
	}
	active, err := e.App.CountRecords("orders", dbx.HashExp{"company": in.Company}, dbx.NewExp("[[status]] != 'done'"))
	if err != nil {
		return err
	}
	if int(active)+len(in.Orders) > maxOpen {
		return kit.Fail(http.StatusConflict, "too_many_jobs", "There are too many open jobs. Finish or delete some first.")
	}
	positive := func(v *float64, most float64) bool {
		return v == nil || (!math.IsNaN(*v) && *v > 0 && *v <= most)
	}
	ids := []string{}
	err = e.App.RunInTransaction(func(tx core.App) error {
		c, err := tx.FindCachedCollectionByNameOrId("orders")
		if err != nil {
			return err
		}
		for _, o := range in.Orders {
			o.CargoName = strings.TrimSpace(o.CargoName)
			if !o.From.valid() || !o.To.valid() || o.CargoName == "" || len(o.CargoName) > 80 || len(o.Cargo) > 64 || len(o.Note) > 300 || len(o.Chain) > 80 ||
				!positive(o.Amount, 1e6) || !positive(o.MassKg, 1e6) {
				return kit.BadRequest("A job needs a cargo and two places with a name, and a valid amount.")
			}
			r := core.NewRecord(c)
			r.Load(map[string]any{"company": in.Company, "status": Open, "cargo": o.Cargo, "cargoName": o.CargoName, "amount": o.Amount,
				"fromId": o.From.ID, "fromName": o.From.Name, "fromX": o.From.X, "fromY": o.From.Y, "toId": o.To.ID, "toName": o.To.Name, "toX": o.To.X, "toY": o.To.Y,
				"chain": o.Chain, "note": o.Note, "createdBy": user.Id})
			if o.Amount != nil && o.MassKg != nil {
				r.Set("targetKg", *o.Amount**o.MassKg)
			}
			if err := tx.Save(r); err != nil {
				return err
			}
			ids = append(ids, r.Id)
		}
		return nil
	})
	if err != nil {
		return err
	}
	m := push.Message{Kind: push.Jobs, Title: "New job", Path: "/jobs", Tag: "jobs",
		Body: fmt.Sprintf("%s, %s to %s", in.Orders[0].CargoName, in.Orders[0].From.Name, in.Orders[0].To.Name)}
	if n := len(ids); n > 1 {
		m.Title, m.Body = fmt.Sprintf("%d new jobs", n), m.Body+", and more"
	}
	notify.Members(in.Company, user.Id, m)
	return e.JSON(http.StatusCreated, map[string]any{"ids": ids})
}

func act(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("orders", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	user, member, err := kit.Require(e, r.GetString("company"))
	if err != nil {
		return err
	}
	return change(e, r.GetString("company"), user.Id, member)
}

// change applies an action of a member. Everybody may take an open job. Only its driver
// and planners may change it afterwards.
func change(e *core.RequestEvent, company, user string, member *core.Record) error {
	planner := member.GetString("role") != kit.Viewer
	err := e.App.RunInTransaction(func(tx core.App) error {
		r, err := tx.FindRecordById("orders", e.Request.PathValue("id"))
		if err != nil || r.GetString("company") != company {
			return kit.ErrNotFound
		}
		now := time.Now().UTC()
		mine := r.GetString("assignee") == user
		stale := kit.Fail(http.StatusConflict, "job_changed", "Somebody else changed this job in the meantime.")
		switch action := e.Request.PathValue("action"); {
		case action == "take":
			if r.GetString("status") != Open {
				return stale
			}
			r.Load(map[string]any{"status": Taken, "assignee": user, "takenAt": now, "loadedAt": ""})
		case action != "release" && action != "done" && action != "reopen":
			return kit.ErrNotFound
		case !mine && !planner:
			return kit.ErrForbidden
		case action == "release":
			if r.GetString("status") != Taken {
				return stale
			}
			r.Load(map[string]any{"status": Open, "assignee": "", "takenAt": "", "loadedAt": ""})
		case action == "done":
			if r.GetString("status") == Done {
				return stale
			}
			if r.GetString("assignee") == "" {
				r.Set("assignee", user)
			}
			r.Load(map[string]any{"status": Done, "doneAt": now, "automatic": false})
		case action == "reopen":
			if r.GetString("status") != Done {
				return stale
			}
			r.Load(map[string]any{"status": Open, "assignee": "", "takenAt": "", "loadedAt": "", "doneAt": "", "earned": nil, "deliveredKg": 0, "deliveries": 0, "automatic": false})
		}
		return tx.Save(r)
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

func remove(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("orders", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	if _, _, err := kit.Require(e, r.GetString("company"), kit.Planners...); err != nil {
		return err
	}
	if err := e.App.Delete(r); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// agentList returns what the driver of the app can take or has taken.
func agentList(e *core.RequestEvent, a *pairing.Agent) error {
	driver := a.Record.GetString("registeredBy")
	list, err := e.App.FindRecordsByFilter("orders", "company = {:c} && (status = 'open' || (status = 'taken' && assignee = {:u}))", "created", maxOpen, 0,
		dbx.Params{"c": a.Company.Id, "u": driver})
	if err != nil {
		return err
	}
	out := make([]map[string]any, len(list))
	for i, r := range list {
		out[i] = map[string]any{"mine": r.GetString("status") == Taken}
		for _, f := range []string{"id", "status", "cargoName", "amount", "targetKg", "fromName", "fromX", "fromY", "toName", "toX", "toY", "chain", "note", "loadedAt", "deliveredKg", "deliveries", "earned"} {
			out[i][f] = r.Get(f)
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"orders": out, "sharePosition": a.Membership.GetBool("shareLocation")})
}

func distance(p *protocol.Position, x, y float64) float64 { return math.Hypot(p.X-x, p.Y-y) }

// Nearest returns the imported site next to a position, or two empty strings.
func Nearest(app core.App, company string, p *protocol.Position) (id, name string) {
	if p == nil {
		return "", ""
	}
	best := nearM
	for _, s := range sites(app, company) {
		if d := distance(p, s.X, s.Y); d <= best {
			best, id, name = d, s.ID, s.Name
		}
	}
	return id, name
}

type cachedSites struct {
	world string
	sites []Place
}

func sites(app core.App, company string) []Place {
	var world string
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{worlds}} WHERE [[company]] = {:c} AND [[siteCount]] > 0 ORDER BY [[created]] DESC LIMIT 1`).Bind(dbx.Params{"c": company}).Row(&world)
	if err != nil {
		return nil
	}
	key := "motortown.sites." + company
	if c, ok := app.Store().Get(key).(cachedSites); ok && c.world == world {
		return c.sites
	}
	r, err := app.FindRecordById("worlds", world)
	if err != nil {
		return nil
	}
	var data struct {
		Sites []Place `json:"sites"`
	}
	if err := json.Unmarshal([]byte(r.GetString("data")), &data); err != nil {
		return nil
	}
	app.Store().Set(key, cachedSites{world, data.Sites})
	return data.Sites
}

// Apply compares cargo that a driver has finished loading or unloading with the jobs that
// the driver has taken. It returns a job that is complete now, or nil.
func Apply(tx core.App, h *core.Record) (*core.Record, error) {
	var pos *protocol.Position
	if err := h.UnmarshalJSONField("position", &pos); err != nil || pos == nil {
		return nil, err // the driver hides the position, so the job is closed by hand
	}
	company, driver, at := h.GetString("company"), h.GetString("driver"), h.GetDateTime("at")
	taken, err := tx.FindRecordsByFilter("orders", "company = {:c} && status = 'taken' && assignee = {:u}", "takenAt", 100, 0, dbx.Params{"c": company, "u": driver})
	if err != nil || len(taken) == 0 {
		return nil, err
	}
	kg := h.GetFloat("kg")
	if kg > 0 {
		for _, o := range taken {
			if distance(pos, o.GetFloat("fromX"), o.GetFloat("fromY")) <= nearM {
				o.Set("loadedAt", at)
				if err := tx.Save(o); err != nil {
					return nil, err
				}
			}
		}
		return nil, nil
	}
	// The cargo has to come from the right place.
	loads, err := tx.FindRecordsByFilter("handlings", "company = {:c} && driver = {:u} && kg > 0 && at < {:t}", "-at", 1, 0,
		dbx.Params{"c": company, "u": driver, "t": at.Time().Format(types.DefaultDateLayout)})
	if err != nil || len(loads) == 0 {
		return nil, err
	}
	var source *protocol.Position
	if err := loads[0].UnmarshalJSONField("position", &source); err != nil || source == nil {
		return nil, err
	}
	for _, o := range taken {
		if at.Time().Before(o.GetDateTime("takenAt").Time()) || distance(pos, o.GetFloat("toX"), o.GetFloat("toY")) > nearM ||
			distance(source, o.GetFloat("fromX"), o.GetFloat("fromY")) > nearM {
			continue
		}
		delivered := o.GetFloat("deliveredKg") - kg
		o.Set("deliveredKg", delivered)
		o.Set("deliveries", o.GetInt("deliveries")+1)
		var target *float64
		_ = o.UnmarshalJSONField("targetKg", &target)
		complete := target == nil || delivered >= *target*enough
		var paid, earned *float64
		_ = h.UnmarshalJSONField("paid", &paid)
		_ = o.UnmarshalJSONField("earned", &earned)
		if paid != nil {
			if earned != nil {
				*paid += *earned
			}
			o.Set("earned", paid)
		}
		if complete {
			o.Load(map[string]any{"status": Done, "doneAt": at, "automatic": true})
		}
		if err := tx.Save(o); err != nil {
			return nil, err
		}
		// The record may have been created in this transaction and cannot be saved twice.
		fresh, err := tx.FindRecordById("handlings", h.Id)
		if err != nil {
			return nil, err
		}
		fresh.Set("order", o.Id)
		if err := tx.Save(fresh); err != nil || !complete {
			return nil, err
		}
		return o, nil
	}
	return nil, nil
}
