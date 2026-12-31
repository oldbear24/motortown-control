package backend_test

import (
	"encoding/json"
	"math"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/integrations"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// jsonNumber reads a nullable metric, which is stored as JSON.
func jsonNumber(t *testing.T, r *core.Record, field string) float64 {
	t.Helper()
	var v *float64
	if err := r.UnmarshalJSONField(field, &v); err != nil || v == nil {
		t.Fatalf("%s is not a number: %v", field, err)
	}
	return *v
}

func TestInvitedPersonRegistersAndShares(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	inv := e.Must(201, "POST", api+"/invitations", owner.Token, map[string]any{"company": company, "role": "viewer", "maxUses": 1})
	token := inv.JSON["token"].(string)
	if !strings.Contains(inv.JSON["url"].(string), "/invite#"+token) {
		t.Fatalf("the secret must be in the URL fragment: %v", inv.JSON["url"])
	}
	if p := e.Must(200, "POST", api+"/invitations/preview", "", map[string]any{"token": token}); p.JSON["companyName"] != "Org" || p.JSON["invitedBy"] != "owner" {
		t.Fatalf("%s", p.Raw)
	}
	account := map[string]any{"email": "new@example.test", "name": "Newcomer", "password": "a long password"}
	e.Must(401, "POST", api+"/invitations/accept", "", map[string]any{"token": token, "shareLocation": true})
	e.Must(400, "POST", api+"/invitations/accept", "", map[string]any{"token": token, "account": account}) // consent is explicit
	e.Must(400, "POST", api+"/invitations/accept", "", map[string]any{"token": token, "shareLocation": true, "account": map[string]any{"email": "x", "name": "N", "password": "a long password"}})
	e.Must(200, "POST", api+"/invitations/accept", "", map[string]any{"token": token, "shareLocation": true, "account": account})
	e.Must(404, "POST", api+"/invitations/accept", owner.Token, map[string]any{"token": token, "shareLocation": true}) // used up

	login := e.Must(200, "POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": "new@example.test", "password": "a long password"})
	if r := e.Must(200, "GET", records("companies"), login.JSON["token"].(string), nil); total(t, r) != 1 {
		t.Fatalf("%s", r.Raw)
	}
	// Registration without an invitation is closed by default, on every path.
	e.Must(403, "POST", api+"/register", "", account)
	before, _ := e.App.CountRecords("users")
	if r := e.Call("POST", records("users"), "", map[string]any{"email": "x@example.test", "password": "a long password", "passwordConfirm": "a long password"}); r.Status < 400 {
		t.Fatalf("direct registration is possible: %s", r.Raw)
	}
	if after, _ := e.App.CountRecords("users"); after != before {
		t.Fatal("a rejected registration created an account")
	}

	revoked := e.Must(201, "POST", api+"/invitations", owner.Token, map[string]any{"company": company, "role": "viewer", "maxUses": 5})
	e.Must(204, "POST", api+"/invitations/"+revoked.JSON["id"].(string)+"/revoke", owner.Token, nil)
	e.Must(404, "POST", api+"/invitations/preview", "", map[string]any{"token": revoked.JSON["token"]})
}

func TestOpenRegistrationWhenEnabled(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, func(c *kit.Config) { c.AllowRegistration = true })
	e.Must(201, "POST", api+"/register", "", map[string]any{"email": "a@example.test", "name": "A", "password": "a long password"})
	e.Must(400, "POST", api+"/register", "", map[string]any{"email": "a@example.test", "name": "A", "password": "a long password"})
	e.Must(400, "POST", api+"/register", "", map[string]any{"email": "b@example.test", "name": "B", "password": "short"})
}

func TestPasswordReset(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	e.Company(owner, "Org", false)
	login := func(password string) int {
		return e.Call("POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": "owner@example.test", "password": password}).Status
	}
	if auth.SetPassword(e.App, "owner@example.test", "short") == nil || auth.SetPassword(e.App, "nobody@example.test", "a brand new password") == nil {
		t.Fatal("an invalid reset was accepted")
	}
	if err := auth.SetPassword(e.App, " Owner@Example.test ", "a brand new password"); err != nil {
		t.Fatal(err)
	}
	if login("correct horse owner") == 200 || login("a brand new password") != 200 {
		t.Fatal("the password was not replaced")
	}
	if n := total(t, e.Call("GET", records("companies"), owner.Token, nil)); n != 0 {
		t.Fatal("an old session is still valid")
	}
}

func TestPairingAbuse(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	newCode := func() string {
		return e.Must(201, "POST", api+"/pairing/codes", owner.Token, map[string]any{"company": company}).JSON["code"].(string)
	}
	pair := func(code string) testutil.Response {
		return e.Call("POST", api+"/agents/pair", "", map[string]any{"code": code, "name": "PC", "platform": "t", "version": "1"})
	}

	// Concurrent use enrolls exactly one agent.
	code := newCode()
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 5 {
		wg.Go(func() {
			if r := pair(code); r.Status == 201 {
				mu.Lock()
				ok++
				mu.Unlock()
			} else if r.JSON["code"] != "pairing_code_invalid" {
				t.Errorf("unexpected error: %s", r.Raw)
			}
		})
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d agents were enrolled with one code", ok)
	}

	// Wrong guesses lock the code. The per-address limit would hide this, so it is tested
	// on the stored counter.
	code = newCode()
	wrong := code[:5] + strings.Repeat("0", 15)
	pair(wrong)
	rec, err := e.App.FindFirstRecordByData("pairing_codes", "selector", code[:5])
	if err != nil || rec.GetInt("attemptCount") != 1 {
		t.Fatalf("attempts were not counted: %v", err)
	}
	rec.Set("attemptCount", 5)
	if err := e.App.Save(rec); err != nil {
		t.Fatal(err)
	}
	if r := pair(code); r.Status != 401 {
		t.Fatalf("a locked code was accepted: %d", r.Status)
	}

	code = newCode()
	if _, err := e.App.DB().Update("pairing_codes", dbx.Params{"expiresAt": "2020-01-01 00:00:00.000Z"}, dbx.HashExp{"selector": code[:5]}).Execute(); err != nil {
		t.Fatal(err)
	}
	if r := pair(code); r.Status != 401 {
		t.Fatalf("an expired code was accepted: %d", r.Status)
	}
	limited := false
	for range 12 {
		limited = limited || pair("AAAAA-AAAAA-AAAAA-AAAAA").Status == 429
	}
	if !limited {
		t.Error("guessing is not rate limited")
	}
}

