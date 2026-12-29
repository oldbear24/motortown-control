package routing

import (
	"encoding/json"
	"math"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	speedCellM   = 50.0
	speedPieceM  = 25.0
	speedMaxRows = 500_000 // per organization
	maxPasses    = 20      // older drives count less and less
	holdUpMax    = 60 * time.Second
	standingM    = 1.0
	enoughM      = 15.0 // a shorter way through a cell says nothing about it
	averageMinM  = 2000.0
	learnAtOnce  = 40
	freshLive    = 10 * time.Minute
	loadedShare  = 0.15 // of the weight of the vehicle with its cargo
	loadedMinKg  = 1000.0
)

// Load of a vehicle. Empty text means that the weight is not known.
const (
	WithoutCargo = "empty"
	WithCargo    = "loaded"
)

func loadOf(cargo, trailers, gross *float64) string {
	if cargo == nil {
		return ""
	}
	kg := *cargo
	if trailers != nil {
		kg += *trailers
	}
	if kg >= loadedMinKg || (gross != nil && *gross > 0 && kg >= *gross*loadedShare) {
		return WithCargo
	}
	return WithoutCargo
}

// Who says for whom a time is estimated. Unknown parts are empty.
type Who struct{ Driver, Model, Load string }

type cellKey struct{ cx, cy int }

type speedRow struct {
	Driver  string  `db:"driver"`
	Model   string  `db:"model"`
	Load    string  `db:"load"`
	CX      int     `db:"cx"`
	CY      int     `db:"cy"`
	Dir     int     `db:"dir"`
	Seconds float64 `db:"seconds"`
	Metres  float64 `db:"metres"`
}

// Speeds are the speeds at which the members of an organization have driven its roads.
type Speeds struct {
	cells map[cellKey][]speedRow
	total map[Who][2]float64 // seconds and metres of every kind of drive
}

// direction divides the compass into eight parts.
func direction(dx, dy float64) int {
	return (int(math.Round(math.Atan2(dy, dx)/(math.Pi/4))) + 8) % 8
}

func cellAt(x, y float64) cellKey {
	return cellKey{int(math.Floor(x / speedCellM)), int(math.Floor(y / speedCellM))}
}

// ranks lists what may stand in for a drive, the most similar first.
func ranks(w Who) []func(r *speedRow) bool {
	return []func(r *speedRow) bool{
		func(r *speedRow) bool { return r.Driver == w.Driver && r.Model == w.Model && r.Load == w.Load },
		func(r *speedRow) bool { return r.Driver == w.Driver && r.Load == w.Load },
		func(r *speedRow) bool { return r.Model == w.Model && r.Load == w.Load },
		func(r *speedRow) bool { return r.Load == w.Load },
		func(*speedRow) bool { return true },
	}
}

// pace returns the seconds for a metre at a place in a direction, or 0 when nobody has
// driven there.
func (s *Speeds) pace(x, y float64, dir int, w Who) float64 {
	c := cellAt(x, y)
	at := func(cells ...cellKey) float64 {
		for _, fits := range ranks(w) {
			var seconds, metres float64
			for _, k := range cells {
				rows := s.cells[k]
				for i := range rows {
					// The road of the map and the driven one never have quite the same direction.
					if d := (rows[i].Dir - dir + 8) % 8; (d <= 1 || d == 7) && fits(&rows[i]) {
						seconds, metres = seconds+rows[i].Seconds, metres+rows[i].Metres
					}
				}
			}
			if metres >= enoughM {
				return seconds / metres
			}
		}
		return 0
	}
	if p := at(c); p > 0 {
		return p
	}
	// The lane may lie just across the border of the cell.
	var around []cellKey
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			around = append(around, cellKey{c.cx + dx, c.cy + dy})
		}
	}
	return at(around...)
}

// average is the pace of similar drives everywhere. It stands in for roads that nobody has
// driven yet.
func (s *Speeds) average(w Who) float64 {
	for _, fits := range ranks(w) {
		var seconds, metres float64
		for k, v := range s.total {
			if fits(&speedRow{Driver: k.Driver, Model: k.Model, Load: k.Load}) {
				seconds, metres = seconds+v[0], metres+v[1]
			}
		}
		if metres >= averageMinM {
			return seconds / metres
		}
	}
	return 0
}

