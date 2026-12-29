// Package races keeps the laps that the timer of the game has measured. The game does not
// name its tracks, so laps belong together when they begin, end and lead the same way.
package races

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strings"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/routing"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	lineM       = 50.0 // start and finish of the same track, seen from different lanes
	sideM       = 80.0
	lengthShare = 0.08
	townM       = 3000.0
	trackM      = 600.0
	maxTracks   = 300
)

// Register installs the routes.
func Register(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.PATCH("/race-tracks/{id}", kit.Handle(rename))
	g.GET("/laps/{id}/trace", kit.Handle(trace)).Bind(apis.Gzip())
}

// marks are the places after a quarter, a half and three quarters of the way.
func marks(t drive.Trace) (out [3][2]float64) {
	along := make([]float64, len(t))
	for i := 1; i < len(t); i++ {
		along[i] = along[i-1] + math.Hypot(t[i].X-t[i-1].X, t[i].Y-t[i-1].Y)
	}
	i := 1
	for n := range out {
		at := along[len(along)-1] * float64(n+1) / 4
		for i < len(t)-1 && along[i] < at {
			i++
		}
		share := 0.0
		if l := along[i] - along[i-1]; l > 0 {
			share = min(1, max(0, (at-along[i-1])/l))
		}
		out[n] = [2]float64{units.Round(t[i-1].X+(t[i].X-t[i-1].X)*share, 1), units.Round(t[i-1].Y+(t[i].Y-t[i-1].Y)*share, 1)}
	}
	return out
}

func same(r *core.Record, l *drive.Lap, m [3][2]float64) bool {
	a, b := l.Trace[0], l.Trace[len(l.Trace)-1]
	if r.GetString("kind") != l.Kind || math.Hypot(r.GetFloat("startX")-a.X, r.GetFloat("startY")-a.Y) > lineM || math.Hypot(r.GetFloat("endX")-b.X, r.GetFloat("endY")-b.Y) > lineM ||
		math.Abs(r.GetFloat("lengthM")-l.LengthM) > max(lineM, r.GetFloat("lengthM")*lengthShare) {
		return false
	}
	var known [3][2]float64
	if err := r.UnmarshalJSONField("marks", &known); err != nil {
		return false
	}
	for i := range m {
		if math.Hypot(known[i][0]-m[i][0], known[i][1]-m[i][1]) > sideM {
			return false
		}
	}
	return true
}

// track finds the track of a lap or creates it.
func track(tx core.App, company string, l *drive.Lap) (string, error) {
	list, err := tx.FindAllRecords("race_tracks", dbx.HashExp{"company": company})
	if err != nil {
		return "", err
	}
	m := marks(l.Trace)
	for _, r := range list {
		if same(r, l, m) {
			return r.Id, nil
		}
	}
	if len(list) >= maxTracks {
		return "", nil
	}
	a, b := l.Trace[0], l.Trace[len(l.Trace)-1]
	name := routing.PlaceNear(tx, company, a.X, a.Y, trackM, "race_track")
	if name == "" {
		if name = routing.PlaceNear(tx, company, a.X, a.Y, townM, "town", "landmark"); name != "" {
			name = "Track near " + name
		}
	}
	if name == "" {
		name = "Track"
	}
	name = name[:min(len(name), 48)]
	taken := map[string]bool{}
	for _, r := range list {
		taken[r.GetString("name")] = true
	}
	for n, base := 2, name; taken[name]; n++ {
		name = fmt.Sprintf("%s %d", base, n)
	}
	c, err := tx.FindCachedCollectionByNameOrId("race_tracks")
	if err != nil {
		return "", err
	}
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": company, "name": strings.ToValidUTF8(name, ""), "kind": l.Kind, "startX": a.X, "startY": a.Y, "endX": b.X, "endY": b.Y, "lengthM": l.LengthM, "marks": m})
	return r.Id, tx.Save(r)
}

// Save stores new laps of a session.
func Save(tx core.App, session *core.Record, laps []drive.Lap) error {
	for i := range laps {
		l := &laps[i]
		if n, err := tx.CountRecords("race_laps", dbx.HashExp{"session": session.Id, "sequence": l.Seq}); err != nil {
			return err
		} else if n > 0 {
			continue
		}
		company := session.GetString("company")
		id, err := track(tx, company, l)
		if err != nil {
			return err
		}
		if id == "" {
			continue
		}
		var ref protocol.VehicleRef
		_ = session.UnmarshalJSONField("vehicleRef", &ref)
		c, err := tx.FindCachedCollectionByNameOrId("race_laps")
		if err != nil {
			return err
		}
		r := core.NewRecord(c)
		r.Load(map[string]any{"company": company, "track": id, "session": session.Id, "driver": session.GetString("driver"), "sequence": l.Seq, "model": ref.Name,
			"startedAt": l.At, "seconds": l.Seconds, "lengthM": l.LengthM, "number": l.Number, "maxSpeedKmh": l.MaxSpeedKmh, "trace": l.Trace})
		if err := tx.Save(r); err != nil {
			return err
		}
	}
	return nil
}

// rename lets every member who has driven a track give it a better name, and planners any.
func rename(e *core.RequestEvent) error {
	r, err := e.App.FindRecordById("race_tracks", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	user, member, err := kit.Require(e, r.GetString("company"))
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := kit.Decode(e, 1<<10, &in); err != nil {
		return err
	}
	if member.GetString("role") == kit.Viewer {
		if n, err := e.App.CountRecords("race_laps", dbx.HashExp{"track": r.Id, "driver": user.Id}); err != nil {
			return err
		} else if n == 0 {
			return kit.ErrForbidden
		}
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 {
		return kit.BadRequest("Enter a name of up to 60 characters.")
	}
	r.Set("name", in.Name)
	if err := e.App.Save(r); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// trace returns the driven way of a lap, or of a time in a challenge.
func trace(e *core.RequestEvent) error {
	var r *core.Record
	var err error
	for _, table := range []string{"race_laps", "challenge_runs"} {
		if r, err = e.App.FindRecordById(table, e.Request.PathValue("id")); err == nil {
			break
		}
	}
	if err != nil {
		return kit.ErrNotFound
	}
	if _, _, err := kit.Require(e, r.GetString("company")); err != nil {
		return err
	}
	raw := r.GetString("trace")
	if raw == "" || raw == "null" { // a time from before version 0.6.0
		raw = "[]"
	}
	return e.JSON(http.StatusOK, map[string]any{"trace": json.RawMessage(raw)})
}
