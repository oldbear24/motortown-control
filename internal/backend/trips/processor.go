// Package trips stores and serves the trips of an organization.
package trips

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/challenges"
	"github.com/oldbear24/motortown-control/internal/backend/races"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
)

// Processor turns new samples into trips. Its queue is the "dirty" flag in the database,
// so work survives a restart and running it again changes nothing.
type Processor struct {
	app core.App
	// roads remembers up to which sample a session was added to the map. It only saves
	// work: after a restart, the pieces are offered again and ignored by the database.
	roads map[string]int64
	buf   drive.Buffer
	// previous is the last point before a session, see before().
	previous map[string]*drive.Point
	// Completed are jobs that were finished since the last call of ProcessDirty.
	Completed []*core.Record
	// Records are new best times of challenges since then.
	Records []challenges.Record
}

// NewProcessor creates a processor.
func NewProcessor(app core.App) *Processor {
	return &Processor{app: app, roads: map[string]int64{}, previous: map[string]*drive.Point{}}
}

// ProcessDirty handles all sessions with new data and returns their number.
func (p *Processor) ProcessDirty() (int, error) {
	p.Completed, p.Records = nil, nil
	sessions, err := p.app.FindRecordsByFilter("sessions", "dirty = true", "lastReceivedAt", 200, 0)
	if err != nil {
		return 0, err
	}
	for i, s := range sessions {
		if err := p.process(s); err != nil {
			return i, err
		}
	}
	return len(sessions), nil
}

type sampleRow struct {
	Sequence   int64          `db:"sequence"`
	CapturedAt types.DateTime `db:"capturedAt"`
	Data       []byte         `db:"data"`
}

func loadPoints(app core.App, session string, from int64) ([]drive.Point, error) {
	var rows []sampleRow
	err := app.DB().Select("sequence", "capturedAt", "data").From("telemetry_samples").
		Where(dbx.HashExp{"session": session}).AndWhere(dbx.NewExp("[[sequence]] >= {:from}", dbx.Params{"from": from})).
		OrderBy("sequence").All(&rows)
	if err != nil {
		return nil, err
	}
	pts := make([]drive.Point, 0, len(rows))
	for _, r := range rows {
		p, err := drive.Decode(r.Sequence, r.CapturedAt.Time(), r.Data)
		if err != nil {
			return nil, err
		}
		pts = append(pts, p)
	}
	return pts, nil
}

func (p *Processor) process(session *core.Record) error {
	existing, err := p.app.FindRecordsByFilter("trips", "session = {:s}", "tripIndex", 0, 0, dbx.Params{"s": session.Id})
	if err != nil {
		return err
	}
	rebuild := session.GetBool("rebuild")
	var from int64
	base := 0
	if !rebuild {
		// Completed trips are final: continue at the open trip, or after the last one.
		for _, t := range existing {
			if t.GetString("state") == "completed" {
				from, base = int64(t.GetInt("endSequence"))+1, t.GetInt("tripIndex")+1
			} else {
				from = int64(t.GetInt("startSequence"))
			}
		}
	}
	if rebuild {
		p.buf.Drop(session.Id)
	}
	pts, err := p.buf.Points(session.Id, from, func(next int64) ([]drive.Point, error) { return loadPoints(p.app, session.Id, next) })
	if err != nil {
		return err
	}
	open := session.GetDateTime("endedAt").IsZero()
	trips := drive.Compute(pts, open)

	cargo := pts
	if from == 0 {
		if last := p.before(session); last != nil {
			cargo = append([]drive.Point{*last}, pts...)
		}
	}
	handlings := drive.Handlings(cargo, open)
	money := pts
	if from == 0 {
		money = drive.Rejoin(p.before(session), pts)
	}
	ledger := drive.Ledger(money, open)
	laps := drive.Laps(pts, open)
	first := from
	if len(pts) > 0 {
		first = pts[0].Seq
	}

	var excluded []int
	_ = session.UnmarshalJSONField("excludedTrips", &excluded)
	byIndex := map[int]*core.Record{}
	for _, t := range existing {
		byIndex[t.GetInt("tripIndex")] = t
	}
	// A deleted trip is recalculated here under its old number and then skipped, so later
	// trips keep their numbers.
	var pieces []drive.RoadPiece
	drawn := p.roads[session.Id]
	for _, t := range trips {
		path := pts[t.First : t.Last+1]
		for len(path) > 1 && path[1].Seq <= drawn && !rebuild {
			path = path[1:]
		}
		pieces = append(pieces, drive.RoadPieces(path)...)
	}

	var completed []*core.Record
	var records []challenges.Record
	err = p.app.RunInTransaction(func(tx core.App) error {
		if err := saveRoads(tx, session.GetString("company"), pieces); err != nil {
			return err
		}
		current, err := tx.FindRecordById("sessions", session.Id)
		if err != nil { // the organization was deleted
			return err
		}
		for i, t := range trips {
			index := base + i
			if slices.Contains(excluded, index) {
				continue
			}
			// Income or a vehicle may have been entered while this was calculated.
			trip := byIndex[index]
			if trip != nil {
				if trip, err = tx.FindRecordById("trips", trip.Id); err != nil {
					continue // deleted meanwhile
				}
			}
			if err := saveTrip(tx, current, trip, index, t, pts, rebuild); err != nil {
				return err
			}
		}
		if rebuild {
			for index, r := range byIndex {
				if index >= base+len(trips) {
					if err := tx.Delete(r); err != nil {
						return err
					}
				}
			}
		}
		if completed, err = saveHandlings(tx, current, handlings, first); err != nil {
			return err
		}
		if records, err = challenges.Detect(tx, current, pts); err != nil {
			return err
		}
		if err := saveLedger(tx, current, ledger, first); err != nil {
			return err
		}
		if err := races.Save(tx, current, laps); err != nil {
			return err
		}
		// Samples that arrived while calculating leave the session dirty.
		_, err = tx.DB().Update("sessions", dbx.Params{"dirty": false, "rebuild": false},
			dbx.HashExp{"id": session.Id, "sampleCount": session.GetInt("sampleCount"), "endedAt": session.GetString("endedAt")}).Execute()
		return err
	})
	if err != nil {
		return err
	}
	p.Completed = append(p.Completed, completed...)
	p.Records = append(p.Records, records...)
	if !open {
		delete(p.roads, session.Id)
		delete(p.previous, session.Id)
		p.buf.Drop(session.Id)
		return nil
	}
	done := 0
	if n := len(trips); n > 0 {
		p.roads[session.Id] = pts[trips[n-1].Last].Seq
		done = trips[n-1].Last // the last point itself may still become the end of the track
	}
	p.buf.Keep(session.Id, from, pts, done)
	return nil
}

