package backend_test

import (
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/backend/trips"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// haul is a drive of 3 km along +X: loading at 0 m, unloading at 3000 m, then on to 3400 m.
func haul(session string, ordinal int64, end time.Time, loadKg, leftKg float64) *protocol.Batch {
	var speeds, weights, xs []float64
	x := 0.0
	add := func(kmh, kg float64) {
		if n := len(speeds); n > 0 {
			x += (speeds[n-1] + kmh) / 2 / 3.6
		}
		speeds, weights, xs = append(speeds, kmh), append(weights, kg), append(xs, x)
	}
	for i := range 6 {
		add(0, loadKg*float64(i)/5)
	}
	for _, v := range []float64{20, 40, 60, 72} {
		add(v, loadKg)
	}
	for x < 2930 {
		add(72, loadKg)
	}
	for _, v := range []float64{50, 25, 5, 0} {
		add(v, loadKg)
	}
	for i := range 6 {
		add(0, loadKg+(leftKg-loadKg)*float64(i)/5)
	}
	for _, v := range []float64{20, 40, 60, 72, 72, 72, 72, 72, 72, 72} {
		add(v, leftKg)
	}
	b := testutil.Batch(session, ordinal, 1, len(speeds), end, protocol.SourceNativeUDP)
	b.SchemaVersion, b.SessionEnded = protocol.SchemaVersion, true
	for i := range b.Samples {
		s := &b.Samples[i]
		s.Position, s.SpeedKmh = &protocol.Position{X: xs[i]}, protocol.Ptr(speeds[i])
		s.CargoWeightKg, s.TrailerCargoWeightKg, s.TrailerCount = protocol.Ptr(0.0), protocol.Ptr(weights[i]), protocol.Ptr(1)
		s.SpeedLimitKmh, s.Motion, s.Ignition = protocol.Ptr(60.0), &protocol.Motion{}, protocol.Ptr(true)
	}
	return b
}

func order(change map[string]any) map[string]any {
	o := map[string]any{"cargo": "Ore", "cargoName": "Iron Ore", "amount": 20, "massKg": 1000,
		"from": map[string]any{"id": "mine", "name": "North Mine", "x": 30, "y": 60}, "to": map[string]any{"id": "ramp", "name": "Ore Ramp", "x": 3050, "y": -100}}
	for k, v := range change {
		o[k] = v
	}
	return o
}

func TestJobsCompleteThemselves(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr := e.User("owner"), e.User("petr")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	pc := e.Pair(company, petr)
	ids := e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{order(nil),
		order(map[string]any{"cargoName": "Something else", "to": map[string]any{"name": "Far away", "x": 90_000, "y": 0}})}}).JSON["ids"].([]any)
	id := ids[0].(string)
	get := func() *core.Record {
		t.Helper()
		r, err := e.App.FindRecordById("orders", id)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	n := int64(0)
	now := time.Now().UTC()
	drive := func(at time.Time, loadKg, leftKg float64) {
		t.Helper()
		n++
		if r := e.Must(200, "POST", api+"/agents/telemetry", pc.Token, haul("session-000"+string(rune('0'+n)), n, at, loadKg, leftKg)); r.JSON["rejected"] != 0.0 {
			t.Fatalf("%s", r.Raw)
		}
		e.Jobs.Rollup(now)
	}
	drive(now.Add(-time.Hour), 9000, 0) // before the job was taken
	for _, x := range ids {
		e.Must(204, "POST", api+"/orders/"+x.(string)+"/take", petr.Token, nil)
	}
	e.Must(409, "POST", api+"/orders/"+id+"/take", owner.Token, nil)
	taken := func(at time.Time) { // the drives of this test take place earlier than now
		r := get()
		r.Set("takenAt", at)
		if err := e.App.Save(r); err != nil {
			t.Fatal(err)
		}
	}
	taken(now.Add(-50 * time.Minute))
	drive(now.Add(-40*time.Minute), 10_000, 0)
	if r := get(); r.GetString("status") != "taken" || r.GetFloat("deliveredKg") != 10_000 || r.GetInt("deliveries") != 1 || r.GetDateTime("loadedAt").IsZero() {
		t.Fatalf("%v %s", r.PublicExport(), e.Jobs.Stats().LastError)
	}
	drive(now.Add(-30*time.Minute), 9_000, 500) // 18.5 of 20 t are enough: weights vary in the game
	r := get()
	if r.GetString("status") != "done" || r.GetFloat("deliveredKg") != 18_500 || !r.GetBool("automatic") || r.GetString("assignee") != petr.ID {
		t.Fatalf("%v", r.PublicExport())
	}
	if other, _ := e.App.FindRecordById("orders", ids[1].(string)); other.GetString("status") != "taken" || other.GetInt("deliveries") != 0 {
		t.Fatal("a job with another destination was completed")
	}
	list, _ := e.App.FindRecordsByFilter("handlings", "company = {:c}", "at", 0, 0, dbx.Params{"c": company})
	if len(list) != 6 || list[2].GetFloat("kg") != 10_000 || list[3].GetFloat("kg") != -10_000 || list[3].GetString("order") != id || list[1].GetString("order") != "" || list[5].GetFloat("kg") != -8_500 {
		for _, h := range list {
			t.Log(h.PublicExport())
		}
		t.Fatalf("%d handlings", len(list))
	}
	notes := e.Must(200, "GET", records("notifications"), owner.Token, nil)
	if !strings.Contains(notes.Raw, "petr delivered 18.5 t of Iron Ore from North Mine to Ore Ramp.") {
		t.Fatalf("%s", notes.Raw)
	}
	e.Jobs.Rollup(now)
	if r := get(); r.GetFloat("deliveredKg") != 18_500 {
		t.Fatal("a delivery was counted twice")
	}

	ranking := e.Must(200, "GET", api+"/ranking?company="+company+"&from="+now.Add(-2*time.Hour).Format(time.RFC3339)+"&to="+now.Add(time.Hour).Format(time.RFC3339), petr.Token, nil).JSON["drivers"].([]any)
	first := ranking[0].(map[string]any)
	if len(ranking) != 1 || first["driver"] != petr.ID || first["trips"] != 3.0 || first["deliveries"] != 3.0 || first["deliveredKg"] != 27_500.0 || first["jobs"] != 1.0 ||
		first["hardPer100Km"] == nil || first["speedingShare"] == nil || first["fuelPer100Km"] == nil || first["fuelPer100Tkm"] == nil {
		t.Fatalf("%v", first)
	}
	org, _ := e.App.FindRecordById("companies", company)
	text, err := trips.Summary(e.App, org, now.Add(-24*time.Hour), now.Add(24*time.Hour))
	if err != nil || !strings.Contains(text, "3 trips, 27.5 t delivered, 1 job done") || !strings.Contains(text, "1. petr: 9 km, 27.5 t") || strings.Contains(text, "Calmest") {
		t.Fatalf("%q %v", text, err)
	}
	if text, _ := trips.Summary(e.App, org, now.Add(-48*time.Hour), now.Add(-24*time.Hour)); text != "" {
		t.Fatalf("a summary without drives: %q", text)
	}
}

