package goals

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
)

// Badge is something that a member can earn in several steps. What counts is everything
// that the member has ever driven for the organization.
type Badge struct {
	Key   string    `json:"key"`
	Name  string    `json:"name"`
	Steps []float64 `json:"steps"`
	// One and Many describe a step: "Drive 100 km".
	One  string `json:"one"`
	Many string `json:"many"`
}

// Badges is the list of all badges. The key of a badge must never change its meaning.
var Badges = []Badge{
	{"distance", "On the road", []float64{100, 1000, 5000, 20_000}, "Drive % km", "Drive % km"},
	{"delivered", "Haulier", []float64{10, 100, 1000, 5000}, "Deliver % t", "Deliver % t"},
	{"jobs", "Reliable", []float64{1, 10, 50, 200}, "Finish a job", "Finish % jobs"},
	{"longhaul", "Long haul", []float64{25, 50, 100}, "Drive % km in one trip", "Drive % km in one trip"},
	{"heavy", "Heavy load", []float64{10, 25, 40}, "Deliver % t at once", "Deliver % t at once"},
	{"smooth", "Smooth driver", []float64{1, 10, 50}, "Drive 10 km without a hard moment", "Drive 10 km without a hard moment, % times"},
	{"limit", "By the book", []float64{1, 10, 50}, "Drive 10 km without speeding", "Drive 10 km without speeding, % times"},
	{"laps", "Racer", []float64{1, 25, 100}, "Drive a timed lap", "Drive % timed laps"},
	{"records", "Record holder", []float64{1, 3, 10}, "Hold the best time of a challenge", "Hold the best time of % challenges"},
}

const cleanM = 10_000 // a shorter trip without a mistake is luck

// Text describes a step.
func (b *Badge) Text(step float64) string {
	if step == 1 {
		return b.One
	}
	return strings.Replace(b.Many, "%", trips.Thousands(step), 1)
}

type sum struct {
	User string  `db:"user"`
	V    float64 `db:"v"`
}

// values counts for every badge and member. Records need somebody else who has tried.
func values(app core.App, company string) (map[string]map[string]float64, error) {
	out := map[string]map[string]float64{}
	clean := fmt.Sprintf("CAST([[distanceM]] AS REAL) >= %d AND json_extract([[stats]], '$.styleM') >= %d", cleanM, cleanM)
	times := `SELECT [[challenge]], [[driver]], MIN([[seconds]]) AS s FROM {{challenge_runs}} WHERE [[company]] = {:c} AND [[driver]] != '' GROUP BY [[challenge]], [[driver]]`
	for key, query := range map[string]string{
		"distance":  `SELECT [[driver]] AS user, SUM(CAST([[distanceM]] AS REAL)) / 1000 AS v FROM {{trips}} WHERE [[company]] = {:c} GROUP BY 1`,
		"longhaul":  `SELECT [[driver]] AS user, MAX(CAST([[distanceM]] AS REAL)) / 1000 AS v FROM {{trips}} WHERE [[company]] = {:c} GROUP BY 1`,
		"smooth":    `SELECT [[driver]] AS user, COUNT(*) AS v FROM {{trips}} WHERE [[company]] = {:c} AND ` + clean + ` AND json_extract([[stats]], '$.hardBrakes') = 0 AND json_extract([[stats]], '$.sharpTurns') = 0 GROUP BY 1`,
		"limit":     `SELECT [[driver]] AS user, COUNT(*) AS v FROM {{trips}} WHERE [[company]] = {:c} AND ` + clean + ` AND json_extract([[stats]], '$.limitS') >= 300 AND json_extract([[stats]], '$.speedingS') = 0 GROUP BY 1`,
		"delivered": `SELECT [[driver]] AS user, -SUM([[kg]]) / 1000 AS v FROM {{handlings}} WHERE [[company]] = {:c} AND [[kg]] < 0 AND [[open]] = FALSE GROUP BY 1`,
		"heavy":     `SELECT [[driver]] AS user, -MIN([[kg]]) / 1000 AS v FROM {{handlings}} WHERE [[company]] = {:c} AND [[kg]] < 0 AND [[open]] = FALSE GROUP BY 1`,
		"jobs":      `SELECT [[assignee]] AS user, COUNT(*) AS v FROM {{orders}} WHERE [[company]] = {:c} AND [[status]] = 'done' GROUP BY 1`,
		"laps": `SELECT [[driver]] AS user, COUNT(*) AS v FROM (SELECT [[driver]] FROM {{race_laps}} WHERE [[company]] = {:c}
			UNION ALL SELECT [[driver]] FROM {{challenge_runs}} WHERE [[company]] = {:c}) GROUP BY 1`,
		"records": `WITH t AS (` + times + `) SELECT a.[[driver]] AS user, COUNT(*) AS v FROM t a
			WHERE EXISTS (SELECT 1 FROM t b WHERE b.[[challenge]] = a.[[challenge]] AND b.[[driver]] != a.[[driver]])
			AND NOT EXISTS (SELECT 1 FROM t b WHERE b.[[challenge]] = a.[[challenge]] AND b.s < a.s) GROUP BY 1`,
	} {
		var rows []sum
		if err := app.DB().NewQuery(query).Bind(dbx.Params{"c": company}).All(&rows); err != nil {
			return nil, err
		}
		out[key] = map[string]float64{}
		for _, r := range rows {
			if r.User != "" {
				out[key][r.User] = r.V
			}
		}
	}
	return out, nil
}

