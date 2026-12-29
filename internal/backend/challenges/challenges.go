// Package challenges measures times between two places on the map. The times come from the
// drives of the members; nobody has to start a clock.
package challenges

import (
	"encoding/json"
	"math"
	"net/http"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	maxPerCompany = 50
	radiusM       = 25.0
	recent        = 30
)

// Register installs the routes.
func Register(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.POST("/challenges", kit.Handle(create))
	g.DELETE("/challenges/{id}", kit.Handle(remove))
	g.GET("/challenges/{id}/times", kit.Handle(times))
}

func (p *XY) valid() bool {
	return p != nil && !math.IsNaN(p.X) && !math.IsNaN(p.Y) && math.Abs(p.X) <= 1e7 && math.Abs(p.Y) <= 1e7
}

// create lets every member set up a challenge, because it changes nothing for the others.
func create(e *core.RequestEvent) error {
	var in struct {
		Company string `json:"company"`
		Name    string `json:"name"`
		Start   *XY    `json:"start"`
		Via     *XY    `json:"via"`
		End     *XY    `json:"end"`
	}
	if err := kit.Decode(e, 4<<10, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company)
	if err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 || !in.Start.valid() || !in.End.valid() || (in.Via != nil && !in.Via.valid()) {
		return kit.BadRequest("A challenge needs a name, a start and a finish.")
	}
	c := Course{Start: *in.Start, End: *in.End, Via: in.Via, RadiusM: radiusM}
	if c.Lap() && in.Via == nil {
		return kit.BadRequest("Start and finish are close together. Add a point in between, so that everybody drives the same lap.")
	}
	if in.Via != nil && (math.Hypot(in.Via.X-in.Start.X, in.Via.Y-in.Start.Y) < minWayM || math.Hypot(in.Via.X-in.End.X, in.Via.Y-in.End.Y) < minWayM) {
		return kit.BadRequest("The point in between is too close to the start or the finish.")
	}
	n, err := e.App.CountRecords("challenges", dbx.HashExp{"company": in.Company})
	if err != nil {
		return err
	}
	if n >= maxPerCompany {
		return kit.Fail(http.StatusConflict, "too_many_challenges", "There are too many challenges. Delete one first.")
	}
	var id string
	err = e.App.RunInTransaction(func(tx core.App) error {
		collection, err := tx.FindCachedCollectionByNameOrId("challenges")
		if err != nil {
			return err
		}
		r := core.NewRecord(collection)
		r.Load(map[string]any{"company": in.Company, "name": in.Name, "startX": in.Start.X, "startY": in.Start.Y, "endX": in.End.X, "endY": in.End.Y,
			"via": in.Via, "radiusM": radiusM, "createdBy": user.Id})
		if err := tx.Save(r); err != nil {
			return err
		}
		id = r.Id
		// Drives whose samples are still complete count as well.
		_, err = tx.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE WHERE [[company]] = {:c} AND [[samplesPurged]] = FALSE AND [[sampleCount]] > 0
			AND [[sampleCount]] = (SELECT COUNT(*) FROM {{telemetry_samples}} t WHERE t.[[session]] = {{sessions}}.[[id]])`).Bind(dbx.Params{"c": in.Company}).Execute()
		return err
	})
	if err != nil {
		return err
	}
	return e.JSON(http.StatusCreated, map[string]string{"id": id})
}

func load(e *core.RequestEvent) (r, user, member *core.Record, err error) {
	if r, err = e.App.FindRecordById("challenges", e.Request.PathValue("id")); err != nil {
		return nil, nil, nil, kit.ErrNotFound
	}
	user, member, err = kit.Require(e, r.GetString("company"))
	return r, user, member, err
}

func remove(e *core.RequestEvent) error {
	r, user, member, err := load(e)
	if err != nil {
		return err
	}
	if r.GetString("createdBy") != user.Id && member.GetString("role") == kit.Viewer {
		return kit.ErrForbidden
	}
	if err := e.App.Delete(r); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// Time is one row of a leaderboard.
type Time struct {
	ID       string         `db:"id" json:"id"` // for the driven way
	Driver   string         `db:"driver" json:"driver"`
	Session  string         `db:"session" json:"session"`
	Model    string         `db:"model" json:"model"`
	At       types.DateTime `db:"startedAt" json:"at"`
	Seconds  float64        `db:"seconds" json:"seconds"`
	LengthM  float64        `db:"lengthM" json:"lengthM"`
	Attempts int            `db:"attempts" json:"attempts,omitempty"`
}

// best returns the fastest time of every driver. SQLite takes the other columns from the
// row with the minimum.
func best(app core.App, challenge string) ([]Time, error) {
	out := []Time{}
	err := app.DB().NewQuery(`SELECT [[id]], [[driver]], [[session]], [[model]], [[startedAt]], MIN([[seconds]]) AS seconds, [[lengthM]], COUNT(*) AS attempts
		FROM {{challenge_runs}} WHERE [[challenge]] = {:c} AND [[driver]] != '' GROUP BY [[driver]] ORDER BY seconds, [[startedAt]]`).Bind(dbx.Params{"c": challenge}).All(&out)
	return out, err
}

func times(e *core.RequestEvent) error {
	r, _, _, err := load(e)
	if err != nil {
		return err
	}
	list, err := best(e.App, r.Id)
	if err != nil {
		return err
	}
	last := []Time{}
	if err := e.App.DB().NewQuery(`SELECT [[id]], [[driver]], [[session]], [[model]], [[startedAt]], [[seconds]], [[lengthM]], 0 AS attempts FROM {{challenge_runs}}
		WHERE [[challenge]] = {:c} ORDER BY [[startedAt]] DESC LIMIT {:n}`).Bind(dbx.Params{"c": r.Id, "n": recent}).All(&last); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"best": list, "recent": last})
}

// Record is a new best time of an organization.
type Record struct {
	Company, Challenge, Name string
	Driver                   string
	Seconds                  float64
	// Previous held the best time before, or is empty.
	Previous        string
	PreviousSeconds float64
}

// Detect stores the times of a session and returns new best times.
func Detect(tx core.App, session *core.Record, pts []drive.Point) ([]Record, error) {
	list, err := tx.FindAllRecords("challenges", dbx.HashExp{"company": session.GetString("company")})
	if err != nil || len(list) == 0 {
		return nil, err
	}
	var ref protocol.VehicleRef
	_ = session.UnmarshalJSONField("vehicleRef", &ref)
	var out []Record
	for _, r := range list {
		c := Course{Start: XY{r.GetFloat("startX"), r.GetFloat("startY")}, End: XY{r.GetFloat("endX"), r.GetFloat("endY")}, RadiusM: r.GetFloat("radiusM")}
		if err := json.Unmarshal([]byte(r.GetString("via")), &c.Via); err != nil {
			return nil, err
		}
		for _, run := range Runs(pts, c) {
			key := dbx.HashExp{"challenge": r.Id, "session": session.Id, "sequence": run.Seq}
			if known, err := tx.FindAllRecords("challenge_runs", key); err != nil {
				return nil, err
			} else if len(known) > 0 {
				if raw := known[0].GetString("trace"); raw == "" || raw == "null" { // from before version 0.6.0
					known[0].Set("trace", run.Trace)
					if err := tx.Save(known[0]); err != nil {
						return nil, err
					}
				}
				continue
			}
			before, err := best(tx, r.Id)
			if err != nil {
				return nil, err
			}
			collection, err := tx.FindCachedCollectionByNameOrId("challenge_runs")
			if err != nil {
				return nil, err
			}
			x := core.NewRecord(collection)
			x.Load(map[string]any{"company": session.GetString("company"), "challenge": r.Id, "session": session.Id, "driver": session.GetString("driver"), "sequence": run.Seq,
				"model": ref.Name, "startedAt": run.At, "seconds": run.Seconds, "lengthM": run.LengthM, "maxSpeedKmh": run.MaxSpeedKmh, "trace": run.Trace})
			if err := tx.Save(x); err != nil {
				return nil, err
			}
			if len(before) > 0 && before[0].Seconds <= run.Seconds {
				continue
			}
			rec := Record{Company: session.GetString("company"), Challenge: r.Id, Name: r.GetString("name"), Driver: session.GetString("driver"), Seconds: run.Seconds}
			if len(before) > 0 {
				rec.Previous, rec.PreviousSeconds = before[0].Driver, before[0].Seconds
			}
			out = append(out, rec)
		}
	}
	return out, nil
}
