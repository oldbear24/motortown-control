package trips

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	bodyLimit      = 8 << 10
	maxTrackPoints = 2000
	maxTripsQuery  = 20_000
)

// Register installs routes and hooks.
func Register(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.GET("/trips/{id}/track", kit.Handle(track))
	g.PATCH("/trips/{id}", kit.Handle(editTrip))
	g.GET("/trips/export", kit.Handle(exportCSV))
	g.GET("/analytics/summary", kit.Handle(summary))
	g.GET("/live/history", kit.Handle(history))
	g.POST("/sessions/{id}/vehicle", kit.Handle(linkVehicle))
	registerRoads(se)
}

// RegisterHooks remembers deleted trips, so that the processor does not recreate them
// while their samples still exist.
func RegisterHooks(app core.App) {
	app.OnRecordDeleteRequest("trips").BindFunc(func(e *core.RecordRequestEvent) error {
		return e.App.RunInTransaction(func(tx core.App) error {
			if s, err := tx.FindRecordById("sessions", e.Record.GetString("session")); err == nil {
				var excluded []int
				_ = s.UnmarshalJSONField("excludedTrips", &excluded)
				s.Set("excludedTrips", append(excluded, e.Record.GetInt("tripIndex")))
				if err := tx.Save(s); err != nil {
					return err
				}
			}
			e.App = tx
			return e.Next()
		})
	})
}

func loadTrip(e *core.RequestEvent) (trip, user, member *core.Record, err error) {
	trip, err = e.App.FindRecordById("trips", e.Request.PathValue("id"))
	if err != nil {
		return nil, nil, nil, kit.ErrNotFound
	}
	user, member, err = kit.Require(e, trip.GetString("company"))
	return trip, user, member, err
}

type trackPoint struct {
	At       time.Time          `json:"at"`
	Position *protocol.Position `json:"position"`
	Metrics  json.RawMessage    `json:"metrics"`
	// Break means that the line to the previous point is not known to have been driven.
	Break bool `json:"break"`
}

func track(e *core.RequestEvent) error {
	trip, _, _, err := loadTrip(e)
	if err != nil {
		return err
	}
	var rows []struct {
		CapturedAt types.DateTime `db:"capturedAt"`
		Position   string         `db:"position"`
		Metrics    string         `db:"metrics"`
	}
	err = e.App.DB().Select("capturedAt", "position", "metrics").From("trip_breadcrumbs").
		Where(dbx.HashExp{"trip": trip.Id}).OrderBy("sequence").All(&rows)
	if err != nil {
		return err
	}
	step := (len(rows) + maxTrackPoints - 1) / maxTrackPoints
	out := make([]trackPoint, 0, min(len(rows), maxTrackPoints+1))
	pendingBreak := false
	var prevAt time.Time
	var prevPos *protocol.Position
	for i, r := range rows {
		var pos *protocol.Position
		if err := json.Unmarshal([]byte(r.Position), &pos); err != nil {
			return err
		}
		at := r.CapturedAt.Time()
		if i > 0 {
			dt := at.Sub(prevAt).Seconds()
			if pos == nil || prevPos == nil || dt > 60 || drive.Distance(pos, prevPos) > 140*math.Max(dt, 1) {
				pendingBreak = true
			}
		}
		prevAt, prevPos = at, pos
		if step > 1 && i%step != 0 && i != len(rows)-1 {
			continue
		}
		out = append(out, trackPoint{At: at, Position: pos, Metrics: json.RawMessage(r.Metrics), Break: pendingBreak})
		pendingBreak = false
	}
	return e.JSON(http.StatusOK, map[string]any{"tripId": trip.Id, "points": out, "storedPoints": len(rows),
		"pointsExpired": len(rows) == 0 && trip.GetInt("sampleCount") > 0})
}

// number is a JSON number, null or absent.
type number struct {
	set   bool
	value *float64
}

func (n *number) UnmarshalJSON(b []byte) error {
	n.set = true
	return json.Unmarshal(b, &n.value)
}