// Whoever hides the position can still take jobs, but has to close them.
func TestJobsWithHiddenPosition(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	e.Must(204, "POST", api+"/members/share", owner.Token, map[string]any{"company": company, "shareLocation": false})
	id := e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{order(nil)}}).JSON["ids"].([]any)[0].(string)
	e.Must(204, "POST", api+"/orders/"+id+"/take", owner.Token, nil)
	b := haul("session-0001", 1, time.Now(), 20_000, 0)
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	e.Jobs.Rollup(time.Now().UTC())
	var leaked int
	if err := e.App.DB().NewQuery(`SELECT COUNT(*) FROM handlings WHERE position != 'null' OR siteId != ''`).Row(&leaked); err != nil || leaked != 0 {
		t.Fatalf("%d positions stored, %v", leaked, err)
	}
	r, _ := e.App.FindRecordById("orders", id)
	if n, _ := e.App.CountRecords("handlings"); n != 2 || r.GetString("status") != "taken" {
		t.Fatalf("%d handlings, %s", n, r.GetString("status"))
	}
	e.Must(204, "POST", api+"/orders/"+id+"/done", owner.Token, nil)
}

func TestJobRules(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr, jana, stranger := e.User("owner"), e.User("petr"), e.User("jana"), e.User("stranger")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	e.Join(company, owner, jana, "viewer")
	pc, foreign := e.Pair(company, petr), e.Pair(e.Company(stranger, "Other", false), stranger)
	create := func(status int, who testutil.User, o map[string]any) testutil.Response {
		return e.Must(status, "POST", api+"/orders", who.Token, map[string]any{"company": company, "orders": []any{o}})
	}
	create(403, petr, order(nil))
	create(404, stranger, order(nil))
	for _, bad := range []map[string]any{{"cargoName": " "}, {"amount": 0}, {"amount": -1}, {"massKg": 0}, {"from": map[string]any{"name": "", "x": 0, "y": 0}}, {"to": map[string]any{"name": "x", "x": 1e9, "y": 0}}, {"note": strings.Repeat("x", 301)}} {
		create(400, owner, order(bad))
	}
	e.Must(400, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{}})
	id := create(201, owner, order(map[string]any{"amount": nil})).JSON["ids"].([]any)[0].(string)
	do := func(status int, token, action string) {
		t.Helper()
		e.Must(status, "POST", api+"/orders/"+id+"/"+action, token, nil)
	}
	for _, action := range []string{"take", "release", "done", "reopen"} {
		do(404, stranger.Token, action)
		do(401, "", action)
		e.Must(404, "POST", api+"/agents/orders/"+id+"/"+action, foreign.Token, nil)
	}
	do(404, owner.Token, "explode")
	do(204, petr.Token, "take")
	do(403, jana.Token, "release")
	do(403, jana.Token, "done")
	do(204, petr.Token, "release")
	do(409, owner.Token, "release")
	e.Must(204, "POST", api+"/agents/orders/"+id+"/take", pc.Token, nil)
	list := e.Must(200, "GET", api+"/agents/orders", pc.Token, nil).JSON["orders"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["mine"] != true || list[0].(map[string]any)["amount"] != nil {
		t.Fatalf("%v", list)
	}
	if n := len(e.Must(200, "GET", api+"/agents/orders", foreign.Token, nil).JSON["orders"].([]any)); n != 0 {
		t.Fatal("jobs of another organization")
	}
	do(204, owner.Token, "done") // a planner may close it; the driver keeps the credit
	if r, _ := e.App.FindRecordById("orders", id); r.GetString("assignee") != petr.ID || r.GetBool("automatic") {
		t.Fatalf("%v", r.PublicExport())
	}
	do(204, owner.Token, "reopen")
	if r, _ := e.App.FindRecordById("orders", id); r.GetString("status") != "open" || r.GetString("assignee") != "" {
		t.Fatalf("%v", r.PublicExport())
	}
	e.Must(403, "DELETE", api+"/orders/"+id, petr.Token, nil)
	e.Must(404, "DELETE", api+"/orders/"+id, stranger.Token, nil)
	e.Must(204, "DELETE", api+"/orders/"+id, owner.Token, nil)
}

