package trips

import (
	"cmp"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/integrations"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
)

// Rank is what one driver did in a period. Averages use only the trips that have the
// needed values, so a missing value never looks like a good one.
type Rank struct {
	Driver        string   `json:"driver"`
	Trips         int      `json:"trips"`
	DistanceM     float64  `json:"distanceM"`
	MovingS       float64  `json:"movingS"`
	DeliveredKg   float64  `json:"deliveredKg"`
	Deliveries    int      `json:"deliveries"`
	Jobs          int      `json:"jobs"`
	Earned        *float64 `json:"earned"` // nil: no visible balance
	FuelUsedL     float64  `json:"fuelUsedL"`
	FuelPer100Km  *float64 `json:"fuelPer100Km"`
	FuelPer100Tkm *float64 `json:"fuelPer100Tkm"` // litres for 100 tonne-kilometres
	HardPer100Km  *float64 `json:"hardPer100Km"`  // hard braking and sharp turns
	SpeedingShare *float64 `json:"speedingShare"` // of the time on roads with a known limit

	fuelM, tkm, tkmFuel, styleM, hard, speedingS, limitS float64
}

const minStyleM = 5000 // below this, one event would decide everything

func (r *Rank) add(t *core.Record) {
	r.Trips++
	r.MovingS += t.GetFloat("movingS")
	distance, fuel := optional(t, "distanceM"), optional(t, "fuelUsedL")
	if distance != nil {
		r.DistanceM += *distance
	}
	if fuel != nil {
		r.FuelUsedL += *fuel
		if distance != nil {
			r.fuelM += *distance
		}
	}
	var s *drive.Stats
	if err := t.UnmarshalJSONField("stats", &s); err != nil || s == nil {
		return
	}
	if s.TonneKm != nil && fuel != nil && *s.TonneKm > 0 {
		r.tkm += *s.TonneKm
		r.tkmFuel += *fuel
	}
	r.styleM += s.StyleM
	r.hard += float64(s.HardBrakes)
	if s.SharpTurns != nil {
		r.hard += float64(*s.SharpTurns)
	}
	r.speedingS += s.SpeedingS
	r.limitS += s.LimitS
}

func (r *Rank) finish() {
	ratio := func(a, b, factor, least float64) *float64 {
		if b < least || b <= 0 {
			return nil
		}
		v := math.Round(a/b*factor*100) / 100
		return &v
	}
	r.FuelPer100Km = ratio(r.FuelUsedL, r.fuelM/1000, 100, 1)
	r.FuelPer100Tkm = ratio(r.tkmFuel, r.tkm, 100, 1)
	r.HardPer100Km = ratio(r.hard, r.styleM/1000, 100, minStyleM/1000)
	r.SpeedingShare = ratio(r.speedingS, r.limitS, 1, 60)
}

// Ranking adds up the drives of every member, longest distance first.
func Ranking(app core.App, company string, from, to time.Time) ([]*Rank, error) {
	params := dbx.Params{"c": company, "from": from.UTC().Format(types.DefaultDateLayout), "to": to.UTC().Format(types.DefaultDateLayout)}
	list, err := app.FindRecordsByFilter("trips", "company = {:c} && startedAt >= {:from} && startedAt < {:to}", "", maxTripsQuery, 0, params)
	if err != nil {
		return nil, err
	}
	ranks := map[string]*Rank{}
	of := func(driver string) *Rank {
		if ranks[driver] == nil {
			ranks[driver] = &Rank{Driver: driver}
		}
		return ranks[driver]
	}
	for _, t := range list {
		of(t.GetString("driver")).add(t)
	}
	var sums []struct {
		Driver string  `db:"driver"`
		N      int     `db:"n"`
		Kg     float64 `db:"kg"`
	}
	if err := app.DB().NewQuery(`SELECT [[driver]], COUNT(*) AS n, -SUM([[kg]]) AS kg FROM {{handlings}} WHERE [[company]] = {:c} AND [[kg]] < 0 AND [[open]] = FALSE
		AND [[at]] >= {:from} AND [[at]] < {:to} GROUP BY [[driver]]`).Bind(params).All(&sums); err != nil {
		return nil, err
	}
	for _, s := range sums {
		r := of(s.Driver)
		r.Deliveries, r.DeliveredKg = s.N, s.Kg
	}
	sums = nil
	if err := app.DB().NewQuery(`SELECT [[assignee]] AS driver, COUNT(*) AS n, 0 AS kg FROM {{orders}} WHERE [[company]] = {:c} AND [[status]] = 'done' AND [[assignee]] != ''
		AND [[doneAt]] >= {:from} AND [[doneAt]] < {:to} GROUP BY [[assignee]]`).Bind(params).All(&sums); err != nil {
		return nil, err
	}
	for _, s := range sums {
		of(s.Driver).Jobs = s.N
	}
	sums = nil
	if err := app.DB().NewQuery(`SELECT [[driver]], COUNT(*) AS n, COALESCE(SUM(CASE WHEN [[kind]] IN ('delivery', 'income') THEN [[amount]] END), 0) AS kg FROM {{ledger}}
		WHERE [[company]] = {:c} AND [[at]] >= {:from} AND [[at]] < {:to} GROUP BY [[driver]]`).Bind(params).All(&sums); err != nil {
		return nil, err
	}
	for _, s := range sums {
		of(s.Driver).Earned = &s.Kg
	}
	out := make([]*Rank, 0, len(ranks))
	for _, r := range ranks {
		r.finish()
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b *Rank) int {
		return cmp.Or(cmp.Compare(b.DistanceM, a.DistanceM), cmp.Compare(a.Driver, b.Driver))
	})
	return out, nil
}