// editTrip changes the user-entered values only. Calculated values cannot be edited.
func editTrip(e *core.RequestEvent) error {
	trip, user, member, err := loadTrip(e)
	if err != nil {
		return err
	}
	if trip.GetString("driver") != user.Id && member.GetString("role") == kit.Viewer {
		return kit.ErrForbidden
	}
	var in struct {
		Earnings number  `json:"earnings"`
		Costs    number  `json:"costs"`
		Notes    *string `json:"notes"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		n    number
	}{{"earnings", in.Earnings}, {"costs", in.Costs}} {
		if !f.n.set {
			continue
		}
		if v := f.n.value; v != nil && (*v < 0 || *v > 1e12) {
			return kit.BadRequest("Enter an amount of zero or more, or leave it empty when unknown.")
		}
		trip.Set(f.name, f.n.value)
	}
	if in.Notes != nil {
		if len(*in.Notes) > 2000 {
			return kit.BadRequest("The note is too long.")
		}
		trip.Set("notes", *in.Notes)
	}
	if err := e.App.Save(trip); err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// linkVehicle associates a session with a fleet vehicle. The game does not say which
// owned vehicle is driven, so this is always a person's decision.
func linkVehicle(e *core.RequestEvent) error {
	session, err := e.App.FindRecordById("sessions", e.Request.PathValue("id"))
	if err != nil {
		return kit.ErrNotFound
	}
	company := session.GetString("company")
	user, member, err := kit.Require(e, company)
	if err != nil {
		return err
	}
	planner := member.GetString("role") != kit.Viewer
	if session.GetString("driver") != user.Id && !planner {
		return kit.ErrForbidden
	}
	var in struct {
		VehicleID string `json:"vehicleId"`
		Remember  bool   `json:"remember"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		if in.VehicleID != "" {
			v, err := tx.FindRecordById("vehicles", in.VehicleID)
			if err != nil || v.GetString("company") != company {
				return kit.ErrNotFound
			}
			if in.Remember {
				if !planner {
					return kit.ErrForbidden
				}
				var ref protocol.VehicleRef
				_ = session.UnmarshalJSONField("vehicleRef", &ref)
				if id, err := strconv.ParseInt(ref.GameID, 10, 64); err != nil || id <= 0 || ref.Key == "" {
					return kit.Fail(http.StatusConflict, "vehicle_not_identifiable",
						"The game does not give this vehicle a usable ID, so the link cannot be remembered.")
				}
				v.Set("gameVehicleKey", ref.Key)
				v.Set("gameVehicleId", ref.GameID)
				v.Set("autoLink", true)
				if err := tx.Save(v); err != nil {
					return err
				}
			}
		}
		// Reload inside the transaction so that no newer sample counters are overwritten.
		fresh, err := tx.FindRecordById("sessions", session.Id)
		if err != nil {
			return kit.ErrNotFound
		}
		link := ""
		if in.VehicleID != "" {
			link = "manual"
		}
		fresh.Set("vehicle", in.VehicleID)
		fresh.Set("vehicleLink", link)
		if err := tx.Save(fresh); err != nil {
			return err
		}
		for _, table := range []string{"trips", "live_vehicle_states"} {
			records, err := tx.FindAllRecords(table, dbx.HashExp{"session": session.Id})
			if err != nil {
				return err
			}
			for _, r := range records {
				r.Set("vehicle", in.VehicleID)
				if err := tx.Save(r); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}

// history returns recent detailed samples of one agent for the live charts.
func history(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	agent, err := e.App.FindRecordById("agents", q.Get("agent"))
	if err != nil {
		return kit.ErrNotFound
	}
	if _, _, err := kit.Require(e, agent.GetString("company")); err != nil {
		return err
	}
	minutes, err := strconv.Atoi(q.Get("minutes"))
	if err != nil || minutes < 1 || minutes > 60 {
		return kit.BadRequest("minutes must be between 1 and 60.")
	}
	var rows []sampleRow
	err = e.App.DB().NewQuery(`SELECT t.[[sequence]], t.[[capturedAt]], t.[[data]] FROM {{sessions}} s
		JOIN {{telemetry_samples}} t ON t.[[session]] = s.[[id]]
		WHERE s.[[agent]] = {:agent} AND s.[[lastCapturedAt]] >= {:from} AND t.[[capturedAt]] >= {:from}
		ORDER BY t.[[capturedAt]] LIMIT 5000`).Bind(dbx.Params{"agent": agent.Id,
		"from": time.Now().UTC().Add(-time.Duration(minutes) * time.Minute).Format(types.DefaultDateLayout)}).All(&rows)
	if err != nil {
		return err
	}
	points := make([]map[string]any, len(rows))
	for i, r := range rows {
		points[i] = map[string]any{"at": r.CapturedAt.Time(), "sample": json.RawMessage(r.Data)}
	}
	return e.JSON(http.StatusOK, map[string]any{"points": points})
}

// parseRange reads an inclusive from and an exclusive to.
func parseRange(e *core.RequestEvent) (from, to time.Time, err error) {
	q := e.Request.URL.Query()
	from, err1 := time.Parse(time.RFC3339, q.Get("from"))
	to, err2 := time.Parse(time.RFC3339, q.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) || to.Sub(from) > 3*366*24*time.Hour {
		return from, to, kit.BadRequest("Provide a valid time range of at most three years.")
	}
	return from.UTC(), to.UTC(), nil
}

func queryTrips(e *core.RequestEvent) (company *core.Record, trips []*core.Record, err error) {
	q := e.Request.URL.Query()
	if _, _, err := kit.Require(e, q.Get("company")); err != nil {
		return nil, nil, err
	}
	company, err = e.App.FindRecordById("companies", q.Get("company"))
	if err != nil {
		return nil, nil, kit.ErrNotFound
	}
	from, to, err := parseRange(e)
	if err != nil {
		return nil, nil, err
	}
	filter := "company = {:c} && startedAt >= {:from} && startedAt < {:to}"
	params := dbx.Params{"c": company.Id, "from": from.Format(types.DefaultDateLayout), "to": to.Format(types.DefaultDateLayout)}
	for _, key := range []string{"driver", "vehicle"} {
		if v := q.Get(key); v != "" {
			filter += " && " + key + " = {:" + key + "}"
			params[key] = v
		}
	}
	trips, err = e.App.FindRecordsByFilter("trips", filter, "startedAt", maxTripsQuery, 0, params)
	return company, trips, err
}

func optional(r *core.Record, field string) *float64 {
	var v *float64
	if err := r.UnmarshalJSONField(field, &v); err != nil {
		return nil
	}
	return v
}

// Known is a sum with its data coverage. Total is nil when no trip has a value.
type Known struct {
	Total *float64 `json:"total"`
	Trips int      `json:"trips"`
}

func (k *Known) add(v *float64) {
	if v == nil {
		return
	}
	if k.Total == nil {
		k.Total = new(float64)
	}
	*k.Total += *v
	k.Trips++
}

// Rollup aggregates trips. Hourly values use only trips whose amount is known.
type Rollup struct {
	Key             string   `json:"key"`
	Trips           int      `json:"trips"`
	DurationS       float64  `json:"durationS"`
	MovingS         float64  `json:"movingS"`
	DistanceM       Known    `json:"distanceM"`
	EstimatedTrips  int      `json:"estimatedDistanceTrips"`
	FuelUsedL       Known    `json:"fuelUsedL"`
	EnergyUsedKwh   Known    `json:"energyUsedKwh"`
	Earnings        Known    `json:"earnings"`
	Costs           Known    `json:"costs"`
	EarningsPerHour *float64 `json:"earningsPerHour"`
	earningSeconds  float64
}

func (r *Rollup) add(t *core.Record) {
	r.Trips++
	r.DurationS += t.GetFloat("durationS")
	r.MovingS += t.GetFloat("movingS")
	r.DistanceM.add(optional(t, "distanceM"))
	if t.GetString("distanceMethod") == "speed_estimate" {
		r.EstimatedTrips++
	}
	r.FuelUsedL.add(optional(t, "fuelUsedL"))
	r.EnergyUsedKwh.add(optional(t, "energyUsedKwh"))
	r.Costs.add(optional(t, "costs"))
	if earned := optional(t, "earnings"); earned != nil {
		r.Earnings.add(earned)
		r.earningSeconds += t.GetFloat("durationS")
	}
	if r.Earnings.Total != nil && r.earningSeconds >= 60 {
		perHour := *r.Earnings.Total / r.earningSeconds * 3600
		r.EarningsPerHour = &perHour
	}
}

func summary(e *core.RequestEvent) error {
	company, trips, err := queryTrips(e)
	if err != nil {
		return err
	}
	loc, err := time.LoadLocation(company.GetString("timezone"))
	if err != nil {
		loc = time.UTC
	}
	total := &Rollup{Key: "total"}
	groups := map[string]map[string]*Rollup{"days": {}, "drivers": {}, "vehicles": {}}
	for _, t := range trips {
		total.add(t)
		for group, key := range map[string]string{
			"days":    t.GetDateTime("startedAt").Time().In(loc).Format(time.DateOnly),
			"drivers": t.GetString("driver"), "vehicles": t.GetString("vehicle"),
		} {
			r := groups[group][key]
			if r == nil {
				r = &Rollup{Key: key}
				groups[group][key] = r
			}
			r.add(t)
		}
	}
	out := map[string]any{"total": total, "timezone": loc.String(), "truncated": len(trips) == maxTripsQuery}
	for name, m := range groups {
		list := make([]*Rollup, 0, len(m))
		for _, r := range m {
			list = append(list, r)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Key < list[j].Key })
		out[name] = list
	}
	return e.JSON(http.StatusOK, out)
}

// safeCell prevents a spreadsheet from running user-entered text as a formula.
func safeCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r\n", rune(s[0])) {
		return "'" + s
	}
	return s
}

