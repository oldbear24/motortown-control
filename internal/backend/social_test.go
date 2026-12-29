package backend_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// challenge is on the way of the drives that testutil.Batch makes: 20 m/s along X.
func challenge(company string, change map[string]any) map[string]any {
	c := map[string]any{"company": company, "name": "Straight", "start": map[string]any{"x": 300, "y": 10}, "end": map[string]any{"x": 900, "y": 10}}
	for k, v := range change {
		c[k] = v
	}
	return c
}

func TestEarnings(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr := e.User("owner"), e.User("petr")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	pc := e.Pair(company, petr)
	world := smallWorld("Island")
	world.Sites[0].Name, world.Sites[0].X, world.Sites[0].Y = "North Mine", 0, 0
	world.Sites[1].Name, world.Sites[1].X, world.Sites[1].Y = "Ore Ramp", 3000, 0
	e.Must(201, "POST", api+"/worlds/import?company="+company, owner.Token, worldFile(t, world))
	id := e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{order(nil)}}).JSON["ids"].([]any)[0].(string)
	e.Must(204, "POST", api+"/orders/"+id+"/take", petr.Token, nil)
	if _, err := e.App.DB().Update("orders", dbx.Params{"takenAt": time.Now().UTC().Add(-3 * time.Hour).Format("2006-01-02 15:04:05.000Z")}, dbx.HashExp{"id": id}).Execute(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for n, pay := range []int64{4000, 6000, -1} { // the last drive hides the balance
		b := haul("session-000"+string(rune('1'+n)), int64(n+1), now.Add(-time.Duration(60-20*n)*time.Minute), 7000, 0)
		unloading := 0
		for i := range b.Samples {
			if i > 20 && *b.Samples[i].TrailerCargoWeightKg < 7000 && unloading == 0 {
				unloading = i
			}
			money := int64(50_000)
			if i > 30 {
				money -= 104 // a toll on the way
			}
			if unloading > 0 && i >= unloading+2 {
				money += pay
			}
			if pay >= 0 {
				b.Samples[i].MoneyBalance = &money
			}
		}
		e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
		e.Jobs.Rollup(now)
	}
	r := e.Must(200, "GET", api+"/earnings?company="+company+"&from="+now.Add(-3*time.Hour).Format(time.RFC3339)+"&to="+now.Format(time.RFC3339), petr.Token, nil)
	list := r.JSON["transports"].([]any)
	if len(list) != 1 {
		t.Fatalf("%s %s", r.Raw, e.Jobs.Stats().LastError)
	}
	x := list[0].(map[string]any)
	if x["fromName"] != "North Mine" || x["toName"] != "Ore Ramp" || x["cargoName"] != "Iron Ore" || x["deliveries"] != 3.0 || x["paidTimes"] != 2.0 || x["paid"] != 10_000.0 || x["paidKg"] != 14_000.0 {
		t.Fatalf("%v", x)
	}
	if s := x["seconds"].(float64); s < 300 || s > 400 { // two drives of 3 km at 72 km/h
		t.Fatalf("%v", x)
	}
	if o, _ := e.App.FindRecordById("orders", id); o.GetString("status") != "done" || jsonNumber(t, o, "earned") != 10_000 {
		t.Fatalf("%v", o.PublicExport())
	}
	trip, _ := e.App.FindFirstRecordByFilter("trips", "company = {:c}", dbx.Params{"c": company})
	if s := trip.GetString("stats"); !strings.Contains(s, `"earned":4000`) || !strings.Contains(s, `"spent":104`) {
		t.Fatalf("%s", s)
	}
}