func ranking(e *core.RequestEvent) error {
	company := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	from, to, err := parseRange(e)
	if err != nil {
		return err
	}
	list, err := Ranking(e.App, company, from, to)
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"drivers": list})
}

// Summary is the message for Discord, or "" when nobody drove.
func Summary(app core.App, company *core.Record, from, to time.Time) (string, error) {
	list, err := Ranking(app, company.Id, from, to)
	if err != nil {
		return "", err
	}
	var all Rank
	for _, r := range list {
		all.Trips, all.DistanceM, all.MovingS = all.Trips+r.Trips, all.DistanceM+r.DistanceM, all.MovingS+r.MovingS
		all.DeliveredKg, all.Jobs, all.FuelUsedL = all.DeliveredKg+r.DeliveredKg, all.Jobs+r.Jobs, all.FuelUsedL+r.FuelUsedL
	}
	if all.Trips == 0 {
		return "", nil
	}
	name := func(id string) string {
		if u, err := app.FindRecordById("users", id); err == nil {
			return integrations.Plain(u.GetString("name"))
		}
		return "Former member"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**%s, %s to %s**\n", integrations.Plain(company.GetString("name")), from.Format("2 January"), to.AddDate(0, 0, -1).Format("2 January"))
	count := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	fmt.Fprintf(&b, "Together: %.0f km in %.1f hours, %s", all.DistanceM/1000, all.MovingS/3600, count(all.Trips, "trip", "trips"))
	if all.DeliveredKg > 0 {
		fmt.Fprintf(&b, ", %.1f t delivered", all.DeliveredKg/1000)
	}
	if all.Jobs > 0 {
		fmt.Fprintf(&b, ", %s done", count(all.Jobs, "job", "jobs"))
	}
	if all.FuelUsedL > 0 {
		fmt.Fprintf(&b, ", %.0f L of fuel", all.FuelUsedL)
	}
	b.WriteString("\n")
	for i, r := range list[:min(len(list), 10)] {
		fmt.Fprintf(&b, "%d. %s: %.0f km", i+1, name(r.Driver), r.DistanceM/1000)
		if r.DeliveredKg > 0 {
			fmt.Fprintf(&b, ", %.1f t", r.DeliveredKg/1000)
		}
		b.WriteString("\n")
	}
	best := func(title, unit string, value func(*Rank) *float64) {
		var winner *Rank
		known := 0
		for _, r := range list {
			if v := value(r); v != nil {
				if known++; winner == nil || *v < *value(winner) {
					winner = r
				}
			}
		}
		if known > 1 { // nobody wins alone
			fmt.Fprintf(&b, "%s: %s (%.1f %s)\n", title, name(winner.Driver), *value(winner), unit)
		}
	}
	best("Calmest driving", "hard moments per 100 km", func(r *Rank) *float64 { return r.HardPer100Km })
	best("Least fuel", "L per 100 km", func(r *Rank) *float64 { return r.FuelPer100Km })
	return b.String(), nil
}

// Thousands writes a number with separators, such as 5,000.
func Thousands(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	whole, part, _ := strings.Cut(s, ".")
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if part != "" {
		return whole + "." + part
	}
	return whole
}