func TestRevokeAndRotate(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend := e.User("owner"), e.User("friend")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, friend, "viewer")
	agent := e.Pair(company, friend)
	send := func(token string, seq int64) int {
		return e.Call("POST", api+"/agents/telemetry", token, testutil.Batch("session-0001", 1, seq, 1, time.Now(), protocol.SourceNativeUDP)).Status
	}
	if s := send(agent.Token, 1); s != 200 {
		t.Fatal(s)
	}
	rotated := e.Must(200, "POST", api+"/agents/rotate", agent.Token, nil).JSON["token"].(string)
	if s := send(agent.Token, 2); s != 200 { // the response may have been lost
		t.Fatalf("the old credential must work until the new one is used: %d", s)
	}
	if s := send(rotated, 3); s != 200 {
		t.Fatal(s)
	}
	if s := send(agent.Token, 4); s != 401 {
		t.Fatalf("the old credential still works: %d", s)
	}
	for _, bad := range []string{"", "mtfa_x_y", rotated + "x", strings.Replace(rotated, "mtfa_", "", 1), owner.Token} {
		if s := send(bad, 5); s != 401 {
			t.Errorf("bad credential accepted: %d", s)
		}
	}
	// Removing the member revokes their agents and removes them from the map.
	m, _ := kit.Membership(e.App, company, friend.ID)
	e.Must(204, "DELETE", api+"/members/"+m.Id, owner.Token, nil)
	if s := send(rotated, 6); s != 401 {
		t.Fatalf("a removed member can still upload: %d", s)
	}
	if n, _ := e.App.CountRecords("live_vehicle_states"); n != 0 {
		t.Error("a removed member is still on the map")
	}
	if n, _ := e.App.CountRecords("telemetry_samples"); n != 3 {
		t.Errorf("unexpected number of samples: %d", n)
	}
}

func TestIngestOrderingAndIdempotency(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	post := func(b *protocol.Batch) testutil.Response {
		return e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b)
	}
	seq := func() int {
		r, err := e.App.FindFirstRecordByData("live_vehicle_states", "agent", agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		return r.GetInt("sequence")
	}
	now := time.Now()
	second := testutil.Batch("session-0001", 1, 11, 10, now, protocol.SourceNativeUDP)
	if r := post(second); r.JSON["accepted"] != 10.0 {
		t.Fatal(r.Raw)
	}
	if r := post(second); r.JSON["accepted"] != 0.0 || r.JSON["duplicates"] != 10.0 {
		t.Fatalf("a retry was not idempotent: %s", r.Raw)
	}
	if r := post(testutil.Batch("session-0001", 1, 1, 10, now.Add(-10*time.Second), protocol.SourceNativeUDP)); r.JSON["accepted"] != 10.0 {
		t.Fatal(r.Raw)
	}
	if seq() != 20 {
		t.Fatalf("an old batch replaced the live state: %d", seq())
	}
	// A later session wins even though its clock is an hour behind.
	late := testutil.Batch("session-0002", 2, 1, 3, now.Add(-time.Hour), protocol.SourceNativeUDP)
	late.SentAt = now.Add(-time.Hour)
	post(late)
	live, _ := e.App.FindFirstRecordByData("live_vehicle_states", "agent", agent.ID)
	if live.GetInt("ordinal") != 2 || time.Since(live.GetDateTime("observedAt").Time()).Abs() > 5*time.Second {
		t.Fatalf("clock skew was not corrected: %v", live.GetDateTime("observedAt"))
	}
	post(testutil.Batch("session-0001", 1, 21, 5, now, protocol.SourceNativeUDP))
	if live, _ = e.App.FindFirstRecordByData("live_vehicle_states", "agent", agent.ID); live.GetInt("ordinal") != 2 {
		t.Fatal("a replayed older session replaced the live state")
	}

	// Trips are the same no matter how often and in which order the data arrived.
	e.Jobs.Rollup(now)
	first, err := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
	if err != nil {
		t.Fatal(err)
	}
	// 25 points at 20 m/s; the third batch overlaps in time with the second one.
	if d := jsonNumber(t, first, "distanceM"); d < 380 || d > 500 {
		t.Fatalf("distance %v", d)
	}
	post(second)
	e.Jobs.Rollup(now)
	again, _ := e.App.FindRecordById("trips", first.Id)
	if again.GetString("distanceM") != first.GetString("distanceM") || again.GetString("updated") != first.GetString("updated") {
		t.Fatal("a duplicate batch changed the trip")
	}

	for name, mutate := range map[string]func(*protocol.Batch){
		"schema":  func(b *protocol.Batch) { b.SchemaVersion = 99 },
		"empty":   func(b *protocol.Batch) { b.Samples = nil },
		"ordinal": func(b *protocol.Batch) { b.SessionOrdinal = 7 },
	} {
		b := testutil.Batch("session-0002", 2, 50, 1, now, protocol.SourceNativeUDP)
		mutate(b)
		if r := e.Call("POST", api+"/agents/telemetry", agent.Token, b); r.Status != 400 || r.JSON["requestId"] == "" {
			t.Errorf("%s: %d %s", name, r.Status, r.Raw)
		}
	}
	bad := testutil.Batch("session-0003", 3, 1, 3, now, protocol.SourceNativeUDP) // a session with a correct clock
	bad.Samples[0].SpeedKmh = protocol.Ptr(-5.0)
	bad.Samples[1].CapturedAt = now.Add(48 * time.Hour)
	if r := post(bad); r.JSON["rejected"] != 2.0 || r.JSON["accepted"] != 1.0 {
		t.Errorf("%s", r.Raw)
	}
	if r := e.Call("POST", api+"/agents/telemetry", agent.Token, []byte(`{"schemaVersion":1,"company":"x"}`)); r.Status != 400 {
		t.Errorf("unknown fields must be rejected: %d", r.Status)
	}
	if r := e.Call("POST", api+"/agents/telemetry", agent.Token, []byte(`{"batchId":"`+strings.Repeat("a", protocol.MaxBatchBytes)+`"}`)); r.Status != 413 {
		t.Errorf("an oversized body was not rejected: %d", r.Status)
	}
}