// Award gives the badges that members of an organization have earned since the last call.
func Award(app core.App, company string, now time.Time) ([]Reached, error) {
	all, err := values(app, company)
	if err != nil {
		return nil, err
	}
	given, err := app.FindAllRecords("badges", dbx.HashExp{"company": company})
	if err != nil {
		return nil, err
	}
	type key struct {
		user, badge string
		level       int
	}
	has := map[key]bool{}
	for _, r := range given {
		has[key{r.GetString("user"), r.GetString("badge"), r.GetInt("level")}] = true
	}
	members, err := app.FindAllRecords("memberships", dbx.HashExp{"company": company})
	if err != nil {
		return nil, err
	}
	c, err := app.FindCachedCollectionByNameOrId("badges")
	if err != nil {
		return nil, err
	}
	var out []Reached
	for _, m := range members {
		user := m.GetString("user")
		var names []string
		for i := range Badges {
			b := &Badges[i]
			best := 0
			for n, step := range b.Steps {
				level := n + 1
				if all[b.Key][user] < step || has[key{user, b.Key, level}] {
					continue
				}
				r := core.NewRecord(c)
				r.Load(map[string]any{"company": company, "user": user, "badge": b.Key, "level": level, "at": now.UTC()})
				if err := app.Save(r); err != nil {
					return out, err
				}
				best = level
			}
			if best > 0 { // several steps at once are one message
				names = append(names, fmt.Sprintf("%s (%s)", b.Name, lower(b.Text(b.Steps[best-1]))))
			}
		}
		if len(names) > 0 {
			out = append(out, Reached{Company: company, User: user, ID: user, Message: strings.Join(names, ", ")})
		}
	}
	return out, nil
}

func lower(s string) string { return strings.ToLower(s[:1]) + s[1:] }

// Active returns the organizations that have driven or finished something since a moment.
func Active(app core.App, since time.Time) ([]string, error) {
	var ids []string
	err := app.DB().NewQuery(`SELECT DISTINCT [[company]] FROM {{trips}} WHERE [[updated]] >= {:t} UNION SELECT DISTINCT [[company]] FROM {{orders}} WHERE [[updated]] >= {:t}`).
		Bind(dbx.Params{"t": since.UTC().Format(types.DefaultDateLayout)}).Column(&ids)
	return ids, err
}

func badges(e *core.RequestEvent) error {
	company := e.Request.URL.Query().Get("company")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	all, err := values(e.App, company)
	if err != nil {
		return err
	}
	type step struct {
		Target float64 `json:"target"`
		Text   string  `json:"text"`
	}
	type badge struct {
		Key    string             `json:"key"`
		Name   string             `json:"name"`
		Steps  []step             `json:"steps"`
		Values map[string]float64 `json:"values"` // by member
	}
	out := make([]badge, len(Badges))
	for i := range Badges {
		b := &Badges[i]
		out[i] = badge{Key: b.Key, Name: b.Name, Values: all[b.Key]}
		for _, s := range b.Steps {
			out[i].Steps = append(out[i].Steps, step{s, b.Text(s)})
		}
	}
	return e.JSON(http.StatusOK, map[string]any{"badges": out})
}
