package trips

import (
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/apis"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	roadCellM    = 10.0
	roadStepM    = 8.0
	roadMaxGap   = 3 * time.Second // a longer gap could cut a corner
	maxRoadCells = 500_000         // per organization
	roadPage     = 50_000
)

type roadPiece struct {
	cx, cy       int
	x, y, px, py float64
}

// roadPieces turns a driven path into short pieces, at most one per cell. Paused time,
// gaps and jumps leave a hole instead of an invented road.
func roadPieces(pts []Point) []roadPiece {
	seen := map[[2]int]bool{}
	var out []roadPiece
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		dt := b.At.Sub(a.At)
		if a.Pos == nil || b.Pos == nil || a.Paused || b.Paused || dt <= 0 || dt > roadMaxGap {
			continue
		}
		d := math.Hypot(b.Pos.X-a.Pos.X, b.Pos.Y-a.Pos.Y)
		if d < 0.5 || d > plausibleM(a, b, dt.Seconds()) {
			continue
		}
		n := int(math.Ceil(d / roadStepM))
		px, py := a.Pos.X, a.Pos.Y
		for k := 1; k <= n; k++ {
			t := float64(k) / float64(n)
			x, y := a.Pos.X+t*(b.Pos.X-a.Pos.X), a.Pos.Y+t*(b.Pos.Y-a.Pos.Y)
			cell := [2]int{int(math.Floor(x / roadCellM)), int(math.Floor(y / roadCellM))}
			if !seen[cell] {
				seen[cell] = true
				out = append(out, roadPiece{cell[0], cell[1], units.Round(x, 1), units.Round(y, 1), units.Round(px, 1), units.Round(py, 1)})
			}
			px, py = x, y
		}
	}
	return out
}

func saveRoads(tx core.App, company string, pieces []roadPiece) error {
	if len(pieces) == 0 {
		return nil
	}
	n, err := tx.CountRecords("driven_roads", dbx.HashExp{"company": company})
	if err != nil || n > maxRoadCells {
		return err
	}
	for _, p := range pieces {
		_, err := tx.DB().NewQuery(`INSERT INTO {{driven_roads}} ([[id]], [[company]], [[cx]], [[cy]], [[x]], [[y]], [[px]], [[py]])
			VALUES ({:id}, {:company}, {:cx}, {:cy}, {:x}, {:y}, {:px}, {:py}) ON CONFLICT ([[company]], [[cx]], [[cy]]) DO NOTHING`).
			Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "company": company, "cx": p.cx, "cy": p.cy,
				"x": p.x, "y": p.y, "px": p.px, "py": p.py}).Execute()
		if err != nil {
			return err
		}
	}
	return nil
}

func registerRoads(se *core.ServeEvent) {
	g := se.Router.Group(kit.Prefix)
	g.GET("/map/driven", kit.Handle(drivenRoads)).Bind(apis.Gzip())
	g.POST("/map/driven/clear", kit.Handle(clearRoads))
}

// drivenRoads returns pieces as a flat list of x1, y1, x2, y2. The cursor lets a page load
// only what has been added since its last request.
func drivenRoads(e *core.RequestEvent) error {
	q := e.Request.URL.Query()
	if _, _, err := kit.Require(e, q.Get("company")); err != nil {
		return err
	}
	after, err := strconv.ParseInt(q.Get("after"), 10, 64)
	if q.Get("after") != "" && (err != nil || after < 0) {
		return kit.BadRequest("Invalid cursor.")
	}
	var rows []struct {
		RowID int64   `db:"rid"`
		X     float64 `db:"x"`
		Y     float64 `db:"y"`
		PX    float64 `db:"px"`
		PY    float64 `db:"py"`
	}
	err = e.App.DB().NewQuery(`SELECT rowid AS rid, [[x]], [[y]], [[px]], [[py]] FROM {{driven_roads}}
		WHERE [[company]] = {:c} AND rowid > {:after} ORDER BY rowid LIMIT {:n}`).
		Bind(dbx.Params{"c": q.Get("company"), "after": after, "n": roadPage}).All(&rows)
	if err != nil {
		return err
	}
	lines := make([]float64, 0, 4*len(rows))
	for _, r := range rows {
		lines = append(lines, r.PX, r.PY, r.X, r.Y)
		after = r.RowID
	}
	return e.JSON(http.StatusOK, map[string]any{"cursor": after, "lines": lines, "more": len(rows) == roadPage})
}

func clearRoads(e *core.RequestEvent) error {
	var in struct {
		Company string `json:"company"`
	}
	if err := kit.Decode(e, bodyLimit, &in); err != nil {
		return err
	}
	user, _, err := kit.Require(e, in.Company, kit.Managers...)
	if err != nil {
		return err
	}
	err = e.App.RunInTransaction(func(tx core.App) error {
		if _, err := tx.DB().Delete("driven_roads", dbx.HashExp{"company": in.Company}).Execute(); err != nil {
			return err
		}
		return kit.Audit(tx, in.Company, user.Id, "map.clear_driven", "driven_roads", "", "")
	})
	if err != nil {
		return err
	}
	return e.NoContent(http.StatusNoContent)
}