func TestDemoAndRealDataNeverMix(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	for _, demo := range []bool{true, false} {
		company := e.Company(owner, "Org", demo)
		if n := total(t, e.Must(200, "GET", records("vehicles")+"?filter="+url.QueryEscape("company='"+company+"'"), owner.Token, nil)); (n > 0) != demo {
			t.Errorf("demo=%t: %d prepared vehicles", demo, n)
		}
		agent := e.Pair(company, owner)
		allowed, denied := protocol.SourceNativeUDP, protocol.SourceSynthetic
		if demo {
			allowed, denied = denied, allowed
		}
		e.Must(422, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 1, time.Now(), denied))
		e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 1, time.Now(), allowed))
	}
}

func TestLocationSharingOff(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 5, time.Now(), protocol.SourceNativeUDP))
	position := func() string {
		r, err := e.App.FindFirstRecordByData("live_vehicle_states", "agent", agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		return r.GetString("position")
	}
	if !strings.Contains(position(), `"x":100`) {
		t.Fatalf("position %q", position())
	}
	e.Must(204, "POST", api+"/members/share", owner.Token, map[string]any{"company": company, "shareLocation": false})
	if position() != "null" {
		t.Fatalf("the current position was not removed: %q", position())
	}
	hidden := testutil.Batch("session-0002", 2, 1, 60, time.Now(), protocol.SourceNativeUDP)
	hidden.SchemaVersion = protocol.SchemaVersion
	for i := range hidden.Samples {
		hidden.Samples[i].HeadingDeg, hidden.Samples[i].Motion = protocol.Ptr(90.0), &protocol.Motion{ForwardMs: 20, YawDegS: 3}
	}
	r := e.Must(200, "POST", api+"/agents/telemetry", agent.Token, hidden)
	if r.JSON["positionWithheld"] != true || position() != "null" {
		t.Fatalf("%s %q", r.Raw, position())
	}
	e.Jobs.Rollup(time.Now())
	var leaked int
	err := e.App.DB().NewQuery(`SELECT (SELECT COUNT(*) FROM telemetry_samples t JOIN sessions s ON s.id = t.session WHERE s.ordinal = 2 AND json_extract(t.data, '$.position') IS NOT NULL)
		+ (SELECT COUNT(*) FROM trip_breadcrumbs WHERE position != 'null')
		+ (SELECT COUNT(*) FROM telemetry_samples WHERE data LIKE '%"motion":{%' OR data LIKE '%"headingDeg":9%')
		+ (SELECT COUNT(*) FROM trip_breadcrumbs WHERE metrics LIKE '%motion%' OR metrics LIKE '%headingDeg%')
		+ (SELECT COUNT(*) FROM live_vehicle_states WHERE metrics LIKE '%"motion":{%')`).Row(&leaked)
	if err != nil || leaked != 0 {
		t.Fatalf("%d stored positions, %v", leaked, err)
	}
	trip, err := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
	if err != nil || trip.GetString("distanceMethod") != "speed_estimate" {
		t.Fatalf("the trip must still exist with an estimated distance: %v", err)
	}
}

