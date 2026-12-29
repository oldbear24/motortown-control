// Package goals holds what an organization wants to reach together, and the badges of its
// members. Both count what the telemetry shows; nobody enters progress by hand.
package goals

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
)

const maxGoals = 50

// Register installs the routes.
func Register(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.GET("/goals", kit.Handle(list))
	g.POST("/goals", kit.Handle(create))
	g.DELETE("/goals/{id}", kit.Handle(remove))
	g.GET("/badges", kit.Handle(badges))
}

// measures say what of a driver counts for a goal. Money is unknown for drivers who do not
// send their balance; they simply add nothing.
var measures = map[string]func(r *trips.Rank) float64{
	"delivered":  func(r *trips.Rank) float64 { return r.DeliveredKg / 1000 },
	"distance":   func(r *trips.Rank) float64 { return r.DistanceM / 1000 },
	"jobs":       func(r *trips.Rank) float64 { return float64(r.Jobs) },
	"deliveries": func(r *trips.Rank) float64 { return float64(r.Deliveries) },
	"earned": func(r *trips.Rank) float64 {
		if r.Earned == nil {
			return 0
		}
		return *r.Earned
	},
}

func zone(company *core.Record) *time.Location {
	if z, err := time.LoadLocation(company.GetString("timezone")); err == nil {
		return z
	}
	return time.UTC
}

// window is the calendar week or month around a moment. Weeks start on Monday.
func window(period string, at time.Time) (from, to time.Time) {
	if period == "month" {
		from = time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, at.Location())
		return from, from.AddDate(0, 1, 0)
	}
	from = time.Date(at.Year(), at.Month(), at.Day()-(int(at.Weekday())+6)%7, 0, 0, 0, 0, at.Location())
	return from, from.AddDate(0, 0, 7)
}

// Share is what one driver added.
type Share struct {
	Driver string  `json:"driver"`
	Value  float64 `json:"value"`
}

// Progress is a goal in its current week or month.
type Progress struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Measure   string    `json:"measure"`
	Target    float64   `json:"target"`
	Period    string    `json:"period"`
	Repeat    bool      `json:"repeat"`
	CreatedBy string    `json:"createdBy"`
	From      time.Time `json:"from"`
	To        time.Time `json:"to"`
	Value     float64   `json:"value"`
	Drivers   []Share   `json:"drivers"`
}

// progress calculates a goal. A goal that does not repeat stays in the period in which it
// was created.
func progress(app core.App, r *core.Record, loc *time.Location, now time.Time) (*Progress, error) {
	at := r.GetDateTime("startsAt").Time()
	if r.GetBool("repeat") {
		at = now
	}
	p := &Progress{ID: r.Id, Name: r.GetString("name"), Measure: r.GetString("measure"), Target: r.GetFloat("target"), Period: r.GetString("period"),
		Repeat: r.GetBool("repeat"), CreatedBy: r.GetString("createdBy"), Drivers: []Share{}}
	p.From, p.To = window(p.Period, at.In(loc))
	count := measures[p.Measure]
	if count == nil {
		return p, nil
	}
	ranks, err := trips.Ranking(app, r.GetString("company"), p.From, p.To)
	if err != nil {
		return nil, err
	}
	for _, x := range ranks {
		if v := count(x); v > 0 {
			p.Value += v
			p.Drivers = append(p.Drivers, Share{x.Driver, math.Round(v*100) / 100})
		}
	}
	p.Value = math.Round(p.Value*100) / 100
	slices.SortFunc(p.Drivers, func(a, b Share) int { return cmp.Or(cmp.Compare(b.Value, a.Value), cmp.Compare(a.Driver, b.Driver)) })
	return p, nil
}