func TestWarnings(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	now := time.Now().UTC()
	b := testutil.Batch("session-0001", 1, 1, 150, now, protocol.SourceNativeUDP) // 3 km with 0.01 L per second
	b.SchemaVersion = protocol.SchemaVersion
	for i := range b.Samples {
		b.Samples[i].FuelL = protocol.Ptr(20 - 0.05*float64(i))
		b.Samples[i].DestinationDistanceM = protocol.Ptr(50_000.0)
		b.Samples[i].Wheels = []protocol.Wheel{{ForwardM: 1, Damage: 0.75}}
		b.Samples[i].CoolantTempC, b.Samples[i].EngineOverheated = protocol.Ptr(104.0), protocol.Ptr(false)
	}
	last := b.Samples[149]
	b.Samples = b.Samples[:149]
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	e.Jobs.Rollup(now) // the consumption of the trip
	b.BatchID, b.Samples = "batch-0002", []protocol.Sample{last}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	live, _ := e.App.FindFirstRecordByData("live_vehicle_states", "agent", pc.ID)
	if km := jsonNumber(t, live, "rangeM") / 1000; km < 4.9 || km > 5.3 {
		t.Fatalf("range %.1f km", km)
	}
	if w := live.GetString("warnings"); !strings.Contains(w, "coolant_high") || !strings.Contains(w, "tire_worn") || !strings.Contains(w, "fuel_range") {
		t.Fatalf("%s", w)
	}
	count := func(at time.Time, kind string) int64 {
		if err := e.Jobs.Alerts(t.Context(), at); err != nil {
			t.Fatal(err)
		}
		n, _ := e.App.CountRecords("notifications", dbx.HashExp{"type": kind, "recipient": owner.ID})
		return n
	}
	if count(now, "tire_worn") != 1 || count(now, "tire_worn") != 1 || count(now, "coolant_high") != 1 || count(now, "fuel_range") != 1 {
		t.Fatal("a warning is missing or was repeated")
	}
}

