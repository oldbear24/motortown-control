// Package ingest stores telemetry batches and maintains the live state.
package ingest

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/pairing"
	"github.com/oldbear24/motortown-control/internal/backend/push"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/warn"
)

const (
	// Offsets below this are network latency, not a wrong clock.
	minClockOffset = 2 * time.Second
	futureLimit    = 30 * time.Second
	movingKmh      = 2.0
	liveNow        = 2 * time.Minute  // older drives come from the storage of the app
	driveAgain     = 45 * time.Minute // a shorter break is the same evening
)

// Service holds the feature's dependencies.
type Service struct {
	cfg    kit.Config
	agents *pairing.Service
	push   *push.Service
}

// Register installs the routes.
func Register(se *core.ServeEvent, cfg kit.Config, agents *pairing.Service, notify *push.Service) *Service {
	s := &Service{cfg: cfg, agents: agents, push: notify}
	se.Router.Group(kit.Prefix).POST("/agents/telemetry", kit.Handle(s.telemetry)).BindFunc(kit.NoActivityLog())
	return s
}

func (s *Service) telemetry(e *core.RequestEvent) error {
	agent, err := s.agents.Authenticate(e)
	if err != nil {
		return err
	}
	var b protocol.Batch
	if err := kit.Decode(e, protocol.MaxBatchBytes, &b); err != nil {
		return err
	}
	ack, err := s.Ingest(e.App, agent, &b, time.Now().UTC())
	if err != nil {
		return err
	}
	return e.JSON(http.StatusOK, ack)
}

type row struct {
	sample protocol.Sample
	at     time.Time // capture time on the server's clock
}

// Ingest stores a batch in one transaction. It is idempotent: a sample is identified by
// agent, agent session and sequence. Success means that the batch is durable.
func (s *Service) Ingest(app core.App, a *pairing.Agent, b *protocol.Batch, now time.Time) (*protocol.BatchAck, error) {
	if err := b.ValidateEnvelope(); err != nil {
		return nil, kit.Fail(http.StatusBadRequest, "invalid_batch", err.Error())
	}
	demo := a.Company.GetBool("isDemo")
	for i := range b.Samples {
		if (b.Samples[i].Source == protocol.SourceSynthetic) != demo {
			return nil, kit.Fail(http.StatusUnprocessableEntity, "source_not_allowed",
				"Simulated data belongs in a demo organization, and real data in a normal one.")
		}
	}
	withhold := !a.Membership.GetBool("shareLocation")
	ack := &protocol.BatchAck{BatchID: b.BatchID, ServerTime: now, PositionWithheld: withhold}

	started := false
	err := app.RunInTransaction(func(tx core.App) error {
		session, err := tx.FindFirstRecordByFilter("sessions", "agent = {:a} && agentSessionId = {:s}",
			dbx.Params{"a": a.Record.Id, "s": b.AgentSessionID})
		if err != nil {
			session = nil
		}
		// The offset is fixed for a session, so time differences inside it stay exact.
		offset := now.Sub(b.SentAt)
		if offset.Abs() < minClockOffset {
			offset = 0
		}
		if session != nil {
			if int64(session.GetInt("ordinal")) != b.SessionOrdinal {
				return kit.Fail(http.StatusBadRequest, "invalid_batch", "sessionOrdinal changed within a session")
			}
			offset = time.Duration(session.GetInt("clockOffsetMs")) * time.Millisecond
		}
		rows := s.accept(b, offset, now, withhold, ack)
		if session != nil && session.GetBool("samplesPurged") {
			ack.Rejected, rows = ack.Rejected+len(rows), nil
		}
		if len(rows) == 0 && (session == nil || !b.SessionEnded) {
			return nil // nothing usable; the acknowledgement tells the agent not to retry
		}
		if session == nil {
			started = now.Sub(rows[len(rows)-1].at) < liveNow && !drove(tx, a, now)
			if session, err = s.startSession(tx, a, b, rows, offset); err != nil {
				return err
			}
		}
		last := int64(session.GetInt("lastSequence"))
		inserted, lowest, err := insertSamples(tx, a, session.Id, rows, now)
		if err != nil {
			return err
		}
		ack.Accepted, ack.Duplicates = inserted, len(rows)-inserted
		ack.HighestSequence = last
		if n := len(rows); n > 0 {
			ack.HighestSequence = max(last, rows[n-1].sample.Sequence)
		}
		if err := updateSession(tx, session, b, rows, inserted, inserted > 0 && lowest <= last, ack.HighestSequence, now); err != nil {
			return err
		}
		return updateLive(tx, a, session, b, rows, now, withhold)
	})
	if err != nil {
		return nil, err
	}
	if started {
		s.greet(app, a, b.Samples[0].VehicleRef)
	}
	return ack, nil
}

// drove reports whether the driver was already driving a short time ago.
func drove(tx core.App, a *pairing.Agent, now time.Time) bool {
	_, err := tx.FindFirstRecordByFilter("sessions", "company = {:c} && driver = {:u} && lastCapturedAt >= {:t}",
		dbx.Params{"c": a.Company.Id, "u": a.Record.GetString("registeredBy"), "t": dateTime(now.Add(-driveAgain))})
	return err == nil
}