func list(e *core.RequestEvent) error {
	id := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, id); err != nil {
		return err
	}
	company, err := e.App.FindRecordById("companies", id)
	if err != nil {
		return kit.ErrNotFound
	}
	records, err := e.App.FindRecordsByFilter("goals", "company = {:c}", "created", maxGoals, 0, dbx.Params{"c": id})
	if err != nil {
		return err
	}
	out := make([]*Progress, 0, len(records))
	for _, r := range records {
		p, err := progress(e.App, r, zone(company), time.Now())
		if err != nil {
			return err
		}
		out = append(out, p)
	}
	return e.JSON(http.StatusOK, map[string]any{"goals": out})
}

func create(e *core.RequestEvent) error {
	var in struct {
		Company string  `json:"company"`
		Name    string  `json:"name"`
		Measure string  `json:"measure"`
		Target  float64 `json:"target"`
		Period  string  `json:"period"`
		Repeat  bool    `json:"repeat"`
	}
	if err := kit.Decode(e, 4<<10, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Planners...)
	if err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if measures[in.Measure] == nil || (in.Period != "week" && in.Period != "month") || len(in.Name) > 60 || math.IsNaN(in.Target) || in.Target <= 0 || in.Target > 1e12 {
		return kit.BadRequest("A goal needs something to count, a target above zero, and a week or a month.")
	}
	n, err := e.App.CountRecords("goals", dbx.HashExp{"company": in.Company})
	if err != nil {
		return err
	}
	if n >= maxGoals {
		return kit.Fail(http.StatusConflict, "too_many_goals", "There are too many goals. Delete one first.")
	}
	c, err := e.App.FindCachedCollectionByNameOrId("goals")
	if err != nil {
		return err
	}
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": in.Company, "name": in.Name, "measure": in.Measure, "target": in.Target, "period": in.Period, "repeat": in.Repeat,
		"startsAt": time.Now().UTC(), "createdBy": user.Id})
	if err := e.App.Save(r); err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, map[string]string{"id": r.Id})
}

func remove(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("goals", e.Request.PathValue("id"))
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

var units = map[string][2]string{"delivered": {"t delivered", "t delivered"}, "distance": {"km driven", "km driven"}, "jobs": {"job done", "jobs done"},
	"deliveries": {"delivery", "deliveries"}, "earned": {"earned", "earned"}}

// Text names a goal, for example "500 t delivered".
func (p *Progress) Text() string {
	if p.Name != "" {
		return p.Name
	}
	unit := units[p.Measure][1]
	if p.Target == 1 {
		unit = units[p.Measure][0]
	}
	return fmt.Sprintf("%s %s", trips.Thousands(p.Target), unit)
}

// when names the period. Drives that arrive late can reach a goal after its end.
func (p *Progress) when(now time.Time) string {
	switch {
	case now.Before(p.To):
		return "this " + p.Period
	case p.Period == "month":
		return "in " + p.From.Format("January")
	}
	return "in the week from " + p.From.Format("2 January")
}

// Reached is news for an organization or for one member.
type Reached struct {
	Company string
	// User is the member who earned badges. For a goal it is empty, because it belongs to all.
	User    string
	ID      string
	Message string
}

// Check looks for goals of an organization that have been reached since the last call and
// remembers them, so that each is told once for every week or month.
func Check(app core.App, id string, now time.Time) ([]Reached, error) {
	records, err := app.FindAllRecords("goals", dbx.HashExp{"company": id})
	if err != nil || len(records) == 0 {
		return nil, err
	}
	company, err := app.FindRecordById("companies", id)
	if err != nil {
		return nil, nil // deleted meanwhile
	}
	var out []Reached
	for _, r := range records {
		p, err := progress(app, r, zone(company), now)
		if err != nil {
			return out, err
		}
		key := p.From.Format(time.DateOnly)
		if p.Value < p.Target || r.GetString("reachedFor") == key {
			continue
		}
		r.Set("reachedFor", key)
		r.Set("reachedAt", now.UTC())
		if err := app.Save(r); err != nil {
			return out, err
		}
		out = append(out, Reached{Company: company.Id, ID: r.Id, Message: fmt.Sprintf("Goal reached: %s %s.", p.Text(), p.when(now))})
	}
	return out, nil
}