func TestChallenges(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, petr, jana := e.User("owner"), e.User("petr"), e.User("jana")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	e.Join(company, owner, jana, "viewer")
	for name, bad := range map[string]map[string]any{"no name": {"name": " "}, "no start": {"start": nil}, "too far": {"end": map[string]any{"x": 1e9, "y": 0}},
		"lap without a point": {"end": map[string]any{"x": 310, "y": 10}}, "point at the start": {"via": map[string]any{"x": 310, "y": 10}}} {
		if r := e.Call("POST", api+"/challenges", petr.Token, challenge(company, bad)); r.Status != 400 {
			t.Errorf("%s: %d", name, r.Status)
		}
	}
	pcs := map[string]testutil.Agent{"petr": e.Pair(company, petr), "jana": e.Pair(company, jana)}
	now := time.Now().UTC()
	drive := func(who, session string, ordinal int64, factor float64) {
		t.Helper()
		b := testutil.Batch(session, ordinal, 1, 60, now.Add(-time.Duration(30-ordinal)*time.Minute), protocol.SourceNativeUDP)
		b.SessionEnded = true
		first := b.Samples[0].Position.X
		for i := range b.Samples {
			b.Samples[i].Position = &protocol.Position{X: first + 20*factor*float64(i), Y: 20}
			b.Samples[i].SpeedKmh = protocol.Ptr(72 * factor)
		}
		e.Must(200, "POST", api+"/agents/telemetry", pcs[who].Token, b)
		e.Jobs.Rollup(now)
	}
	drive("petr", "session-0001", 1, 1) // before the challenge exists
	id := e.Must(201, "POST", api+"/challenges", petr.Token, challenge(company, nil)).JSON["id"].(string)
	e.Jobs.Rollup(now)
	times := func() (best, recent []any) {
		r := e.Must(200, "GET", api+"/challenges/"+id+"/times", owner.Token, nil)
		return r.JSON["best"].([]any), r.JSON["recent"].([]any)
	}
	best, recent := times()
	if len(best) != 1 || len(recent) != 1 || best[0].(map[string]any)["driver"] != petr.ID {
		t.Fatalf("the earlier drive is missing: %v %s", best, e.Jobs.Stats().LastError)
	}
	slow := best[0].(map[string]any)["seconds"].(float64)
	if slow < 27.4 || slow > 28 { // 600 m less the two circles, at 20 m/s
		t.Fatalf("%.2f s", slow)
	}
	drive("jana", "session-0002", 2, 1.25)
	drive("jana", "session-0003", 3, 1.1)
	best, recent = times()
	first := best[0].(map[string]any)
	if len(best) != 2 || len(recent) != 3 || first["driver"] != jana.ID || first["attempts"] != 2.0 || first["seconds"].(float64) >= slow/1.2 || first["model"] == "" {
		t.Fatalf("%v", best)
	}
	note := e.Must(200, "GET", records("notifications"), petr.Token, nil)
	if total(t, note) != 1 || !strings.Contains(note.Raw, "jana beat your time on Straight: 0:2") {
		t.Fatalf("%s", note.Raw)
	}
	if n := total(t, e.Must(200, "GET", records("notifications"), jana.Token, nil)); n != 0 {
		t.Fatalf("%d messages about the own time", n)
	}
	e.Jobs.Rollup(now)
	if _, recent := times(); len(recent) != 3 {
		t.Fatal("a time was counted twice")
	}
	e.Must(403, "DELETE", api+"/challenges/"+id, jana.Token, nil)
	e.Must(204, "DELETE", api+"/challenges/"+id, petr.Token, nil)
	if n, _ := e.App.CountRecords("challenge_runs"); n != 0 {
		t.Fatal("times are left")
	}
}

func TestNavigationForWebsiteAndApp(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, stranger := e.User("owner"), e.User("stranger")
	company := e.Company(owner, "Org", false)
	pc := e.Pair(company, owner)
	ask := func(status int, path, token string, body map[string]any) testutil.Response {
		t.Helper()
		body["from"] = map[string]any{"x": -100, "y": 20}
		return e.Must(status, "POST", api+path, token, body)
	}
	if r := ask(200, "/agents/navigation", pc.Token, map[string]any{"nearest": "fuel"}); r.JSON["way"] != nil {
		t.Fatalf("%s", r.Raw)
	}
	island := smallWorld("Island")
	island.Roads = []byte(`{"nodes":[{"id":"a","x":-100,"y":0},{"id":"b","x":-100,"y":300},{"id":"c","x":200,"y":300},{"id":"d","x":200,"y":0},{"id":"e","x":-100,"y":900}],"edges":[{"from":"a","to":"b","twoWay":true},{"from":"b","to":"c","twoWay":true},{"from":"c","to":"d","twoWay":true},{"from":"b","to":"e","twoWay":true}]}`)
	e.Must(201, "POST", api+"/worlds/import?company="+company, owner.Token, worldFile(t, island))
	e.Must(200, "POST", records("map_points"), owner.Token, map[string]any{"company": company, "label": "Own pump", "type": "fuel", "x": 200, "y": 30, "source": "manual"})
	to := map[string]any{"to": map[string]any{"x": 200, "y": 30, "label": "Gate"}}
	for _, r := range []testutil.Response{ask(200, "/agents/navigation", pc.Token, to), ask(200, "/navigation", owner.Token, map[string]any{"company": company, "to": to["to"]})} {
		w := r.JSON["way"].(map[string]any)
		turns := w["turns"].([]any)
		if w["road"] != true || w["lengthM"] != 850.0 || w["name"] != "Gate" || len(turns) != 1 || turns[0].(map[string]any)["to"] != "left" || turns[0].(map[string]any)["atM"] != 280.0 {
			t.Fatalf("%s", r.Raw)
		}
	}
	if r := ask(200, "/navigation", owner.Token, map[string]any{"company": company, "nearest": "fuel"}); r.JSON["way"] == nil {
		t.Fatalf("%s", r.Raw)
	}
	for _, bad := range []map[string]any{{}, {"nearest": "beer"}, {"nearest": "fuel", "to": to["to"]}, {"to": map[string]any{"x": 1e9, "y": 0}}} {
		bad["company"] = company
		ask(400, "/navigation", owner.Token, bad)
	}
	ask(401, "/agents/navigation", "", map[string]any{"nearest": "fuel"})
	ask(404, "/navigation", stranger.Token, map[string]any{"company": company, "nearest": "fuel"})
	d := e.Must(200, "POST", api+"/agents/distances", pc.Token, map[string]any{"pairs": []any{[]any{-100, 20, 200, 30}}}).JSON["distances"].([]any)[0].(map[string]any)
	if d["road"] != true || d["m"] != 850.0 {
		t.Fatalf("%v", d)
	}
}