func TestTripLifecycleAndPurge(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	now := time.Now().UTC()
	b := testutil.Batch("session-0001", 1, 1, 120, now, protocol.SourceNativeUDP)
	for i := range b.Samples { // a source without fuel data
		b.Samples[i].FuelL, b.Samples[i].FuelPercent = nil, nil
	}
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b)
	e.Jobs.Rollup(now)
	trip := func() (string, string) {
		r, err := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
		if err != nil {
			return "", ""
		}
		return r.Id, r.GetString("state")
	}
	id, state := trip()
	if state != "active" {
		t.Fatalf("state %q", state)
	}
	r := e.Must(200, "GET", records("trips")+"/"+id, owner.Token, nil)
	if v, ok := r.JSON["fuelUsedL"]; !ok || v != nil || r.JSON["earnings"] != nil {
		t.Fatalf("unknown values must be null: %s", r.Raw)
	}
	e.Must(204, "PATCH", api+"/trips/"+id, owner.Token, map[string]any{"earnings": 1500, "notes": "=1+1"})
	e.Must(400, "PATCH", api+"/trips/"+id, owner.Token, map[string]any{"distanceM": 5})

	end := &protocol.Batch{SchemaVersion: 1, BatchID: "batch-end-01", AgentSessionID: "session-0001", SessionOrdinal: 1, SentAt: time.Now(), SessionEnded: true}
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, end)
	e.Jobs.Rollup(now)
	if _, state = trip(); state != "completed" {
		t.Fatalf("state %q", state)
	}
	r = e.Must(200, "GET", records("trips")+"/"+id, owner.Token, nil)
	if r.JSON["earnings"] != 1500.0 || r.JSON["distanceM"] != 2380.0 {
		t.Fatalf("%s", r.Raw)
	}
	track := e.Must(200, "GET", api+"/trips/"+id+"/track", owner.Token, nil)
	if n := len(track.JSON["points"].([]any)); n < 20 || n > 30 {
		t.Fatalf("%d track points", n)
	}
	span := "?company=" + company + "&from=" + now.Add(-time.Hour).Format(time.RFC3339) + "&to=" + now.Add(time.Hour).Format(time.RFC3339)
	csv := e.Must(200, "GET", api+"/trips/export"+span, owner.Token, nil)
	if !strings.Contains(csv.Raw, "'=1+1") || !strings.Contains(csv.Raw, "2380,position") {
		t.Fatalf("%s", csv.Raw)
	}
	sum := e.Must(200, "GET", api+"/analytics/summary"+span, owner.Token, nil).JSON["total"].(map[string]any)
	if fuel := sum["fuelUsedL"].(map[string]any); fuel["total"] != nil || fuel["trips"] != 0.0 {
		t.Fatalf("unknown fuel was summed up: %v", sum)
	}

	// Samples stay until they are old and processed, then the summary survives them.
	if err := e.Jobs.Purge(now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.App.CountRecords("telemetry_samples"); n != 120 {
		t.Fatalf("purged too early: %d", n)
	}
	if err := e.Jobs.Purge(now.Add(25 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.App.CountRecords("telemetry_samples"); n != 0 {
		t.Fatalf("%d samples left", n)
	}
	e.Jobs.Rollup(now)
	if got := e.Must(200, "GET", records("trips")+"/"+id, owner.Token, nil); got.JSON["distanceM"] != 2380.0 {
		t.Fatalf("the trip changed after the purge: %s", got.Raw)
	}
	if err := e.Jobs.Purge(now.Add(31 * 24 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if r := e.Must(200, "GET", api+"/trips/"+id+"/track", owner.Token, nil); r.JSON["pointsExpired"] != true {
		t.Fatalf("%s", r.Raw)
	}
}

// Tyre wear and everything else can be looked up after the detailed samples are gone.
func TestHistoryKeepsEveryValue(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	now := time.Now().UTC()
	raw, err := os.ReadFile("../../web/src/testdata/samples.json")
	if err != nil {
		t.Fatal(err)
	}
	var complete []protocol.Sample
	if err := json.Unmarshal(raw, &complete); err != nil {
		t.Fatal(err)
	}
	b := testutil.Batch("session-0001", 1, 1, 101, now, protocol.SourceNativeUDP)
	b.SchemaVersion, b.SessionEnded = protocol.SchemaVersion, true
	for i := range b.Samples {
		s := complete[0]
		s.Sequence, s.CapturedAt, s.Position, s.Paused, s.SpeedKmh = b.Samples[i].Sequence, b.Samples[i].CapturedAt, b.Samples[i].Position, protocol.Ptr(false), protocol.Ptr(72.0)
		s.Wheels = append([]protocol.Wheel(nil), s.Wheels...)
		s.Wheels[2].Damage = 0.2 + 0.001*float64(i)
		b.Samples[i] = s
	}
	if r := e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b); r.JSON["accepted"] != 101.0 {
		t.Fatalf("%s", r.Raw)
	}
	e.Jobs.Rollup(now)
	if err := e.Jobs.Purge(now.Add(25 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	trips, err := e.App.FindAllRecords("trips")
	if err != nil || len(trips) != 1 {
		t.Fatalf("%d trips, %v", len(trips), err)
	}
	var c drive.Condition
	if err := trips[0].UnmarshalJSONField("condition", &c); err != nil || len(c.Wheels) != 4 || c.Wheels[2].Start != 0.2 || math.Abs(c.Wheels[2].End-0.3) > 1e-9 || *c.MaxBrakeC != 210 {
		t.Fatalf("%+v %v", c, err)
	}
	track := e.Must(200, "GET", api+"/trips/"+trips[0].Id+"/track", owner.Token, nil)
	points := track.JSON["points"].([]any)
	got := points[len(points)-1].(map[string]any)["metrics"].(map[string]any)
	var want map[string]any
	last, _ := json.Marshal(b.Samples[100])
	_ = json.Unmarshal(last, &want)
	for k, v := range want {
		if v == nil || slices.Contains([]string{"sequence", "capturedAt", "source", "protocolVersion", "vehicleRef", "position", "isDriving"}, k) {
			delete(want, k) // unknown values are left out
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the history differs from the sample:\n%v\n%v", got, want)
	}
	span := "?company=" + company + "&from=" + now.Add(-time.Hour).Format(time.RFC3339) + "&to=" + now.Add(time.Hour).Format(time.RFC3339)
	if csv := e.Must(200, "GET", api+"/trips/export"+span, owner.Token, nil); !strings.Contains(csv.Raw, ",20,30,4,4,91.3,81,210") {
		t.Fatalf("%s", csv.Raw)
	}
}

func TestDeletedTripIsNotRecreated(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	now := time.Now().UTC()
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 60, now.Add(-10*time.Minute), protocol.SourceNativeUDP))
	e.Jobs.Rollup(now)
	r, err := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
	if err != nil {
		t.Fatal(err)
	}
	e.Must(204, "DELETE", records("trips")+"/"+r.Id, owner.Token, nil)
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 61, 60, now, protocol.SourceNativeUDP))
	e.Jobs.Rollup(now)
	trips, _ := e.App.FindRecordsByFilter("trips", "company = {:c}", "", 0, 0, dbx.Params{"c": company})
	if len(trips) != 1 || trips[0].GetInt("tripIndex") != 1 || trips[0].GetInt("startSequence") != 61 {
		t.Fatalf("got %d trips", len(trips))
	}
}

func TestAbandonedSessionContinuesAfterReconnect(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	now := time.Now().UTC()
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 60, now.Add(-60*time.Second), protocol.SourceNativeUDP))
	e.Jobs.Rollup(now.Add(20 * time.Minute)) // the agent has been offline for a while
	r, err := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
	if err != nil || r.GetString("state") != "completed" {
		t.Fatalf("%v", err)
	}
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 61, 60, now, protocol.SourceNativeUDP))
	e.Jobs.Rollup(now)
	trips, _ := e.App.FindRecordsByFilter("trips", "company = {:c}", "", 0, 0, dbx.Params{"c": company})
	if len(trips) != 1 || trips[0].GetString("state") != "active" || jsonNumber(t, trips[0], "distanceM") != 2380 {
		t.Fatalf("one drive became %d trips", len(trips))
	}
}