func TestWeeklySummaryIsSentOnce(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	org, _ := e.App.FindRecordById("companies", company)
	org.Set("timezone", "Europe/Prague")
	if err := e.App.Save(org); err != nil {
		t.Fatal(err)
	}
	c, _ := e.App.FindCollectionByNameOrId("integration_configs")
	r := core.NewRecord(c)
	r.Load(map[string]any{"company": company, "type": "discord", "enabled": true, "weekly": true, "lastWeekly": "2026-W52"}) // without an address, nothing leaves this PC
	if err := e.App.Save(r); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ at, want string }{
		{"2026-12-27T12:00:00Z", "2026-W52"}, // Sunday
		{"2026-12-28T06:59:00Z", "2026-W52"}, // Monday, 7:59 in Prague
		{"2026-12-28T07:00:00Z", "2026-W53"},
		{"2027-01-03T12:00:00Z", "2026-W53"},
		{"2027-01-06T12:00:00Z", "2027-W01"}, // the server was off on Monday
	} {
		at, _ := time.Parse(time.RFC3339, x.at)
		if err := e.Jobs.Weekly(t.Context(), at); err != nil {
			t.Fatal(err)
		}
		if got, _ := e.App.FindRecordById("integration_configs", r.Id); got.GetString("lastWeekly") != x.want {
			t.Fatalf("%s: %s, want %s", x.at, got.GetString("lastWeekly"), x.want)
		}
	}
}

func TestDistancesFollowDrivenRoads(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	measure := func() []any {
		return e.Must(200, "POST", api+"/routes/distances", owner.Token, map[string]any{"company": company, "pairs": []any{[]any{0, 0, 1000, 0}, []any{0, 9000, 0, 0}}}).JSON["distances"].([]any)
	}
	if d := measure()[0].(map[string]any); d["road"] != false || d["m"] != 1000.0 {
		t.Fatalf("%v", d)
	}
	b := testutil.Batch("session-0001", 1, 1, 60, time.Now(), protocol.SourceNativeUDP)
	b.SessionEnded = true
	for i := range b.Samples { // out, around and back: 1180 m for 580 m
		x, y := 20*float64(i), 0.0
		if i > 28 {
			x, y = 560-20*float64(max(0, i-31)), 20*float64(min(3, i-28))
		}
		b.Samples[i].Position = &protocol.Position{X: x, Y: y}
	}
	e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
	e.Jobs.Rollup(time.Now().UTC())
	r := e.Must(200, "POST", api+"/routes/distances", owner.Token, map[string]any{"company": company, "pairs": []any{[]any{0, 0, 20, 60}, []any{0, 0, 90_000, 0}}}).JSON["distances"].([]any)
	if d := r[0].(map[string]any); d["road"] != true || d["m"].(float64) < 1100 || d["m"].(float64) > 1300 {
		t.Fatalf("%v", d)
	}
	if d := r[1].(map[string]any); d["road"] != false {
		t.Fatalf("%v", d)
	}
	body := map[string]any{"company": company, "name": "Loop", "type": "cargo", "status": "draft", "graph": "driven", "stops": []any{map[string]any{"x": 0, "y": 0, "label": "A"}, map[string]any{"x": 20, "y": 60, "label": "B"}}}
	id := e.Must(200, "POST", api+"/routes/save", owner.Token, body).JSON["id"].(string)
	if r, _ := e.App.FindRecordById("routes", id); !r.GetBool("driven") || r.GetString("graph") != "" {
		t.Fatalf("%v", r.PublicExport())
	}
	p := e.Must(200, "POST", api+"/routes/preview", owner.Token, map[string]any{"company": company, "graph": "driven", "stops": body["stops"]})
	if p.JSON["roadRoute"] != true || p.JSON["lengthM"].(float64) < 1100 {
		t.Fatalf("%s", p.Raw)
	}
	stranger := e.User("stranger")
	e.Must(404, "POST", api+"/routes/distances", stranger.Token, map[string]any{"company": company, "pairs": []any{}})
}
