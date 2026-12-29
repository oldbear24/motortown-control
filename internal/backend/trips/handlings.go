package trips

import (
	"errors"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/orders"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
)

// before returns the last point of the driver's previous session in the same vehicle. The
// driver may have left the vehicle to load it by hand, which ends a session.
func (p *Processor) before(session *core.Record) *drive.Point {
	if pt, ok := p.previous[session.Id]; ok {
		return pt
	}
	var pt *drive.Point
	var row sampleRow
	err := p.app.DB().NewQuery(`SELECT t.[[sequence]], t.[[capturedAt]], t.[[data]] FROM {{sessions}} s JOIN {{telemetry_samples}} t ON t.[[session]] = s.[[id]] AND t.[[sequence]] = s.[[lastSequence]]
		WHERE s.[[agent]] = {:a} AND s.[[ordinal]] < {:o} AND s.[[vehicleRef]] = {:v} ORDER BY s.[[ordinal]] DESC LIMIT 1`).
		Bind(dbx.Params{"a": session.GetString("agent"), "o": session.GetInt("ordinal"), "v": session.GetString("vehicleRef")}).One(&row)
	if err == nil {
		if x, err := drive.Decode(0, row.CapturedAt.Time(), row.Data); err == nil {
			x.Data = nil
			pt = &x
		}
	}
	p.previous[session.Id] = pt
	return pt
}

// source remembers with a delivery where its cargo came from: from the last loading of the
// driver.
func source(tx core.App, r *core.Record) error {
	if r.GetFloat("kg") >= 0 || !r.GetDateTime("loadedAt").IsZero() {
		return nil
	}
	loads, err := tx.FindRecordsByFilter("handlings", "company = {:c} && driver = {:u} && kg > 0 && at < {:t}", "-at", 1, 0,
		dbx.Params{"c": r.GetString("company"), "u": r.GetString("driver"), "t": r.GetDateTime("at").Time().Format(types.DefaultDateLayout)})
	if err != nil || len(loads) == 0 {
		return err
	}
	r.Load(map[string]any{"loadedAt": loads[0].GetDateTime("at"), "fromId": loads[0].GetString("siteId"), "fromName": loads[0].GetString("siteName")})
	return nil
}

// saveHandlings stores loading and unloading and completes jobs with it.
func saveHandlings(tx core.App, session *core.Record, list []drive.Handling, first int64) (done []*core.Record, err error) {
	stored, err := tx.FindRecordsByFilter("handlings", "session = {:s}", "sequence", 0, 0, dbx.Params{"s": session.Id})
	if err != nil {
		return nil, err
	}
	known := map[int64]*core.Record{}
	for _, r := range stored {
		known[int64(r.GetInt("sequence"))] = r
	}
	finish := func(r *core.Record) error {
		if !r.GetBool("open") {
			if err := source(tx, r); err != nil {
				return err
			}
		}
		if err := tx.Save(r); err != nil {
			return err
		}
		if r.GetBool("open") || r.GetString("order") != "" {
			return nil
		}
		o, err := orders.Apply(tx, r)
		if o != nil {
			done = append(done, o)
		}
		return err
	}
	c, err := tx.FindCachedCollectionByNameOrId("handlings")
	if err != nil {
		return nil, err
	}
	for _, h := range list {
		r := known[h.Seq]
		if r != nil && !r.GetBool("open") {
			if h.Kg < 0 && h.Paid != nil && r.GetString("paid") == "null" { // from before version 0.5.0
				r.Set("paid", h.Paid)
				if err := errors.Join(source(tx, r), tx.Save(r)); err != nil {
					return done, err
				}
			}
			continue // final
		}
		if r == nil {
			id, name := orders.Nearest(tx, session.GetString("company"), h.Pos)
			r = core.NewRecord(c)
			r.Load(map[string]any{"company": session.GetString("company"), "session": session.Id, "driver": session.GetString("driver"), "sequence": h.Seq,
				"at": h.At, "position": h.Pos, "siteId": id, "siteName": name})
		}
		r.Load(map[string]any{"kg": h.Kg, "open": h.Open, "paid": h.Paid, "vehicle": session.GetString("vehicle")})
		if err := finish(r); err != nil {
			return done, err
		}
	}
	// A trip started before the vehicle was far enough away.
	for seq, r := range known {
		if r.GetBool("open") && seq < first {
			r.Set("open", false)
			if err := finish(r); err != nil {
				return done, err
			}
		}
	}
	return done, nil
}