func exportCSV(e *core.RequestEvent) error {
	company, trips, err := queryTrips(e)
	if err != nil {
		return err
	}
	names := map[string]string{}
	name := func(collection, id, field string) string {
		if id == "" {
			return ""
		}
		if n, ok := names[id]; ok {
			return n
		}
		if r, err := e.App.FindRecordById(collection, id); err == nil {
			names[id] = r.GetString(field)
		}
		return names[id]
	}
	e.Response.Header().Set("Content-Type", "text/csv; charset=utf-8")
	e.Response.Header().Set("Content-Disposition", `attachment; filename="trips.csv"`)
	e.Response.WriteHeader(http.StatusOK)
	w := csv.NewWriter(e.Response)
	currency := company.GetString("currencyLabel")
	if currency == "" {
		currency = "game currency"
	}
	_ = w.Write([]string{"started_at_utc", "ended_at_utc", "driver", "vehicle", "game_vehicle", "state", "source",
		"distance_m", "distance_method", "duration_s", "moving_s", "paused_s", "max_speed_kmh", "fuel_used_l",
		"energy_used_kwh", safeCell("earnings_manual (" + currency + ")"), safeCell("costs_manual (" + currency + ")"), "notes"})
	num := func(r *core.Record, f string) string {
		if v := optional(r, f); v != nil {
			return strconv.FormatFloat(*v, 'f', -1, 64)
		}
		return "" // unknown is empty, never zero
	}
	for _, t := range trips {
		var ref protocol.VehicleRef
		_ = t.UnmarshalJSONField("vehicleRef", &ref)
		_ = w.Write([]string{
			t.GetDateTime("startedAt").Time().Format(time.RFC3339), t.GetDateTime("endedAt").Time().Format(time.RFC3339),
			safeCell(name("users", t.GetString("driver"), "name")), safeCell(name("vehicles", t.GetString("vehicle"), "label")),
			safeCell(ref.Name), t.GetString("state"), t.GetString("source"), num(t, "distanceM"), t.GetString("distanceMethod"),
			fmt.Sprintf("%.0f", t.GetFloat("durationS")), fmt.Sprintf("%.0f", t.GetFloat("movingS")),
			fmt.Sprintf("%.0f", t.GetFloat("pausedS")), num(t, "maxSpeedKmh"), num(t, "fuelUsedL"), num(t, "energyUsedKwh"),
			num(t, "earnings"), num(t, "costs"), safeCell(t.GetString("notes")),
		})
	}
	w.Flush()
	return w.Error()
}
