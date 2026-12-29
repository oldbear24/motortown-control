package trips

import (
	"net/http"
	"slices"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
)

const maxProblemPlaces = 3000

// saveProblems stores where a finished trip had problems. They go with the trip.
func saveProblems(tx core.App, trip *core.Record, pts []drive.Point) error {
	if _, err := tx.DB().Delete("road_problems", dbx.HashExp{"trip": trip.Id}).Execute(); err != nil {
		return err
	}
	for _, p := range drive.Problems(pts) {
		if _, err := tx.DB().NewQuery(`INSERT INTO {{road_problems}} ([[id]], [[company]], [[trip]], [[kind]], [[cx]], [[cy]], [[x]], [[y]], [[n]], [[amount]], [[at]])
			VALUES ({:id}, {:company}, {:trip}, {:kind}, {:cx}, {:cy}, {:x}, {:y}, {:n}, {:amount}, {:at})`).Bind(dbx.Params{
			"id": core.GenerateDefaultRandomId(), "company": trip.GetString("company"), "trip": trip.Id, "kind": p.Kind, "cx": p.CX, "cy": p.CY, "x": p.X, "y": p.Y,
			"n": p.N, "amount": p.Amount, "at": p.At.UTC().Format(types.DefaultDateLayout)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// ProblemPlace is one area with everything that happened there.
type ProblemPlace struct {
	X      float64 `db:"x" json:"x"`
	Y      float64 `db:"y" json:"y"`
	Amount float64 `db:"amount" json:"amount"` // events, or seconds
	Trips  int     `db:"trips" json:"trips"`
}

// problems returns the places with the most problems of one kind.
func problems(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	company, kind := q.Get("company"), q.Get("kind")
	if _, _, err := kit.Require(e, company); err != nil {
		return err
	}
	from, to, err := parseRange(e)
	if err != nil {
		return err
	}
	if !slices.Contains(drive.ProblemKinds, kind) {
		return kit.BadRequest("Unknown kind of problem.")
	}
	params := dbx.Params{"c": company, "kind": kind, "driver": q.Get("driver"), "n": maxProblemPlaces,
		"from": from.Format(types.DefaultDateLayout), "to": to.Format(types.DefaultDateLayout)}
	list := []ProblemPlace{}
	if err := e.App.DB().NewQuery(`SELECT SUM(p.[[x]] * p.[[n]]) / SUM(p.[[n]]) AS x, SUM(p.[[y]] * p.[[n]]) / SUM(p.[[n]]) AS y, SUM(p.[[amount]]) AS amount, COUNT(DISTINCT p.[[trip]]) AS trips
		FROM {{road_problems}} p JOIN {{trips}} t ON t.[[id]] = p.[[trip]]
		WHERE p.[[company]] = {:c} AND p.[[kind]] = {:kind} AND p.[[at]] >= {:from} AND p.[[at]] < {:to} AND ({:driver} = '' OR t.[[driver]] = {:driver})
		GROUP BY p.[[cx]], p.[[cy]] ORDER BY amount DESC LIMIT {:n}`).Bind(params).All(&list); err != nil {
		return err
	}
	return e.JSON(http.StatusOK, map[string]any{"places": list})
}

func registerProblems(se *core.ServeEvent) {
	se.Router.Group(kit.Prefix).GET("/map/problems", kit.Handle(problems)).Bind(apis.Gzip())
}