// greet tells the other members that somebody starts to drive.
func (s *Service) greet(app core.App, a *pairing.Agent, ref *protocol.VehicleRef) {
	driver := a.Record.GetString("registeredBy")
	u, err := app.FindRecordById("users", driver)
	if err != nil {
		return
	}
	m := push.Message{Kind: push.Friends, Title: u.GetString("name") + " started driving", Path: "/map", Tag: "driving-" + driver}
	if ref != nil {
		m.Body = ref.Name
	}
	s.push.Members(a.Company.Id, driver, m)
}

// accept validates the samples and orders them by sequence. The Windows app also works
// without a connection, so drives may arrive long after they took place. The limit is the
// time for which tracks are kept.
func (s *Service) accept(b *protocol.Batch, offset time.Duration, now time.Time, withhold bool, ack *protocol.BatchAck) []row {
	rows := make([]row, 0, len(b.Samples))
	for _, sample := range b.Samples {
		at := sample.CapturedAt.UTC().Add(offset)
		if sample.Validate() != nil || at.After(now.Add(futureLimit)) || at.Before(now.Add(-s.cfg.TrackRetention)) {
			ack.Rejected++
			continue
		}
		if at.After(now) {
			at = now
		}
		if withhold {
			// Turning and speed together would still draw the shape of the path.
			sample.Position, sample.HeadingDeg, sample.Motion = nil, nil, nil
		}
		rows = append(rows, row{sample, at})
	}
	slices.SortStableFunc(rows, func(x, y row) int { return cmp.Compare(x.sample.Sequence, y.sample.Sequence) })
	return rows
}

func (s *Service) startSession(tx core.App, a *pairing.Agent, b *protocol.Batch, rows []row, offset time.Duration) (*core.Record, error) {
	c, err := tx.FindCachedCollectionByNameOrId("sessions")
	if err != nil {
		return nil, err
	}
	first := rows[0]
	r := core.NewRecord(c)
	r.Load(map[string]any{
		"company": a.Company.Id, "agent": a.Record.Id, "driver": a.Record.GetString("registeredBy"),
		"agentSessionId": b.AgentSessionID, "ordinal": b.SessionOrdinal, "source": first.sample.Source,
		"startedAt": first.at, "clockOffsetMs": offset.Milliseconds(), "vehicleRef": first.sample.VehicleRef,
	})
	if v := first.sample.ProtocolVersion; v != nil {
		r.Set("protocolVersion", *v)
	}
	if v := rememberedVehicle(tx, a.Company.Id, a.Record.GetString("registeredBy"), first.sample.Source, first.sample.VehicleRef); v != "" {
		r.Set("vehicle", v)
		r.Set("vehicleLink", "remembered")
	}
	return r, tx.Save(r)
}

// rememberedVehicle applies a link that the driver asked to keep, for the model and the
// number of the vehicle. A number is only valid for one owner, so it never applies to other
// drivers, and an unknown number stays unknown even if the model is known.
func rememberedVehicle(tx core.App, company, driver, source string, ref *protocol.VehicleRef) string {
	if ref == nil || ref.Key == "" {
		return ""
	}
	link, err := tx.FindFirstRecordByFilter("vehicle_links", "company = {:c} && user = {:u} && gameVehicleKey = {:k} && gameVehicleId = {:n}",
		dbx.Params{"c": company, "u": driver, "k": ref.Key, "n": ref.Number()})
	if err == nil {
		return link.GetString("vehicle")
	}
	if source == protocol.SourceSynthetic { // the demo has one vehicle of each model
		if v, err := tx.FindFirstRecordByFilter("vehicles", "company = {:c} && gameVehicleKey = {:k}", dbx.Params{"c": company, "k": ref.Key}); err == nil {
			return v.Id
		}
	}
	return ""
}

func dateTime(t time.Time) string { return t.UTC().Format(types.DefaultDateLayout) }

// insertSamples returns the number of new rows and the lowest new sequence. Raw SQL is
// used because these rows need neither hooks nor realtime events.
func insertSamples(tx core.App, a *pairing.Agent, session string, rows []row, now time.Time) (inserted int, lowest int64, err error) {
	for _, r := range rows {
		data, err := json.Marshal(r.sample)
		if err != nil {
			return 0, 0, err
		}
		res, err := tx.DB().NewQuery(`INSERT INTO {{telemetry_samples}}
			([[id]], [[company]], [[agent]], [[session]], [[sequence]], [[capturedAt]], [[receivedAt]], [[data]], [[created]], [[updated]])
			VALUES ({:id}, {:company}, {:agent}, {:session}, {:seq}, {:at}, {:now}, {:data}, {:now}, {:now})
			ON CONFLICT ([[session]], [[sequence]]) DO NOTHING`).Bind(dbx.Params{
			"id": core.GenerateDefaultRandomId(), "company": a.Company.Id, "agent": a.Record.Id, "session": session,
			"seq": r.sample.Sequence, "at": dateTime(r.at), "now": dateTime(now), "data": string(data),
		}).Execute()
		if err != nil {
			return 0, 0, err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			if inserted == 0 {
				lowest = r.sample.Sequence
			}
			inserted++
		}
	}
	return inserted, lowest, nil
}

