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

	"github.com/oldbear24/motortown-control/internal/backend/cb"
	"github.com/oldbear24/motortown-control/internal/backend/challenges"
	"github.com/oldbear24/motortown-control/internal/backend/goals"
	"github.com/oldbear24/motortown-control/internal/backend/integrations"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/push"
	"github.com/oldbear24/motortown-control/internal/backend/routing"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/warn"
)

const (
	tripInterval   = 15 * time.Second
	purgeInterval  = 10 * time.Minute
	weeklyInterval = 5 * time.Minute
	purgeBatch     = 5_000
	cooldown       = 30 * time.Minute
	wearCooldown   = 12 * time.Hour
	goalInterval   = time.Minute
	keepProblems   = 90 * 24 * time.Hour
	keepNotices    = 30 * 24 * time.Hour
	keepAudit      = 365 * 24 * time.Hour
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
	// Push sends notifications to phones.
	Push *push.Service

	mu    sync.Mutex
	stats Stats
	// goalsAt is up to when goals and badges have been checked. Only Goals uses it.
	goalsAt time.Time

	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New creates a runner.
func New(app core.App, cfg kit.Config, discord *integrations.Discord, notify *push.Service) *Runner {
	return &Runner{app: app, cfg: cfg, trips: trips.NewProcessor(app), discord: discord, Push: notify}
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
	loop(weeklyInterval, func(ctx context.Context) { r.report("weekly summary", r.Weekly(ctx, time.Now().UTC())) })
	loop(goalInterval, func(ctx context.Context) { r.report("goals", r.Goals(ctx, time.Now().UTC())) })
	r.Push.Start(ctx)
	loop(purgeInterval, func(context.Context) { r.report("purge", r.Purge(time.Now().UTC())) })
}

// Stop waits until the running job is finished.
func (r *Runner) Stop() {
	if r.cancel != nil {
		r.cancel()
		r.wg.Wait()
		r.Push.Wait()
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
	_, err = routing.Learn(r.app)
	r.report("road speeds", err)
	for _, o := range r.trips.Completed {
		r.report("jobs", r.completed(o))
	}
	for _, x := range r.trips.Records {
		r.report("challenges", r.beaten(x))
	}
	r.record(func(s *Stats) { s.LastRollup, s.LastRollupTook = now, time.Since(start) })
}

// Goals tells everybody about a goal that was reached, and members about new badges. Only
// organizations that have driven since the last call are checked.
func (r *Runner) Goals(ctx context.Context, now time.Time) error {
	active, err := goals.Active(r.app, r.goalsAt)
	if err != nil {
		return err
	}
	for _, company := range active {
		reached, err := goals.Check(r.app, company, now)
		if err != nil {
			return err
		}
		for _, x := range reached {
			members, err := r.app.FindAllRecords("memberships", dbx.HashExp{"company": company})
			if err != nil {
				return err
			}
			for _, m := range members {
				if err := r.store(company, m.GetString("user"), "goal_reached", "goal:"+x.ID, "info", x.Message, "goals", x.ID); err != nil {
					return err
				}
			}
			r.report("discord", r.discord.Send(ctx, r.app, company, integrations.Plain(x.Message)))
		}
		earned, err := goals.Award(r.app, company, now)
		if err != nil {
			return err
		}
		for _, x := range earned {
			if err := r.store(company, x.User, "badge_earned", "badge:"+x.User, "info", "New badge: "+x.Message+".", "badges", x.ID); err != nil {
				return err
			}
			r.report("discord", r.discord.Send(ctx, r.app, company, integrations.Plain(r.name(x.User)+" earned a badge: "+x.Message+".")))
		}
	}
	r.goalsAt = now
	return nil
}

// completed tells the person who planned a job, and Discord, that it is done.
func (r *Runner) completed(o *core.Record) error {
	company, driver := o.GetString("company"), o.GetString("assignee")
	message := fmt.Sprintf("%s delivered %.1f t of %s from %s to %s.", r.name(driver), o.GetFloat("deliveredKg")/1000, o.GetString("cargoName"), o.GetString("fromName"), o.GetString("toName"))
	if planner := o.GetString("createdBy"); planner != "" && planner != driver {
		if _, err := kit.Membership(r.app, company, planner); err == nil {
			if err := r.store(company, planner, "job_done", "job:"+o.Id, "info", message, "orders", o.Id); err != nil {
				return err
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return r.discord.Send(ctx, r.app, company, integrations.Plain(message))
}

// beaten tells the previous holder of a best time, and Discord, about a new one.
func (r *Runner) beaten(x challenges.Record) error {
	if x.Previous == "" || x.Previous == x.Driver {
		return nil // the first time, or an own one, is no news for others
	}
	name := r.name(x.Driver)
	if _, err := kit.Membership(r.app, x.Company, x.Previous); err == nil {
		message := fmt.Sprintf("%s beat your time on %s: %s instead of %s.", name, x.Name, clock(x.Seconds), clock(x.PreviousSeconds))
		if err := r.store(x.Company, x.Previous, "record_beaten", "challenge:"+x.Challenge, "info", message, "challenges", x.Challenge); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return r.discord.Send(ctx, r.app, x.Company, integrations.Plain(fmt.Sprintf("New best time on %s: %s in %s.", x.Name, name, clock(x.Seconds))))
}

// clock writes seconds as minutes and seconds.
func clock(s float64) string {
	t := time.Duration(s*100+0.5) * 10 * time.Millisecond
	return fmt.Sprintf("%d:%02d.%02d", int(t.Minutes()), int(t.Seconds())%60, t.Milliseconds()/10%100)
}

// Weekly posts the summary of the last week to Discord, on Monday morning in the time zone
// of the organization, or later if the server was off.
func (r *Runner) Weekly(ctx context.Context, now time.Time) error {
	configs, err := r.app.FindRecordsByFilter("integration_configs", "type = 'discord' && enabled = true && weekly = true", "", 0, 0)
	if err != nil {
		return err
	}
	for _, c := range configs {
		company, err := r.app.FindRecordById("companies", c.GetString("company"))
		if err != nil {
			continue
		}
		zone, err := time.LoadLocation(company.GetString("timezone"))
		if err != nil {
			zone = time.UTC
		}
		local := now.In(zone)
		week := integrations.Week(local)
		if c.GetString("lastWeekly") == week || (local.Weekday() == time.Monday && local.Hour() < 8) {
			continue
		}
		// First remembered, then sent: a summary that is lost is better than one that repeats.
		c.Set("lastWeekly", week)
		if err := r.app.Save(c); err != nil {
			return err
		}
		monday := time.Date(local.Year(), local.Month(), local.Day()-(int(local.Weekday())+6)%7, 0, 0, 0, 0, zone)
		text, err := trips.Summary(r.app, company, monday.AddDate(0, 0, -7), monday)
		if err != nil {
			return err
		}
		if text == "" {
			continue // nobody drove
		}
		if err := r.discord.Send(ctx, r.app, company.Id, text); err != nil {
			r.report("discord", err)
		}
	}
	return nil
}

func (r *Runner) name(user string) string {
	if u, err := r.app.FindRecordById("users", user); err == nil {
		return u.GetString("name")
	}
	return "A driver"
}

// store saves a notification. It also goes to the phone of the recipient, see backend.go.
func (r *Runner) store(company, recipient, kind, key, severity, message, sourceType, sourceID string) error {
	c, err := r.app.FindCachedCollectionByNameOrId("notifications")
	if err != nil {
		return err
	}
	n := core.NewRecord(c)
	n.Load(map[string]any{"company": company, "recipient": recipient, "type": kind, "dedupKey": key, "severity": severity,
		"message": message, "sourceType": sourceType, "sourceId": sourceID})
	return r.app.Save(n)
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
	for table, before := range map[string]string{"notifications": cut(keepNotices), "audit_events": cut(keepAudit), "cb_messages": cut(cb.Keep)} {
		if _, err := r.deleteBatches(`DELETE FROM {{`+table+`}} WHERE [[id]] IN (
			SELECT [[id]] FROM {{`+table+`}} WHERE [[created]] < {:before} LIMIT {:batch})`, before); err != nil {
			return err
		}
	}
	if _, err := r.deleteBatches(`DELETE FROM {{road_problems}} WHERE [[id]] IN (
		SELECT [[id]] FROM {{road_problems}} WHERE [[at]] < {:before} LIMIT {:batch})`, cut(keepProblems)); err != nil {
		return err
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
		if fresh {
			var rangeM *float64
			_ = l.UnmarshalJSONField("rangeM", &rangeM)
			for _, w := range warn.Check(&s, rangeM) {
				pause := cooldown
				if w.Kind == warn.TireWorn || w.Kind == warn.TireCritical || w.Kind == warn.EngineDamage {
					pause = wearCooldown // it stays true until the next repair
				}
				if err := r.notify(ctx, l, w.Kind, w.Severity, w.Message, pause, now); err != nil {
					return err
				}
			}
		}
		seen := agent.GetDateTime("lastSeen").Time()
		if l.GetString("status") == "driving" && !seen.IsZero() && now.Sub(seen) > r.cfg.AgentOfflineAfter {
			if err := r.notify(ctx, l, "agent_offline", "warning",
				fmt.Sprintf("Agent %q went offline during a drive. It keeps recording and catches up when it reconnects.", agent.GetString("name")), cooldown, now); err != nil {
				return err
			}
		}
		var health struct {
			DroppedSamples int64 `json:"droppedSamples"`
		}
		_ = json.Unmarshal([]byte(agent.GetString("health")), &health)
		if health.DroppedSamples > 0 {
			if err := r.notify(ctx, l, "samples_dropped", "info",
				fmt.Sprintf("Agent %q dropped %d samples because its offline queue was full.", agent.GetString("name"), health.DroppedSamples), cooldown, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// notify stores one notification per type, agent and cooldown period.
func (r *Runner) notify(ctx context.Context, live *core.Record, kind, severity, message string, pause time.Duration, now time.Time) error {
	recipient, company := live.GetString("driver"), live.GetString("company")
	if _, err := kit.Membership(r.app, company, recipient); err != nil {
		return nil // the driver left
	}
	key := kind + ":" + live.GetString("agent")
	_, err := r.app.FindFirstRecordByFilter("notifications", "recipient = {:r} && dedupKey = {:k} && created >= {:t}",
		dbx.Params{"r": recipient, "k": key, "t": now.Add(-pause).UTC().Format(types.DefaultDateLayout)})
	if err == nil {
		return nil
	}
	if err := r.store(company, recipient, kind, key, severity, message, "agents", live.GetString("agent")); err != nil {
		return err
	}
	if err := r.discord.Send(ctx, r.app, company, integrations.Plain(r.name(recipient)+": "+message)); err != nil {
		r.report("discord", err) // the notification itself was stored
	}
	return nil
}