func saveTrip(tx core.App, session, r *core.Record, index int, t drive.Trip, pts []drive.Point, rebuild bool) error {
	if r == nil {
		c, err := tx.FindCachedCollectionByNameOrId("trips")
		if err != nil {
			return err
		}
		r = core.NewRecord(c)
		r.Load(map[string]any{"company": session.GetString("company"), "session": session.Id, "tripIndex": index,
			"driver": session.GetString("driver"), "vehicle": session.GetString("vehicle"), "vehicleRef": session.Get("vehicleRef"),
			"source": session.GetString("source")})
	}
	state := "completed"
	if t.Active {
		state = "active"
	}
	r.Load(map[string]any{
		"state": state, "startSequence": pts[t.First].Seq, "endSequence": pts[t.Last].Seq,
		"startedAt": pts[t.First].At, "endedAt": pts[t.Last].At, "sampleCount": t.Last - t.First + 1,
		"durationS": t.DurationS, "movingS": t.MovingS, "pausedS": t.PausedS, "distanceM": t.DistanceM,
		"distanceMethod": t.DistanceMethod, "odometerDistanceM": t.OdometerM, "maxSpeedKmh": t.MaxSpeedKmh,
		"avgMovingSpeedKmh": t.AvgMovingKmh, "fuelUsedL": t.FuelUsedL, "energyUsedKwh": t.EnergyUsedKwh,
		"balanceChange": t.BalanceChange, "quality": t.Quality, "condition": t.Condition, "stats": t.Stats,
	})
	if err := tx.Save(r); err != nil {
		return err
	}
	if !t.Active {
		if err := saveProblems(tx, r, pts[t.First:t.Last+1]); err != nil {
			return err
		}
	}
	if rebuild {
		if _, err := tx.DB().Delete("trip_breadcrumbs", dbx.HashExp{"trip": r.Id}).Execute(); err != nil {
			return err
		}
	}
	// While a trip grows, the points stored before stay the same.
	var done int64
	if err := tx.DB().Select("COALESCE(MAX([[sequence]]), 0)").From("trip_breadcrumbs").Where(dbx.HashExp{"trip": r.Id}).Row(&done); err != nil {
		return err
	}
	now := types.NowDateTime().String()
	for _, b := range drive.Downsample(pts[t.First:t.Last+1], !t.Active) {
		if b.Seq <= done {
			continue
		}
		if b.Data == nil { // cannot happen while trips only grow, but never store a wrong point
			if err := tx.DB().Select("data").From("telemetry_samples").Where(dbx.HashExp{"session": session.Id, "sequence": b.Seq}).Row(&b.Data); err != nil {
				return err
			}
		}
		metrics, err := b.Metrics()
		if err != nil {
			return err
		}
		var stored *drive.StoredPosition
		if b.Pos != nil {
			stored = &drive.StoredPosition{Position: *b.Pos, Via: b.Via}
		}
		position, err := json.Marshal(stored)
		if err != nil {
			return err
		}
		_, err = tx.DB().NewQuery(`INSERT INTO {{trip_breadcrumbs}}
			([[id]], [[company]], [[trip]], [[sequence]], [[capturedAt]], [[position]], [[metrics]], [[created]], [[updated]])
			VALUES ({:id}, {:company}, {:trip}, {:seq}, {:at}, {:pos}, {:metrics}, {:now}, {:now})
			ON CONFLICT ([[trip]], [[sequence]]) DO NOTHING`).Bind(dbx.Params{
			"id": core.GenerateDefaultRandomId(), "company": session.GetString("company"), "trip": r.Id, "seq": b.Seq,
			"at": b.At.UTC().Format(types.DefaultDateLayout), "pos": string(position), "metrics": string(metrics), "now": now,
		}).Execute()
		if err != nil {
			return err
		}
	}
	return nil
}

// CloseAbandoned ends sessions that stopped sending without an end marker.
func (p *Processor) CloseAbandoned(now time.Time, timeout time.Duration) (int, error) {
	res, err := p.app.DB().NewQuery(`UPDATE {{sessions}} SET [[endedAt]] = [[lastCapturedAt]], [[endReason]] = 'timeout', [[dirty]] = TRUE
		WHERE [[endedAt]] = '' AND [[lastReceivedAt]] != '' AND [[lastReceivedAt]] < {:before}`).
		Bind(dbx.Params{"before": now.Add(-timeout).UTC().Format(types.DefaultDateLayout)}).Execute()
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