// Along estimates the time for a way: the seconds at every coordinate, and the share of the
// way on which somebody has driven before. It is nil when too little has been driven.
func (s *Speeds) Along(path [][2]float64, w Who) (times []float64, known float64) {
	if s == nil || len(path) < 2 {
		return nil, 0
	}
	other := s.average(w)
	if other == 0 {
		return nil, 0
	}
	times = make([]float64, len(path))
	var total, driven, seconds float64
	for i := 1; i < len(path); i++ {
		a, b := path[i-1], path[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		l := math.Hypot(dx, dy)
		dir, n := direction(dx, dy), math.Ceil(l/speedPieceM)
		for k := range int(n) {
			t := (float64(k) + 0.5) / n
			p := s.pace(a[0]+dx*t, a[1]+dy*t, dir, w)
			if p > 0 {
				driven += l / n
			} else {
				p = other
			}
			seconds += p * l / n
		}
		total += l
		times[i] = units.Round(seconds, 1)
	}
	if total > 0 {
		known = units.Round(driven/total, 3)
	}
	return times, known
}

// ---- learning

// passage collects the drives of one trip through the cells.
type passage struct{ seconds, metres float64 }

// passages turns a stored track into times per cell. Short stops count, because traffic
// lights are a part of every way. Long ones do not: that is loading or a break.
func passages(points []drive.TrackPoint) map[Who]map[[3]int]passage {
	out := map[Who]map[[3]int]passage{}
	add := func(load string, x, y float64, dir int, seconds, metres float64) {
		w := Who{Load: load}
		if out[w] == nil {
			out[w] = map[[3]int]passage{}
		}
		c := cellAt(x, y)
		k := [3]int{c.cx, c.cy, dir}
		p := out[w][k]
		out[w][k] = passage{p.seconds + seconds, p.metres + metres}
	}
	type moment struct {
		CargoKg    *float64 `json:"cargoWeightKg"`
		TrailersKg *float64 `json:"trailerCargoWeightKg"`
		GrossKg    *float64 `json:"grossWeightKg"`
		Paused     bool     `json:"paused"`
	}
	read := func(p *drive.TrackPoint) (m moment) { _ = json.Unmarshal(p.Metrics, &m); return m }
	var before moment
	held, dir := 0.0, -1 // seconds of the current stop, and the direction of the last way
	for i := range points {
		b, now := &points[i], read(&points[i])
		if i == 0 || b.Break || b.Position == nil || points[i-1].Position == nil || now.Paused || before.Paused {
			before, held, dir = now, 0, -1
			continue
		}
		a, dt := &points[i-1], b.At.Sub(points[i-1].At).Seconds()
		way := append(append([][2]float64{{a.Position.X, a.Position.Y}}, b.Via...), [2]float64{b.Position.X, b.Position.Y})
		length := 0.0
		for k := 1; k < len(way); k++ {
			length += math.Hypot(way[k][0]-way[k-1][0], way[k][1]-way[k-1][1])
		}
		load := loadOf(now.CargoKg, now.TrailersKg, now.GrossKg)
		before = now
		if length < standingM {
			held += dt
			continue
		}
		if held > 0 && held <= holdUpMax.Seconds() && dir >= 0 {
			add(load, a.Position.X, a.Position.Y, dir, held, 0)
		}
		held = 0
		for k := 1; k < len(way); k++ {
			p, q := way[k-1], way[k]
			dx, dy := q[0]-p[0], q[1]-p[1]
			l := math.Hypot(dx, dy)
			if l == 0 {
				continue
			}
			dir = direction(dx, dy)
			n := math.Ceil(l / speedPieceM)
			for j := range int(n) {
				t := (float64(j) + 0.5) / n
				add(load, p[0]+dx*t, p[1]+dy*t, dir, dt*l/length/n, l/n)
			}
		}
	}
	return out
}

func speedsKey(company string) string { return "motortown.speeds." + company }

// Learn adds finished trips to the known speeds and returns how many. It reads the stored
// tracks, so drives from before an update count as well. A trip that goes on after an
// interruption is continued where it was left.
func Learn(app core.App) (int, error) {
	var trips []struct {
		ID         string `db:"id"`
		Company    string `db:"company"`
		Driver     string `db:"driver"`
		VehicleRef string `db:"vehicleRef"`
		LearnedTo  int64  `db:"learnedTo"`
		To         int64  `db:"endSequence"`
	}
	if err := app.DB().NewQuery(`SELECT [[id]], [[company]], [[driver]], COALESCE([[vehicleRef]], 'null') AS vehicleRef, [[learnedTo]], [[endSequence]] FROM {{trips}}
		WHERE [[state]] = 'completed' AND [[learnedTo]] < [[endSequence]] ORDER BY [[startedAt]] LIMIT {:n}`).Bind(dbx.Params{"n": learnAtOnce}).All(&trips); err != nil {
		return 0, err
	}
	for _, t := range trips {
		var rows []struct {
			CapturedAt types.DateTime `db:"capturedAt"`
			Position   string         `db:"position"`
			Metrics    string         `db:"metrics"`
		}
		if err := app.DB().Select("capturedAt", "position", "metrics").From("trip_breadcrumbs").Where(dbx.HashExp{"trip": t.ID}).
			AndWhere(dbx.NewExp("[[sequence]] >= {:from}", dbx.Params{"from": t.LearnedTo})).OrderBy("sequence").All(&rows); err != nil {
			return 0, err
		}
		points := make([]drive.TrackPoint, len(rows))
		for i, r := range rows {
			points[i] = drive.TrackPoint{At: r.CapturedAt.Time(), Metrics: json.RawMessage(r.Metrics)}
			var stored *drive.StoredPosition
			// A damaged point is a hole. An error here would stop learning for everybody.
			if json.Unmarshal([]byte(r.Position), &stored) == nil && stored != nil {
				points[i].Position, points[i].Via = &stored.Position, stored.Via
			}
		}
		var ref *protocol.VehicleRef
		_ = json.Unmarshal([]byte(t.VehicleRef), &ref)
		if ref == nil {
			ref = &protocol.VehicleRef{}
		}
		learned := passages(drive.Finish(points, len(points)+1))
		if err := app.RunInTransaction(func(tx core.App) error {
			var n int
			if err := tx.DB().NewQuery(`SELECT COUNT(*) FROM {{road_speeds}} WHERE [[company]] = {:c}`).Bind(dbx.Params{"c": t.Company}).Row(&n); err != nil {
				return err
			}
			for w, cells := range learned {
				for k, p := range cells {
					if n >= speedMaxRows {
						break
					}
					if _, err := tx.DB().NewQuery(`INSERT INTO {{road_speeds}} ([[id]], [[company]], [[driver]], [[model]], [[load]], [[cx]], [[cy]], [[dir]], [[seconds]], [[metres]], [[passes]])
						VALUES ({:id}, {:company}, {:driver}, {:model}, {:load}, {:cx}, {:cy}, {:dir}, {:s}, {:m}, 1)
						ON CONFLICT ([[company]], [[cx]], [[cy]], [[dir]], [[driver]], [[model]], [[load]]) DO UPDATE SET
						[[seconds]] = [[seconds]] * CASE WHEN [[passes]] >= {:most} THEN 1 - 1.0 / {:most} ELSE 1 END + excluded.[[seconds]],
						[[metres]] = [[metres]] * CASE WHEN [[passes]] >= {:most} THEN 1 - 1.0 / {:most} ELSE 1 END + excluded.[[metres]],
						[[passes]] = MIN([[passes]] + 1, {:most})`).Bind(dbx.Params{"id": core.GenerateDefaultRandomId(), "company": t.Company, "driver": t.Driver,
						"model": ref.Key, "load": w.Load, "cx": k[0], "cy": k[1], "dir": k[2], "s": units.Round(p.seconds, 2), "m": units.Round(p.metres, 1), "most": maxPasses}).Execute(); err != nil {
						return err
					}
				}
			}
			_, err := tx.DB().Update("trips", dbx.Params{"learnedTo": t.To}, dbx.HashExp{"id": t.ID}).Execute()
			return err
		}); err != nil {
			return 0, err
		}
		app.Store().Remove(speedsKey(t.Company))
	}
	return len(trips), nil
}

// loadSpeeds returns what is known about the speeds of an organization. It stays in memory
// until somebody finishes another trip.
func loadSpeeds(app core.App, company string) (*Speeds, error) {
	key := speedsKey(company)
	if s, ok := app.Store().Get(key).(*Speeds); ok {
		return s, nil
	}
	var rows []speedRow
	if err := app.DB().NewQuery(`SELECT [[driver]], [[model]], [[load]], [[cx]], [[cy]], [[dir]], [[seconds]], [[metres]] FROM {{road_speeds}} WHERE [[company]] = {:c}`).
		Bind(dbx.Params{"c": company}).All(&rows); err != nil {
		return nil, err
	}
	s := &Speeds{cells: map[cellKey][]speedRow{}, total: map[Who][2]float64{}}
	for _, r := range rows {
		k, w := cellKey{r.CX, r.CY}, Who{r.Driver, r.Model, r.Load}
		s.cells[k] = append(s.cells[k], r)
		t := s.total[w]
		s.total[w] = [2]float64{t[0] + r.Seconds, t[1] + r.Metres}
	}
	app.Store().Set(key, s)
	return s, nil
}

// whoDrives describes the current drive of a member, as far as it is known.
func whoDrives(app core.App, company, driver string) Who {
	w := Who{Driver: driver}
	live, err := app.FindRecordsByFilter("live_vehicle_states", "company = {:c} && driver = {:d} && observedAt >= {:t}", "-observedAt", 1, 0,
		dbx.Params{"c": company, "d": driver, "t": time.Now().Add(-freshLive).UTC().Format(types.DefaultDateLayout)})
	if err != nil || len(live) == 0 {
		return w
	}
	var ref protocol.VehicleRef
	_ = live[0].UnmarshalJSONField("vehicleRef", &ref)
	var m protocol.Sample
	_ = live[0].UnmarshalJSONField("metrics", &m)
	w.Model, w.Load = ref.Key, loadOf(m.CargoWeightKg, m.TrailerCargoWeightKg, m.GrossWeightKg)
	return w
}
