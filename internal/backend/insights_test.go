package backend_test

import (
	"math"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// span is a query for the last hours up to now.
func span(company string, hours time.Duration) string {
	now := time.Now().UTC()
	return "?company=" + company + "&from=" + url.QueryEscape(now.Add(-hours*time.Hour).Format(time.RFC3339)) + "&to=" + url.QueryEscape(now.Add(time.Minute).Format(time.RFC3339))
}

func TestTravelTimesComeFromDrives(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr := e.User("owner"), e.User("petr")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	pc := e.Pair(company, petr)
	way := func(who testutil.User, fromX, toX float64) map[string]any {
		t.Helper()
		return e.Must(200, "POST", api+"/navigation", who.Token, map[string]any{"company": company, "from": map[string]any{"x": fromX, "y": 0}, "to": map[string]any{"x": toX, "y": 0, "label": "Ramp"}}).JSON["way"].(map[string]any)
	}
	if w := way(petr, 100, 2900); w["seconds"] != nil || w["times"] != nil || w["measured"] != 0.0 {
		t.Fatalf("a time without any drive: %v", w)
	}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, haul("session-0001", 1, time.Now().Add(-5*time.Minute), 7000, 0))
	e.Jobs.Rollup(time.Now().UTC())
	check := func(who testutil.User) {
		t.Helper()
		w := way(who, 100, 2900)
		s, ok := w["seconds"].(float64)
		times := w["times"].([]any)
		if !ok || w["road"] != true || math.Abs(s-140) > 6 || w["measured"].(float64) < 0.95 || len(times) != len(w["path"].([]any)) || times[0] != 0.0 || times[len(times)-1] != s {
			t.Fatalf("2.8 km at 72 km/h: %v s, measured %v, %d times", w["seconds"], w["measured"], len(times))
		}
	}
	check(petr)
	check(owner) // has never driven, so the drives of others count
	app := e.Must(200, "POST", api+"/agents/distances", pc.Token, map[string]any{"pairs": []any{[]any{100, 0, 2900, 0}, []any{0, 0, 0, 90_000}}}).JSON["distances"].([]any)
	if d := app[0].(map[string]any); math.Abs(d["seconds"].(float64)-140) > 6 {
		t.Fatalf("%v", d)
	}
	if d := app[1].(map[string]any); d["seconds"] != nil {
		t.Fatalf("a straight line has a time: %v", d)
	}
	// A slower drive with cargo changes only the time with cargo.
	slow := haul("session-0002", 2, time.Now().Add(-time.Minute), 7000, 0)
	first := slow.Samples[0].CapturedAt
	for i := range slow.Samples {
		s := &slow.Samples[i]
		s.CapturedAt, s.SpeedKmh = first.Add(-10*time.Minute).Add(time.Duration(i)*2*time.Second), protocol.Ptr(*s.SpeedKmh/2)
	}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, slow)
	e.Jobs.Rollup(time.Now().UTC())
	d := e.Must(200, "POST", api+"/routes/distances", petr.Token, map[string]any{"company": company, "pairs": []any{[]any{100, 0, 2900, 0}, []any{3100, 0, 3380, 0}}, "loaded": []any{true, false}}).JSON["distances"].([]any)
	if s := d[0].(map[string]any)["seconds"].(float64); math.Abs(s-210) > 12 {
		t.Fatalf("the average of 140 and 280 seconds: %v", s)
	}
	e.Must(400, "POST", api+"/routes/distances", petr.Token, map[string]any{"company": company, "pairs": []any{[]any{0, 0, 1, 1}}, "loaded": []any{true, false}})
	preview := map[string]any{"company": company, "graph": "driven", "stops": []any{map[string]any{"x": 100, "y": 0, "label": "A"}, map[string]any{"x": 2900, "y": 0, "label": "B"}}}
	if p := e.Must(200, "POST", api+"/routes/preview", petr.Token, preview); p.JSON["travelS"] == nil || p.JSON["legs"].([]any)[0].(map[string]any)["measured"].(float64) < 0.95 {
		t.Fatalf("%s", p.Raw)
	}
	preview["assumptions"] = map[string]any{"averageSpeedKmh": 28}
	if p := e.Must(200, "POST", api+"/routes/preview", petr.Token, preview); math.Abs(p.JSON["travelS"].(float64)-360) > 5 {
		t.Fatalf("the own assumption must win: %s", p.Raw)
	}
	// Every drive is learned once, also when everything is calculated again.
	total := func() (v struct {
		N       int     `db:"n"`
		Seconds float64 `db:"s"`
	}) {
		if err := e.App.DB().NewQuery(`SELECT COUNT(*) AS n, COALESCE(SUM([[seconds]]), 0) AS s FROM {{road_speeds}}`).One(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := total()
	if _, err := e.App.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE`).Execute(); err != nil {
		t.Fatal(err)
	}
	e.Jobs.Rollup(time.Now().UTC())
	if after := total(); after != before || before.N < 50 || e.Jobs.Stats().Failures != 0 {
		t.Fatalf("%+v, then %+v: %s", before, after, e.Jobs.Stats().LastError)
	}
	// Learned speeds go with the account.
	u, _ := e.App.FindRecordById("users", petr.ID)
	if err := e.App.Delete(u); err != nil {
		t.Fatal(err)
	}
	if n := total().N; n != 0 {
		t.Fatalf("%d speeds of a deleted account", n)
	}
}

// spend is a haul with a toll, fuel for 900 before the load and a payment.
func spend(session string, ordinal int64, end time.Time, pay int64) *protocol.Batch {
	b := haul(session, ordinal, end, 7000, 0)
	unloaded := false
	for i := range b.Samples {
		s := &b.Samples[i]
		money, fuel := int64(50_000), 100.0
		if i >= 2 {
			money, fuel = money-900, fuel+60
		}
		if i >= 60 {
			money -= 104
		}
		unloaded = unloaded || (i > 20 && *s.TrailerCargoWeightKg == 0)
		if unloaded {
			money += pay
		}
		s.MoneyBalance, s.FuelL = &money, protocol.Ptr(fuel-0.01*float64(i))
	}
	return b
}

func TestAccountsOfVehicles(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr := e.User("owner"), e.User("petr")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	pc := e.Pair(company, petr)
	e.Must(200, "POST", records("map_points"), owner.Token, map[string]any{"company": company, "label": "Pump 7", "type": "fuel", "x": 20, "y": 30, "source": "manual"})
	truck := e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": company, "label": "Old truck", "type": "truck", "driverType": "self"}).JSON["id"].(string)
	now := time.Now().UTC()
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, spend("session-0001", 1, now.Add(-20*time.Minute), 5000))
	hidden := haul("session-0002", 2, now.Add(-10*time.Minute), 7000, 0)
	for i := range hidden.Samples {
		hidden.Samples[i].VehicleRef = &protocol.VehicleRef{Key: "Bus", Name: "City Bus"}
	}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, hidden)
	e.Jobs.Rollup(now)
	e.Jobs.Rollup(now) // nothing may be counted twice
	session, _ := e.App.FindFirstRecordByData("sessions", "agentSessionId", "session-0001")
	e.Must(200, "POST", api+"/sessions/"+session.Id+"/vehicle", petr.Token, map[string]any{"vehicleId": truck})

	r := e.Must(200, "GET", api+"/accounts"+span(company, 2), petr.Token, nil)
	list := r.JSON["vehicles"].([]any)
	if len(list) != 2 || e.Jobs.Stats().Failures != 0 {
		t.Fatalf("%s %s", r.Raw, e.Jobs.Stats().LastError)
	}
	for _, x := range list {
		a := x.(map[string]any)
		if a["vehicle"] == "" {
			if a["model"] != "City Bus" || a["money"] != nil || a["moneyTrips"] != 0.0 || a["trips"] != 1.0 {
				t.Errorf("a hidden balance became money: %v", a)
			}
			continue
		}
		m := a["money"].(map[string]any)
		if a["vehicle"] != truck || m["delivery"] != 5000.0 || m["fuel"] != 900.0 || m["road"] != 104.0 || m["repair"] != 0.0 || m["other"] != 0.0 || m["income"] != 0.0 || a["moneyM"].(float64) < 3000 || a["moneyS"].(float64) < 100 {
			t.Errorf("%v", a)
		}
	}
	pumps := r.JSON["stations"].([]any)
	if len(pumps) != 1 {
		t.Fatalf("%s", r.Raw)
	}
	if p := pumps[0].(map[string]any); p["place"] != "Pump 7" || p["visits"] != 1.0 || p["electric"] != false || math.Abs(p["last"].(float64)-15) > 0.1 {
		t.Errorf("%v", p)
	}
	if latest := r.JSON["latest"].([]any); len(latest) != 3 || latest[0].(map[string]any)["kind"] != "delivery" || latest[0].(map[string]any)["driver"] != petr.ID {
		t.Errorf("%s", r.Raw)
	}
	for query, want := range map[string]int{"&vehicle=" + truck: 1, "&driver=" + petr.ID: 2, "&driver=" + owner.ID: 0} {
		if n := len(e.Must(200, "GET", api+"/accounts"+span(company, 2)+query, petr.Token, nil).JSON["vehicles"].([]any)); n != want {
			t.Errorf("%s: %d vehicles, want %d", query, n, want)
		}
	}
	e.Must(403, "PATCH", records("ledger")+"/"+func() string { x, _ := e.App.FindFirstRecordByData("ledger", "company", company); return x.Id }(), owner.Token, map[string]any{"amount": 1})
}

// The money may be gone a moment before the tank fills, and the trip is calculated in between.
func TestLedgerCorrectsItself(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	b := testutil.Batch("session-0001", 1, 1, 40, time.Now(), protocol.SourceNativeUDP)
	for i := range b.Samples { // the vehicle stands at the pump
		s := &b.Samples[i]
		s.Position, s.SpeedKmh, s.FuelL, s.MoneyBalance = &protocol.Position{X: 5}, protocol.Ptr(0.0), protocol.Ptr(50.0), protocol.Ptr(int64(1000))
		if i >= 15 {
			s.MoneyBalance = protocol.Ptr(int64(400))
		}
		if i >= 22 {
			s.FuelL = protocol.Ptr(90.0)
		}
	}
	all := b.Samples
	kinds := func() string {
		t.Helper()
		e.Jobs.Rollup(time.Now().UTC())
		list, err := e.App.FindAllRecords("ledger", dbx.HashExp{"company": company})
		if err != nil || e.Jobs.Stats().Failures != 0 {
			t.Fatal(err, e.Jobs.Stats().LastError)
		}
		out := ""
		for _, r := range list {
			out += r.GetString("kind") + " " + r.GetString("amount") + " " + r.GetString("fuelL") + ";"
		}
		return out
	}
	b.Samples = all[:20]
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	if got := kinds(); got != "other 600 null;" {
		t.Fatal(got)
	}
	rest := *b
	rest.BatchID, rest.Samples = "batch-the-rest", all[20:]
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, &rest)
	if got := kinds(); got != "fuel 600 40;" {
		t.Fatal(got)
	}
}

func TestProblemPlaces(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	b := haul("session-0001", 1, time.Now().Add(-5*time.Minute), 7000, 0)
	for i := range b.Samples {
		if i >= 60 && i < 70 {
			b.Samples[i].CoolantTempC = protocol.Ptr(106.0)
		}
	}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	e.Jobs.Rollup(time.Now().UTC())
	places := func(kind, more string) []any {
		t.Helper()
		return e.Must(200, "GET", api+"/map/problems"+span(company, 1)+"&kind="+kind+more, owner.Token, nil).JSON["places"].([]any)
	}
	sum := func(list []any) (s float64) {
		for _, p := range list {
			s += p.(map[string]any)["amount"].(float64)
		}
		return s
	}
	if hot := places("hot", ""); len(hot) < 3 || sum(hot) != 10 || hot[0].(map[string]any)["trips"] != 1.0 {
		t.Fatalf("%v %s", hot, e.Jobs.Stats().LastError)
	}
	if v := sum(places("speeding", "")); v < 130 || v > 160 { // 72 km/h with a limit of 60
		t.Fatalf("%v s", v)
	}
	if n := len(places("hot", "&driver=somebodyelse123")); n != 0 {
		t.Fatalf("%d places of another driver", n)
	}
	e.Must(400, "GET", api+"/map/problems"+span(company, 1)+"&kind=beer", owner.Token, nil)
	trip, _ := e.App.FindFirstRecordByData("trips", "company", company)
	e.Must(204, "DELETE", records("trips")+"/"+trip.Id, owner.Token, nil)
	if n := len(places("hot", "")); n != 0 {
		t.Fatalf("%d places of a deleted trip", n)
	}
}

// laps drives rounds of 1 km on a circle. The timer of the game measures them.
func laps(session string, ordinal int64, end time.Time, speeds ...float64) *protocol.Batch {
	type second struct {
		m, v, into float64
		lap        int
		last       *float64
	}
	var list []second
	lap, into, m, last := 1, 0.0, 0.0, (*float64)(nil)
	for lap <= len(speeds) {
		v := speeds[lap-1]
		list = append(list, second{m, v, into, lap, last})
		into, m = into+1, m+v
		if m >= 1000 {
			over := (m - 1000) / v
			took := into - over
			last, m, into, lap = &took, m-1000, over, lap+1
		}
	}
	list = append(list, second{m, speeds[len(speeds)-1], into, lap, last})
	b := testutil.Batch(session, ordinal, 1, len(list), end, protocol.SourceNativeUDP)
	b.SchemaVersion, b.SessionEnded = protocol.SchemaVersion, true
	for i, x := range list {
		a := x.m / 1000 * 2 * math.Pi
		b.Samples[i].Position, b.Samples[i].SpeedKmh = &protocol.Position{X: 159.15 * math.Cos(a), Y: 159.15 * math.Sin(a)}, protocol.Ptr(x.v*3.6)
		b.Samples[i].Race = &protocol.Race{Kind: "event", Lap: protocol.Ptr(x.lap), Laps: protocol.Ptr(len(speeds)), LapS: x.into, LastLapS: x.last}
	}
	return b
}

func TestLapsOfRaces(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr, eva := e.User("owner"), e.User("petr"), e.User("eva")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	e.Join(company, owner, eva, "viewer")
	e.Must(200, "POST", records("map_points"), owner.Token, map[string]any{"company": company, "label": "Hill", "type": "landmark", "x": 400, "y": 0, "source": "manual"})
	pc, other := e.Pair(company, petr), e.Pair(company, eva)
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, laps("session-0001", 1, time.Now().Add(-10*time.Minute), 25, 29))
	e.Must(200, "POST", api+"/agents/telemetry", other.Token, laps("session-0002", 1, time.Now().Add(-5*time.Minute), 28))
	e.Jobs.Rollup(time.Now().UTC())
	if _, err := e.App.DB().NewQuery(`UPDATE {{sessions}} SET [[dirty]] = TRUE, [[rebuild]] = TRUE`).Execute(); err != nil {
		t.Fatal(err)
	}
	e.Jobs.Rollup(time.Now().UTC()) // the same laps are not stored twice
	tracks := e.Must(200, "GET", records("race_tracks"), petr.Token, nil).JSON["items"].([]any)
	if len(tracks) != 1 || tracks[0].(map[string]any)["name"] != "Track near Hill" || e.Jobs.Stats().Failures != 0 {
		t.Fatalf("%v %s", tracks, e.Jobs.Stats().LastError)
	}
	track := tracks[0].(map[string]any)["id"].(string)
	r := e.Must(200, "GET", records("race_laps")+"?sort=seconds", petr.Token, nil)
	list := r.JSON["items"].([]any)
	if len(list) != 3 || strings.Contains(r.Raw, "trace") {
		t.Fatalf("%s", r.Raw)
	}
	best := list[0].(map[string]any)
	if best["driver"] != petr.ID || math.Abs(best["seconds"].(float64)-1000.0/29) > 0.2 || best["number"] != 2.0 || best["track"] != track || best["model"] != "Fixture Truck" {
		t.Fatalf("%v", best)
	}
	points := e.Must(200, "GET", api+"/laps/"+best["id"].(string)+"/trace", eva.Token, nil).JSON["trace"].([]any)
	if last := points[len(points)-1].([]any); len(points) < 30 || last[0].(float64) != math.Round(best["seconds"].(float64)*100)/100 {
		t.Fatalf("%v", points)
	}
	// Who has driven there may name the track; planners always.
	e.Must(204, "PATCH", api+"/race-tracks/"+track, eva.Token, map[string]any{"name": "Oval"})
	viewer := e.User("viewer")
	e.Join(company, owner, viewer, "viewer")
	e.Must(403, "PATCH", api+"/race-tracks/"+track, viewer.Token, map[string]any{"name": "Mine"})
	e.Must(204, "PATCH", api+"/race-tracks/"+track, owner.Token, map[string]any{"name": "Oval 1"})
	e.Must(400, "PATCH", api+"/race-tracks/"+track, owner.Token, map[string]any{"name": " "})
}

func TestGoalsAndBadges(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr := e.User("owner"), e.User("petr")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	pc := e.Pair(company, petr)
	goal := func(status int, who testutil.User, change map[string]any) string {
		t.Helper()
		body := map[string]any{"company": company, "name": "", "measure": "delivered", "target": 10, "period": "week", "repeat": true}
		for k, v := range change {
			body[k] = v
		}
		id, _ := e.Must(status, "POST", api+"/goals", who.Token, body).JSON["id"].(string)
		return id
	}
	id := goal(201, owner, nil)
	money := goal(201, owner, map[string]any{"measure": "earned", "target": 1e6, "period": "month", "repeat": false, "name": "New truck"})
	goal(403, petr, nil)
	for _, bad := range []map[string]any{{"target": 0}, {"measure": "beer"}, {"period": "day"}, {"target": -5}} {
		goal(400, owner, bad)
	}
	now := time.Now().UTC()
	notices := func(user testutil.User, kind string) int {
		n, _ := e.App.CountRecords("notifications", dbx.HashExp{"recipient": user.ID, "type": kind})
		return int(n)
	}
	drive := func(n int64) {
		t.Helper()
		e.Must(200, "POST", api+"/agents/telemetry", pc.Token, spend("session-000"+string(rune('0'+n)), n, now.Add(-time.Duration(40-10*n)*time.Second), 5000))
		e.Jobs.Rollup(now)
		if err := e.Jobs.Goals(t.Context(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	progress := func() map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, g := range e.Must(200, "GET", api+"/goals?company="+company, petr.Token, nil).JSON["goals"].([]any) {
			out[g.(map[string]any)["id"].(string)] = g.(map[string]any)
		}
		return out
	}
	if err := e.Jobs.Goals(t.Context(), now); err != nil || notices(petr, "badge_earned") != 0 {
		t.Fatalf("a badge for nothing: %v", err)
	}
	drive(1)
	p := progress()
	if g := p[id]; g["value"] != 7.0 || g["drivers"].([]any)[0].(map[string]any)["driver"] != petr.ID || notices(owner, "goal_reached") != 0 {
		t.Fatalf("%v", g)
	}
	if g := p[money]; g["value"] != 5000.0 || g["name"] != "New truck" {
		t.Fatalf("%v", g)
	}
	drive(2) // 14 t
	drive(3)
	if notices(owner, "goal_reached") != 1 || notices(petr, "goal_reached") != 1 {
		t.Fatalf("a goal is told %d and %d times", notices(owner, "goal_reached"), notices(petr, "goal_reached"))
	}
	r := e.Must(200, "GET", records("badges"), owner.Token, nil)
	list := r.JSON["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["badge"] != "delivered" || list[0].(map[string]any)["user"] != petr.ID || notices(petr, "badge_earned") != 1 || notices(owner, "badge_earned") != 0 {
		t.Fatalf("%s", r.Raw)
	}
	all := e.Must(200, "GET", api+"/badges?company="+company, owner.Token, nil).JSON["badges"].([]any)
	for _, b := range all {
		x := b.(map[string]any)
		if x["key"] == "delivered" && (x["values"].(map[string]any)[petr.ID] != 21.0 || x["steps"].([]any)[1].(map[string]any)["text"] != "Deliver 100 t") {
			t.Fatalf("%v", x)
		}
	}
	e.Must(403, "DELETE", api+"/goals/"+id, petr.Token, nil)
	e.Must(204, "DELETE", api+"/goals/"+id, owner.Token, nil)
}