// updateSession changes only bookkeeping columns. The direct update avoids a realtime
// event per second for a record that nobody needs to watch.
func updateSession(tx core.App, session *core.Record, b *protocol.Batch, rows []row, inserted int, outOfOrder bool, highest int64, now time.Time) error {
	set := dbx.Params{}
	if inserted > 0 {
		set["dirty"] = true
		set["sampleCount"] = session.GetInt("sampleCount") + inserted
		set["lastReceivedAt"] = dateTime(now)
		set["lastSequence"] = highest
		if last := rows[len(rows)-1].at; last.After(session.GetDateTime("lastCapturedAt").Time()) {
			set["lastCapturedAt"] = dateTime(last)
		}
		if first := rows[0].at; first.Before(session.GetDateTime("startedAt").Time()) {
			set["startedAt"] = dateTime(first)
		}
		if outOfOrder {
			set["rebuild"] = true
		}
		if session.GetString("endReason") == "timeout" { // the agent came back
			set["endedAt"], set["endReason"] = "", ""
			set["rebuild"] = true // the timeout closed a trip that is still going on
		}
	}
	if b.SessionEnded {
		ended := session.GetDateTime("lastCapturedAt").Time()
		if len(rows) > 0 && rows[len(rows)-1].at.After(ended) {
			ended = rows[len(rows)-1].at
		}
		set["endedAt"], set["endReason"], set["dirty"] = dateTime(ended), "agent", true
	}
	if len(set) == 0 {
		return nil
	}
	_, err := tx.DB().Update("sessions", set, dbx.HashExp{"id": session.Id}).Execute()
	return err
}

// updateLive replaces the agent's live record only with a newer observation, ordered by
// session ordinal and sequence. Wall clocks are never compared.
func updateLive(tx core.App, a *pairing.Agent, session *core.Record, b *protocol.Batch, rows []row, now time.Time, withhold bool) error {
	live, err := tx.FindFirstRecordByData("live_vehicle_states", "agent", a.Record.Id)
	if err != nil {
		c, err := tx.FindCachedCollectionByNameOrId("live_vehicle_states")
		if err != nil {
			return err
		}
		live = core.NewRecord(c)
		live.Set("company", a.Company.Id)
		live.Set("agent", a.Record.Id)
	}
	ordinal, sequence := int64(live.GetInt("ordinal")), int64(live.GetInt("sequence"))
	if b.SessionOrdinal < ordinal {
		return nil
	}
	changed := false
	if n := len(rows); n > 0 && (b.SessionOrdinal > ordinal || rows[n-1].sample.Sequence > sequence) {
		r := rows[n-1]
		metrics := r.sample
		metrics.Position, metrics.VehicleRef = nil, nil
		live.Load(map[string]any{
			"session": session.Id, "driver": a.Record.GetString("registeredBy"), "vehicle": session.GetString("vehicle"),
			"source": r.sample.Source, "vehicleRef": r.sample.VehicleRef, "metrics": metrics, "position": r.sample.Position,
			"positionWithheld": withhold, "status": liveStatus(&r.sample), "ordinal": b.SessionOrdinal,
			"sequence": r.sample.Sequence, "observedAt": r.at, "receivedAt": now,
		})
		rangeM := fuelRange(tx, session.Id, &r.sample)
		live.Set("rangeM", rangeM)
		live.Set("warnings", warn.Check(&r.sample, rangeM))
		changed = true
	}
	if b.SessionEnded && live.GetString("session") == session.Id && live.GetString("status") != "ended" {
		live.Set("status", "ended")
		changed = true
	}
	if !changed {
		return nil
	}
	return tx.Save(live)
}

// fuelRange uses the consumption of the current trip, which is calculated every few seconds.
func fuelRange(tx core.App, session string, s *protocol.Sample) *float64 {
	if s.FuelL == nil && s.EnergyKwh == nil {
		return nil
	}
	var t struct {
		Distance sql.NullString `db:"distanceM"`
		Fuel     sql.NullString `db:"fuelUsedL"`
		Energy   sql.NullString `db:"energyUsedKwh"`
	}
	if err := tx.DB().Select("distanceM", "fuelUsedL", "energyUsedKwh").From("trips").Where(dbx.HashExp{"session": session, "state": "active"}).One(&t); err != nil {
		return nil
	}
	number := func(v sql.NullString) *float64 {
		var f *float64
		_ = json.Unmarshal([]byte(v.String), &f)
		return f
	}
	return warn.Range(s, number(t.Fuel), number(t.Energy), number(t.Distance))
}

func liveStatus(s *protocol.Sample) string {
	switch {
	case s.Paused != nil && *s.Paused:
		return "paused"
	case s.SpeedKmh != nil && *s.SpeedKmh >= movingKmh:
		return "driving"
	default:
		return "stopped"
	}
}