func TestVehicleLinking(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	vehicle := e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": company, "label": "My truck", "type": "truck", "driverType": "self"}).JSON["id"].(string)
	session := func(sid string, ordinal int64, gameID string) (id, linked string) {
		b := testutil.Batch(sid, ordinal, 1, 2, time.Now(), protocol.SourceNativeUDP)
		for i := range b.Samples {
			b.Samples[i].VehicleRef.GameID = gameID
		}
		e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b)
		r, err := e.App.FindFirstRecordByData("sessions", "agentSessionId", sid)
		if err != nil {
			t.Fatal(err)
		}
		return r.Id, r.GetString("vehicle")
	}
	id, linked := session("session-0001", 1, "4711")
	if linked != "" {
		t.Fatal("a vehicle was guessed")
	}
	link := func(status int, user testutil.User, session string, body map[string]any) testutil.Response {
		t.Helper()
		return e.Must(status, "POST", api+"/sessions/"+session+"/vehicle", user.Token, body)
	}
	link(200, owner, id, map[string]any{"vehicleId": vehicle, "remember": true})
	if _, linked = session("session-0002", 2, "4711"); linked != vehicle {
		t.Fatal("the remembered vehicle was not applied")
	}
	if _, linked = session("session-0003", 3, "4712"); linked != "" {
		t.Fatal("another vehicle of the same model was assumed to be the same one")
	}
	link(200, owner, id, map[string]any{"vehicleId": vehicle, "remember": false})
	if _, linked = session("session-0004", 4, "4711"); linked != "" {
		t.Fatal("the link was not forgotten")
	}
}

// Two players can have a vehicle with the same number, so a number counts for one driver.
func TestVehicleNumbersBelongToOneDriver(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend := e.User("owner"), e.User("friend")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, friend, "dispatcher")
	pcs := map[string]testutil.Agent{"owner": e.Pair(company, owner), "friend": e.Pair(company, friend)}
	create := func(label string) string {
		return e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": company, "label": label, "type": "truck", "driverType": "self"}).JSON["id"].(string)
	}
	n := int64(0)
	drive := func(who, id string) (session, vehicle string) {
		t.Helper()
		n++
		sid := "session-000" + strconv.FormatInt(n, 10)
		b := testutil.Batch(sid, n, 1, 2, time.Now(), protocol.SourceNativeUDP)
		for i := range b.Samples {
			b.Samples[i].VehicleRef.GameID = id
		}
		e.Must(200, "POST", api+"/agents/telemetry", pcs[who].Token, b)
		r, err := e.App.FindFirstRecordByData("sessions", "agentSessionId", sid)
		if err != nil {
			t.Fatal(err)
		}
		return r.Id, r.GetString("vehicle")
	}
	first, second, rented := create("First"), create("Second"), create("Rented")
	for id, vehicle := range map[string]string{"10": first, "11": second, "-6": rented} {
		s, _ := drive("owner", id)
		e.Must(200, "POST", api+"/sessions/"+s+"/vehicle", owner.Token, map[string]any{"vehicleId": vehicle, "remember": true})
	}
	for id, want := range map[string]string{"10": first, "11": second, "12": "", "-6": rented, "-1": rented, "0": rented} {
		if _, got := drive("owner", id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	if _, got := drive("friend", "10"); got != "" {
		t.Error("the number of another player's vehicle was used")
	}
}

// Zero and negative IDs belong to vehicles without an owner and say nothing. The driver's
// choice for the model has to be kept anyway.
func TestVehicleWithoutNumber(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend := e.User("owner"), e.User("friend")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, friend, "viewer")
	pcs := map[string]testutil.Agent{"owner": e.Pair(company, owner), "friend": e.Pair(company, friend)}
	truck := e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": company, "label": "My Semi", "type": "truck", "driverType": "self"}).JSON["id"].(string)
	other := e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": company, "label": "Other Semi", "type": "truck", "driverType": "self"}).JSON["id"].(string)
	n := int64(0)
	drive := func(who, key string) string {
		t.Helper()
		n++
		sid := "session-000" + strconv.FormatInt(n, 10)
		b := testutil.Batch(sid, n, 1, 60, time.Now().Add(-time.Duration(20-n)*time.Minute), protocol.SourceNativeUDP)
		b.SessionEnded = true
		for i := range b.Samples {
			b.Samples[i].VehicleRef = &protocol.VehicleRef{Key: key, Name: key, GameID: "-6"}
		}
		e.Must(200, "POST", api+"/agents/telemetry", pcs[who].Token, b)
		e.Jobs.Rollup(time.Now().UTC())
		return sid
	}
	of := func(sid string) (id, session, trip string) {
		t.Helper()
		r, err := e.App.FindFirstRecordByData("sessions", "agentSessionId", sid)
		if err != nil {
			t.Fatal(err)
		}
		x, err := e.App.FindFirstRecordByData("trips", "session", r.Id)
		if err != nil {
			t.Fatal(err)
		}
		return r.Id, r.GetString("vehicle"), x.GetString("vehicle")
	}
	check := func(sid, want, why string) {
		t.Helper()
		if _, s, trip := of(sid); s != want || trip != want {
			t.Fatalf("%s: session %q, trip %q, want %q", why, s, trip, want)
		}
	}
	first, foreign, second, bus := drive("owner", "Long_Hauler"), drive("friend", "Long_Hauler"), drive("owner", "Long_Hauler"), drive("owner", "City_Bus")
	id, _, _ := of(second)
	if r := e.Must(200, "POST", api+"/sessions/"+id+"/vehicle", owner.Token, map[string]any{"vehicleId": truck, "remember": true}); r.JSON["sessions"] != 2.0 {
		t.Fatalf("%s", r.Raw)
	}
	check(second, truck, "this drive")
	check(first, truck, "an earlier drive of the same driver")
	check(foreign, "", "the drive of somebody else")
	check(bus, "", "another model")
	check(drive("owner", "Long_Hauler"), truck, "the next drive")
	check(drive("friend", "Long_Hauler"), "", "the next drive of somebody else")

	// A viewer decides about the own drives without being allowed to edit the fleet.
	id, _, _ = of(foreign)
	e.Must(200, "POST", api+"/sessions/"+id+"/vehicle", friend.Token, map[string]any{"vehicleId": other, "remember": true})
	check(drive("friend", "Long_Hauler"), other, "the choice of the viewer")
	check(drive("owner", "Long_Hauler"), truck, "both choices stay apart")
	id, _, _ = of(first)
	e.Must(403, "POST", api+"/sessions/"+id+"/vehicle", friend.Token, map[string]any{"vehicleId": other, "remember": true})

	// Unlinking works and is remembered as well.
	id, _, _ = of(second)
	e.Must(200, "POST", api+"/sessions/"+id+"/vehicle", owner.Token, map[string]any{"vehicleId": "", "remember": false})
	check(second, "", "after unlinking")
	check(drive("owner", "Long_Hauler"), "", "a drive after unlinking")
	if count, _ := e.App.CountRecords("vehicle_links", dbx.HashExp{"company": company}); count != 1 {
		t.Fatalf("%d links", count)
	}
}

