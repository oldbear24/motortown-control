// Package jobs runs the periodic work: trips, alerts, retention and metrics.
package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/types"

	"github.com/oldbear24/motortown-control/internal/backend/integrations"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	tripInterval  = 15 * time.Second
	purgeInterval = 10 * time.Minute
	purgeBatch    = 5_000
	cooldown      = 30 * time.Minute
	lowFuelPct    = 15.0
	keepNotices   = 30 * 24 * time.Hour
	keepAudit     = 365 * 24 * time.Hour
)

// Stats is the operational state shown to superusers.
type Stats struct {
	LastRollup      time.Time     `json:"lastRollup"`
	LastRollupTook  time.Duration `json:"lastRollupTookNs"`
	LastPurge       time.Time     `json:"lastPurge"`
	PurgedSamples   int64         `json:"purgedSamples"`
	PurgedTrackRows int64         `json:"purgedTrackRows"`
	Failures        int64         `json:"failures"`
	LastError       string        `json:"lastError"`
}

// Runner owns the background goroutines.
type Runner struct {
	app     core.App
	cfg     kit.Config
	trips   *trips.Processor
	discord *integrations.Discord

	mu    sync.Mutex
	stats Stats

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a runner.
func New(app core.App, cfg kit.Config, discord *integrations.Discord) *Runner {
	return &Runner{app: app, cfg: cfg, trips: trips.NewProcessor(app), discord: discord}
}

// Stats returns a copy of the counters.
func (r *Runner) Stats() Stats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stats
}

func (r *Runner) record(f func(*Stats)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f(&r.stats)
}

func (r *Runner) report(job string, err error) {
	if err == nil {
		return
	}
	r.app.Logger().Error("background job failed", "job", job, "error", err.Error())
	r.record(func(s *Stats) { s.Failures++; s.LastError = job + ": " + err.Error() })
}

// Start launches the loops.
func (r *Runner) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	loop := func(every time.Duration, f func(context.Context)) {
		r.wg.Go(func() {
			t := time.NewTicker(every)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					f(ctx)
				}
			}
		})
	}
	loop(tripInterval, func(ctx context.Context) {
		r.Rollup(time.Now().UTC())
		r.report("alerts", r.Alerts(ctx, time.Now().UTC()))
	})
	loop(purgeInterval, func(context.Context) { r.report("purge", r.Purge(time.Now().UTC())) })
}

// Stop waits until the running job is finished.
func (r *Runner) Stop() {
	if r.cancel != nil {
		r.cancel()
		r.wg.Wait()
		r.cancel = nil
	}
}

// Rollup closes abandoned sessions and recalculates trips.
func (r *Runner) Rollup(now time.Time) {
	start := time.Now()
	_, err := r.trips.CloseAbandoned(now, r.cfg.SessionTimeout)
	r.report("sessions", err)
	_, err = r.trips.ProcessDirty()
	r.report("trips", err)
	r.record(func(s *Stats) { s.LastRollup, s.LastRollupTook = now, time.Since(start) })
}

// Purge applies the retention periods in small batches, so that ingest is never blocked
// for long. Samples of a session go only after its trips have been calculated. Their age
// counts from the upload: a drive that arrives late, maybe in parts, needs its samples.
func (r *Runner) Purge(now time.Time) error {
	cut := func(d time.Duration) string { return now.Add(-d).UTC().Format(types.DefaultDateLayout) }
	samples, err := r.deleteBatches(`DELETE FROM {{telemetry_samples}} WHERE [[id]] IN (
		SELECT t.[[id]] FROM {{sessions}} s JOIN {{telemetry_samples}} t ON t.[[session]] = s.[[id]]
		WHERE s.[[endedAt]] != '' AND s.[[dirty]] = FALSE AND s.[[samplesPurged]] = FALSE AND s.[[lastReceivedAt]] < {:before}
		LIMIT {:batch})`, cut(r.cfg.SampleRetention))
	if err != nil {
		return err
	}
	_, err = r.app.DB().NewQuery(`UPDATE {{sessions}} SET [[samplesPurged]] = TRUE WHERE [[endedAt]] != '' AND [[dirty]] = FALSE
		AND [[samplesPurged]] = FALSE AND [[lastReceivedAt]] < {:before}`).Bind(dbx.Params{"before": cut(r.cfg.SampleRetention)}).Execute()
	if err != nil {
		return err
	}
	tracks, err := r.deleteBatches(`DELETE FROM {{trip_breadcrumbs}} WHERE [[id]] IN (
		SELECT [[id]] FROM {{trip_breadcrumbs}} WHERE [[capturedAt]] < {:before} LIMIT {:batch})`, cut(r.cfg.TrackRetention))
	if err != nil {
		return err
	}
	for table, before := range map[string]string{"notifications": cut(keepNotices), "audit_events": cut(keepAudit)} {
		if _, err := r.deleteBatches(`DELETE FROM {{`+table+`}} WHERE [[id]] IN (
			SELECT [[id]] FROM {{`+table+`}} WHERE [[created]] < {:before} LIMIT {:batch})`, before); err != nil {
			return err
		}
	}
	if _, err := r.deleteBatches(`DELETE FROM {{pairing_codes}} WHERE [[id]] IN (
		SELECT [[id]] FROM {{pairing_codes}} WHERE [[expiresAt]] < {:before} LIMIT {:batch})`, cut(24*time.Hour)); err != nil {
		return err
	}
	r.record(func(s *Stats) { s.LastPurge = now; s.PurgedSamples += samples; s.PurgedTrackRows += tracks })
	return nil
}