func TestNotificationsOnPhones(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, func(c *kit.Config) { c.EncryptionKey = []byte(strings.Repeat("k", 32)) })
	type call struct{ path, encoding, authorization string }
	calls := make(chan call, 100)
	status := 201
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- call{r.URL.Path, r.Header.Get("Content-Encoding"), r.Header.Get("Authorization")}
		w.WriteHeader(status)
	}))
	t.Cleanup(service.Close)
	e.Jobs.Push.SetClient(service.Client())
	host, _ := url.Parse(service.URL)

	owner, petr, stranger := e.User("owner"), e.User("petr"), e.User("stranger")
	company := e.Company(owner, "Org", false)
	e.Join(company, owner, petr, "viewer")
	info := e.Must(200, "GET", api+"/push", petr.Token, nil)
	if info.JSON["available"] != true || len(info.JSON["publicKey"].(string)) != 87 {
		t.Fatalf("%s", info.Raw)
	}
	e.Must(401, "GET", api+"/push", "", nil)
	device := func(name string, kinds ...string) map[string]any {
		key, _ := ecdh.P256().GenerateKey(rand.Reader)
		return map[string]any{"endpoint": service.URL + "/" + name, "p256dh": base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
			"auth": base64.RawURLEncoding.EncodeToString(make([]byte, 16)), "kinds": kinds}
	}
	e.Must(400, "POST", api+"/push/subscribe", petr.Token, device("petr", "jobs")) // not a known push service
	e.Jobs.Push.Known = func(h string) bool { return h == host.Host }
	e.Must(400, "POST", api+"/push/subscribe", petr.Token, device("petr", "spam"))
	broken := device("petr", "jobs")
	broken["p256dh"] = "AAAA"
	e.Must(400, "POST", api+"/push/subscribe", petr.Token, broken)
	mine := device("petr", "jobs", "friends")
	e.Must(204, "POST", api+"/push/subscribe", petr.Token, mine)
	e.Must(204, "POST", api+"/push/subscribe", petr.Token, mine)
	e.Must(204, "POST", api+"/push/subscribe", owner.Token, device("owner", "records"))
	e.Must(204, "POST", api+"/push/subscribe", stranger.Token, device("stranger", "jobs", "friends"))

	sent := func() []string {
		t.Helper()
		e.Jobs.Push.Flush(t.Context())
		out := []string{}
		for len(calls) > 0 {
			c := <-calls
			if c.encoding != "aes128gcm" || !strings.HasPrefix(c.authorization, "vapid t=") {
				t.Fatalf("%+v", c)
			}
			out = append(out, c.path)
		}
		return out
	}
	expect := func(what string, want ...string) {
		t.Helper()
		if got := sent(); strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("%s: %v, want %v", what, got, want)
		}
	}
	e.Must(204, "POST", api+"/push/test", petr.Token, map[string]any{"endpoint": mine["endpoint"]})
	expect("test", "/petr")
	e.Must(404, "POST", api+"/push/test", stranger.Token, map[string]any{"endpoint": mine["endpoint"]})
	e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{order(nil), order(nil)}})
	expect("new jobs", "/petr") // once for both, not to the author, not to other organizations

	pc := e.Pair(company, owner)
	now := time.Now().UTC()
	drive := func(session string, ordinal int64, at time.Time) {
		e.Must(200, "POST", api+"/agents/telemetry", pc.Token, testutil.Batch(session, ordinal, 1, 3, at, protocol.SourceNativeUDP))
	}
	drive("session-0001", 1, now.Add(-5*time.Hour)) // from the storage of the app
	expect("an old drive")
	drive("session-0002", 2, now)
	expect("a friend starts", "/petr")
	drive("session-0003", 3, now)
	expect("another vehicle on the same evening")

	status = 410 // the browser does not want messages any more
	e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": company, "orders": []any{order(nil)}})
	expect("last try", "/petr")
	if n, _ := e.App.CountRecords("push_subscriptions"); n != 2 {
		t.Fatalf("%d subscriptions", n)
	}
	status = 201
	// The next user of the same browser takes it over, and only the own one can be removed.
	shared := device("shared", "jobs")
	e.Must(204, "POST", api+"/push/subscribe", petr.Token, shared)
	e.Must(204, "POST", api+"/push/subscribe", owner.Token, shared)
	e.Must(204, "POST", api+"/push/unsubscribe", petr.Token, map[string]any{"endpoint": shared["endpoint"]})
	if n, _ := e.App.CountRecords("push_subscriptions", dbx.HashExp{"user": owner.ID}); n != 2 {
		t.Fatalf("%d subscriptions of the owner", n)
	}
	e.Must(204, "POST", api+"/push/unsubscribe", owner.Token, map[string]any{"endpoint": shared["endpoint"]})
	if n, _ := e.App.CountRecords("push_subscriptions", dbx.HashExp{"user": owner.ID}); n != 1 {
		t.Fatalf("%d subscriptions of the owner", n)
	}
}