func TestAlertsAreDeduplicated(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	b := testutil.Batch("session-0001", 1, 1, 1, time.Now(), protocol.SourceNativeUDP)
	b.Samples[0].FuelPercent = protocol.Ptr(8.0)
	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b)
	for range 3 {
		if err := e.Jobs.Alerts(t.Context(), time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
	}
	r := e.Must(200, "GET", records("notifications"), owner.Token, nil)
	if total(t, r) != 1 || !strings.Contains(r.Raw, "low_fuel") {
		t.Fatalf("%s", r.Raw)
	}
	e.Must(204, "POST", api+"/notifications/read", owner.Token, map[string]any{"company": company})
	if r = e.Must(200, "GET", records("notifications"), owner.Token, nil); strings.Contains(r.Raw, `"readAt":""`) {
		t.Fatal("still unread")
	}
}

func TestDiscordConfiguration(t *testing.T) {
	t.Parallel()
	hook := "https://discord.com/api/webhooks/123456789012345678/" + strings.Repeat("a", 68)
	for _, bad := range []string{"http://discord.com/api/webhooks/123456/" + strings.Repeat("a", 68), "https://127.0.0.1/api/webhooks/123456/" + strings.Repeat("a", 68),
		"https://discord.com.evil.test/api/webhooks/123456/" + strings.Repeat("a", 68), "https://user@discord.com/api/webhooks/123456/" + strings.Repeat("a", 68),
		"https://discord.com:8080/api/webhooks/123456/" + strings.Repeat("a", 68), "https://discord.com/api/users/@me", ""} {
		if integrations.ValidateWebhook(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	noKey := testutil.New(t, nil)
	owner := noKey.User("owner")
	company := noKey.Company(owner, "Org", false)
	noKey.Must(503, "POST", api+"/integrations/discord", owner.Token, map[string]any{"company": company, "enabled": true, "webhookUrl": hook})

	e := testutil.New(t, func(c *kit.Config) { c.EncryptionKey = []byte(strings.Repeat("k", 32)) })
	owner = e.User("owner")
	company = e.Company(owner, "Org", false)
	e.Must(400, "POST", api+"/integrations/discord", owner.Token, map[string]any{"company": company, "enabled": true, "webhookUrl": "https://10.0.0.1/x"})
	e.Must(204, "POST", api+"/integrations/discord", owner.Token, map[string]any{"company": company, "enabled": true, "webhookUrl": hook})
	rec, err := e.App.FindFirstRecordByData("integration_configs", "company", company)
	if err != nil || strings.Contains(rec.GetString("secret"), "discord") {
		t.Fatalf("the webhook is not encrypted: %v", err)
	}
	if plain, err := kit.Open([]byte(strings.Repeat("k", 32)), rec.GetString("secret"), "discord:"+company); err != nil || plain != hook {
		t.Fatal("the webhook cannot be decrypted")
	}
	if _, err := kit.Open([]byte(strings.Repeat("k", 32)), rec.GetString("secret"), "discord:other"); err == nil {
		t.Fatal("a secret can be moved to another company")
	}
	if r := e.Must(200, "GET", api+"/integrations/discord?company="+company, owner.Token, nil); strings.Contains(r.Raw, "webhooks") || r.JSON["enabled"] != true {
		t.Fatalf("%s", r.Raw)
	}
}

func TestCompanyDeletion(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f, keep := populate(e, owner, "Doomed"), populate(e, owner, "Kept")
	e.Must(400, "POST", api+"/companies/"+f.company+"/delete", owner.Token, map[string]any{"confirmName": "doomed"})
	e.Must(204, "POST", api+"/companies/"+f.company+"/delete", owner.Token, map[string]any{"confirmName": "Doomed"})
	for _, c := range []string{"memberships", "agents", "vehicles", "sessions", "telemetry_samples", "trips", "trip_breadcrumbs", "routes", "route_stops", "worlds", "vehicle_links", "orders", "handlings", "challenges", "challenge_runs", "cb_messages",
		"live_vehicle_states", "audit_events", "invitations", "pairing_codes", "map_datasets", "route_graphs", "driven_roads"} {
		if n, _ := e.App.CountRecords(c, dbx.HashExp{"company": f.company}); n != 0 {
			t.Errorf("%d %s left", n, c)
		}
		if n, _ := e.App.CountRecords(c, dbx.HashExp{"company": keep.company}); n == 0 {
			t.Errorf("%s of another company were deleted", c)
		}
	}
	if n, _ := e.App.CountRecords("agent_credentials"); n != 1 {
		t.Errorf("%d credentials left", n)
	}
}

func TestRouteSaveIsAtomicAndDetectsConflicts(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	body := map[string]any{"company": company, "name": "Line", "type": "bus", "status": "draft", "loop": true,
		"stops": []any{map[string]any{"x": 1, "y": 1}, map[string]any{"x": 2, "y": 2}, map[string]any{"x": 3, "y": 3}}}
	saved := e.Must(200, "POST", api+"/routes/save", owner.Token, body)
	body["id"], body["updated"] = saved.JSON["id"], saved.JSON["updated"]
	body["stops"] = []any{map[string]any{"x": 3, "y": 3}, map[string]any{"x": 1, "y": 1}}
	time.Sleep(5 * time.Millisecond)
	e.Must(200, "POST", api+"/routes/save", owner.Token, body)
	e.Must(409, "POST", api+"/routes/save", owner.Token, body)
	r := e.Must(200, "GET", records("route_stops")+"?sort=order", owner.Token, nil)
	if items := r.JSON["items"].([]any); len(items) != 2 || items[0].(map[string]any)["x"] != 3.0 {
		t.Fatalf("%s", r.Raw)
	}
	body["updated"] = ""
	body["stops"] = []any{map[string]any{"x": 1, "y": 1, "point": "doesnotexist000"}}
	if r := e.Call("POST", api+"/routes/save", owner.Token, body); r.Status != 400 {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	if n, _ := e.App.CountRecords("route_stops"); n != 2 {
		t.Fatalf("a failed save changed the stops: %d", n)
	}
}

func TestDrivenRoadsDrawTheMap(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend := e.User("owner"), e.User("friend")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, friend, "viewer")
	agent := e.Pair(company, friend)
	now := time.Now().UTC()
	send := func(sid string, ordinal, from int64, n int, ago time.Duration) {
		e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch(sid, ordinal, from, n, now.Add(-ago), protocol.SourceNativeUDP))
		e.Jobs.Rollup(now)
	}
	roads := func(after string) (float64, int) {
		r := e.Must(200, "GET", api+"/map/driven?company="+company+"&after="+after, owner.Token, nil)
		return r.JSON["cursor"].(float64), len(r.JSON["lines"].([]any)) / 4
	}
	send("session-0001", 1, 1, 60, 10*time.Second) // 59 s at 20 m/s
	cursor, n := roads("")
	if n < 110 || n > 125 {
		t.Fatalf("%d pieces for 1180 m", n)
	}
	send("session-0001", 1, 61, 10, 0) // the drive goes on
	next, added := roads(strconv.Itoa(int(cursor)))
	if added < 18 || added > 22 {
		t.Fatalf("%d new pieces for 200 m", added)
	}
	send("session-0002", 2, 1, 70, 0) // the same road again
	if _, again := roads(strconv.Itoa(int(next))); again != 0 {
		t.Fatalf("the same road added %d pieces", again)
	}
	e.Must(204, "POST", api+"/members/share", friend.Token, map[string]any{"company": company, "shareLocation": false})
	send("session-0003", 3, 500, 60, 0)
	if _, hidden := roads(strconv.Itoa(int(next))); hidden != 0 {
		t.Fatal("a hidden drive appeared on the map")
	}
	e.Must(400, "GET", api+"/map/driven?company="+company+"&after=x", owner.Token, nil)
	e.Must(204, "POST", api+"/map/driven/clear", owner.Token, map[string]any{"company": company})
	if _, left := roads(""); left != 0 {
		t.Fatal("the map was not cleared")
	}
}

// An installation of version 0.1.0 keeps its trips, and its recent drives are drawn.
func TestUpgradeDrawsExistingDrives(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f := populate(e, owner, "Org")
	e.Must(204, "PATCH", api+"/trips/"+f.ids["trips"], owner.Token, map[string]any{"earnings": 700})
	migrations := core.NewMigrationsRunner(e.App, core.AppMigrations)
	if _, err := migrations.Down(8); err != nil { // back to version 0.1.0
		t.Fatal(err)
	}
	if _, err := e.App.FindCollectionByNameOrId("driven_roads"); err == nil {
		t.Fatal("the collection still exists")
	}
	if _, err := migrations.Up(); err != nil {
		t.Fatal(err)
	}
	e.Jobs.Rollup(time.Now().UTC())
	if n, _ := e.App.CountRecords("driven_roads"); n < 100 {
		t.Fatalf("%d pieces", n)
	}
	r := e.Must(200, "GET", records("trips"), owner.Token, nil)
	if total(t, r) != 2 || !strings.Contains(r.Raw, `"earnings":700`) || !strings.Contains(r.Raw, `"vehicle":"`+f.ids["vehicles"]+`"`) || !strings.Contains(r.Raw, f.ids["trips"]) {
		t.Fatalf("the trip changed: %s", r.Raw)
	}
}

// Version 0.3.0 kept the number at the vehicle. The link stays for its drivers only.
func TestUpgradeKeepsVehicleLinks(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f := populate(e, owner, "Org")
	migrations := core.NewMigrationsRunner(e.App, core.AppMigrations)
	if _, err := migrations.Down(4); err != nil { // back to version 0.3.0
		t.Fatal(err)
	}
	v, err := e.App.FindRecordById("vehicles", f.ids["vehicles"])
	if err != nil {
		t.Fatal(err)
	}
	v.Load(map[string]any{"gameVehicleKey": "FixtureTruck", "gameVehicleId": "4711", "autoLink": true})
	if err := e.App.Save(v); err != nil {
		t.Fatal(err)
	}
	if _, err := e.App.DB().Update("sessions", dbx.Params{"vehicle": v.Id, "vehicleRef": `{"key":"FixtureTruck","name":"Fixture Truck","gameId":"4711"}`}, dbx.HashExp{"id": f.ids["sessions"]}).Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Up(); err != nil {
		t.Fatal(err)
	}
	links, err := e.App.FindAllRecords("vehicle_links", dbx.HashExp{"company": f.company, "gameVehicleId": "4711"})
	if err != nil || len(links) != 1 || links[0].GetString("vehicle") != v.Id || links[0].GetString("user") != owner.ID || links[0].GetString("gameVehicleKey") != "FixtureTruck" {
		t.Fatalf("%v %v", links, err)
	}
}

// The Windows app records without a connection and uploads weeks later, in several parts.
func TestLateUploadOfOfflineDrives(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Org", false)
	agent := e.Pair(company, owner)
	now := time.Now().UTC()
	then := now.Add(-20 * 24 * time.Hour)
	send := func(b *protocol.Batch) testutil.Response {
		return e.Must(200, "POST", api+"/agents/telemetry", agent.Token, b)
	}
	send(testutil.Batch("session-0009", 9, 1, 5, now, protocol.SourceNativeUDP)) // the current drive comes first
	if r := send(testutil.Batch("session-0001", 1, 1, 60, then, protocol.SourceNativeUDP)); r.JSON["accepted"] != 60.0 {
		t.Fatalf("%s", r.Raw)
	}
	live, _ := e.App.FindFirstRecordByData("live_vehicle_states", "agent", agent.ID)
	if live.GetInt("ordinal") != 9 {
		t.Fatal("an old drive replaced the live state")
	}
	e.Jobs.Rollup(now)
	e.Jobs.Rollup(now.Add(20 * time.Minute)) // the connection was lost, the session timed out
	if err := e.Jobs.Purge(now.Add(30 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	rest := testutil.Batch("session-0001", 1, 61, 60, then.Add(60*time.Second), protocol.SourceNativeUDP)
	rest.SessionEnded = true
	if r := send(rest); r.JSON["accepted"] != 60.0 {
		t.Fatalf("the second part was lost: %s", r.Raw)
	}
	e.Jobs.Rollup(now)
	trip, err := e.App.FindFirstRecordByFilter("trips", "company = {:c} && endedAt < {:t}", dbx.Params{"c": company, "t": now.Add(-24 * time.Hour).Format("2006-01-02 15:04:05.000Z")})
	if err != nil || jsonNumber(t, trip, "distanceM") != 2380 || trip.GetString("state") != "completed" {
		t.Fatalf("%v", err)
	}
	if r := send(testutil.Batch("session-0002", 2, 1, 3, now.Add(-31*24*time.Hour), protocol.SourceNativeUDP)); r.JSON["rejected"] != 3.0 {
		t.Fatalf("too old drives must be refused: %s", r.Raw)
	}
}

func TestTeamViewOfTheApp(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend, stranger := e.User("owner"), e.User("friend"), e.User("stranger")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, friend, "viewer")
	mine, theirs := e.Pair(company, owner), e.Pair(company, friend)
	foreign := e.Pair(e.Company(stranger, "Other", false), stranger)
	b := testutil.Batch("session-0001", 1, 1, 30, time.Now(), protocol.SourceNativeUDP)
	b.SchemaVersion = 1 // an agent of version 0.1.0
	e.Must(200, "POST", api+"/agents/telemetry", theirs.Token, b)
	e.Jobs.Rollup(time.Now().UTC())
	r := e.Must(200, "GET", api+"/agents/team", mine.Token, nil)
	members := r.JSON["members"].([]any)
	if len(members) != 1 || members[0].(map[string]any)["name"] != "friend" || members[0].(map[string]any)["own"] != false || r.JSON["company"] != "Org" ||
		strings.Contains(r.Raw, "@example.test") {
		t.Fatalf("%s", r.Raw)
	}
	if r := e.Must(200, "GET", api+"/agents/driven", mine.Token, nil); len(r.JSON["lines"].([]any)) < 200 {
		t.Fatalf("%s", r.Raw)
	}
	if r := e.Must(200, "GET", api+"/agents/team", foreign.Token, nil); len(r.JSON["members"].([]any)) != 0 {
		t.Fatalf("another organization is visible: %s", r.Raw)
	}
	if r := e.Must(200, "GET", api+"/agents/driven", foreign.Token, nil); len(r.JSON["lines"].([]any)) != 0 {
		t.Fatal("roads of another organization are visible")
	}
	for _, path := range []string{"/agents/team", "/agents/driven"} {
		e.Must(401, "GET", api+path, "", nil)
		e.Must(401, "GET", api+path, owner.Token, nil)
	}
}