func (r *Runner) deleteBatches(query, before string) (total int64, err error) {
	for {
		res, err := r.app.DB().NewQuery(query).Bind(dbx.Params{"before": before, "batch": purgeBatch}).Execute()
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
		if n < purgeBatch {
			return total, nil
		}
		time.Sleep(50 * time.Millisecond) // let waiting writers through
	}
}

// Alerts creates notifications for conditions that a driver can act on.
func (r *Runner) Alerts(ctx context.Context, now time.Time) error {
	recent := now.Add(-10 * time.Minute).UTC().Format(types.DefaultDateLayout)
	live, err := r.app.FindRecordsByFilter("live_vehicle_states", "receivedAt >= {:t}", "", 500, 0, dbx.Params{"t": recent})
	if err != nil {
		return err
	}
	for _, l := range live {
		agent, err := r.app.FindRecordById("agents", l.GetString("agent"))
		if err != nil {
			continue
		}
		var s protocol.Sample
		_ = l.UnmarshalJSONField("metrics", &s)
		fresh := now.Sub(l.GetDateTime("observedAt").Time()) < r.cfg.LostAfter
		if fresh && s.FuelPercent != nil && *s.FuelPercent < lowFuelPct {
			if err := r.notify(ctx, l, "low_fuel", "warning", fmt.Sprintf("Fuel is at %.0f %%.", *s.FuelPercent), now); err != nil {
				return err
			}
		}
		seen := agent.GetDateTime("lastSeen").Time()
		if l.GetString("status") == "driving" && !seen.IsZero() && now.Sub(seen) > r.cfg.AgentOfflineAfter {
			if err := r.notify(ctx, l, "agent_offline", "warning",
				fmt.Sprintf("Agent %q went offline during a drive. It keeps recording and catches up when it reconnects.", agent.GetString("name")), now); err != nil {
				return err
			}
		}
		var health struct {
			DroppedSamples int64 `json:"droppedSamples"`
		}
		_ = json.Unmarshal([]byte(agent.GetString("health")), &health)
		if health.DroppedSamples > 0 {
			if err := r.notify(ctx, l, "samples_dropped", "info",
				fmt.Sprintf("Agent %q dropped %d samples because its offline queue was full.", agent.GetString("name"), health.DroppedSamples), now); err != nil {
				return err
			}
		}
	}
	return nil
}

// notify stores one notification per type, agent and cooldown period.
func (r *Runner) notify(ctx context.Context, live *core.Record, kind, severity, message string, now time.Time) error {
	recipient, company := live.GetString("driver"), live.GetString("company")
	if _, err := kit.Membership(r.app, company, recipient); err != nil {
		return nil // the driver left
	}
	key := kind + ":" + live.GetString("agent")
	_, err := r.app.FindFirstRecordByFilter("notifications", "recipient = {:r} && dedupKey = {:k} && created >= {:t}",
		dbx.Params{"r": recipient, "k": key, "t": now.Add(-cooldown).UTC().Format(types.DefaultDateLayout)})
	if err == nil {
		return nil
	}
	c, err := r.app.FindCachedCollectionByNameOrId("notifications")
	if err != nil {
		return err
	}
	n := core.NewRecord(c)
	n.Load(map[string]any{"company": company, "recipient": recipient, "type": kind, "dedupKey": key, "severity": severity,
		"message": message, "sourceType": "agents", "sourceId": live.GetString("agent")})
	if err := r.app.Save(n); err != nil {
		return err
	}
	name := "A driver"
	if u, err := r.app.FindRecordById("users", recipient); err == nil {
		name = u.GetString("name")
	}
	if err := r.discord.Send(ctx, r.app, company, name+": "+message); err != nil {
		r.report("discord", err) // the notification itself was stored
	}
	return nil
}
