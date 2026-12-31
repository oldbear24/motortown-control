package backend_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"
	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const api = kit.Prefix

func records(collection string) string { return "/api/collections/" + collection + "/records" }

// live fills a company with one record in every readable collection.
type fixtureData struct {
	company string
	ids     map[string]string
	agent   testutil.Agent
}

func populate(e *testutil.Env, owner testutil.User, name string) fixtureData {
	e.T.Helper()
	f := fixtureData{company: e.Company(owner, name, false), ids: map[string]string{}}
	create := func(collection string, body map[string]any) {
		e.T.Helper()
		body["company"] = f.company
		f.ids[collection] = e.Must(200, "POST", records(collection), owner.Token, body).JSON["id"].(string)
	}
	create("vehicles", map[string]any{"label": "Truck " + name, "type": "truck", "driverType": "self"})
	create("map_points", map[string]any{"label": "Depot", "type": "depot", "source": "manual"})
	create("game_servers", map[string]any{"name": "Public 1", "mode": "public"})
	create("map_datasets", map[string]any{"name": "Grid", "kind": "grid", "source": "own", "license": "own"})
	f.ids["route_graphs"] = e.Must(201, "POST", api+"/route-graphs", owner.Token, map[string]any{"company": f.company, "name": "Roads", "source": "own", "license": "own",
		"graph": map[string]any{"nodes": []any{map[string]any{"id": "a"}, map[string]any{"id": "b", "x": 10}}, "edges": []any{map[string]any{"from": "a", "to": "b"}}}}).JSON["id"].(string)
	f.ids["routes"] = e.Must(200, "POST", api+"/routes/save", owner.Token, map[string]any{"company": f.company, "name": "Line 1", "type": "bus",
		"status": "draft", "stops": []any{map[string]any{"x": 1, "y": 2, "label": "A"}, map[string]any{"x": 3, "y": 4, "label": "B"}}}).JSON["id"].(string)
	e.Must(201, "POST", api+"/invitations", owner.Token, map[string]any{"company": f.company, "role": "viewer", "maxUses": 1})
	f.ids["worlds"] = e.Must(201, "POST", api+"/worlds/import?company="+f.company, owner.Token, worldFile(e.T, smallWorld("Island"))).JSON["id"].(string)
	f.ids["challenges"] = e.Must(201, "POST", api+"/challenges", owner.Token, challenge(f.company, nil)).JSON["id"].(string)
	f.ids["goals"] = e.Must(201, "POST", api+"/goals", owner.Token, map[string]any{"company": f.company, "measure": "jobs", "target": 1, "period": "week"}).JSON["id"].(string)
	f.agent = e.Pair(f.company, owner)
	e.Must(200, "POST", api+"/agents/telemetry", f.agent.Token, laps("session-0000", 1, time.Now().Add(-10*time.Minute), 25))
	drive := testutil.Batch("session-0001", 2, 1, 60, time.Now(), protocol.SourceNativeUDP)
	for i := range drive.Samples {
		drive.Samples[i].VehicleRef.GameID = "-6"
		drive.Samples[i].CargoWeightKg = protocol.Ptr(0.0)
		if i < 5 { // loaded before the start
			drive.Samples[i].SpeedKmh, drive.Samples[i].Position = protocol.Ptr(0.0), drive.Samples[5].Position
		}
		if i > 2 {
			drive.Samples[i].CargoWeightKg = protocol.Ptr(500.0)
		}
		drive.Samples[i].MoneyBalance = protocol.Ptr(int64(1000 - i/30*50))
	}
	e.Must(201, "POST", api+"/orders", owner.Token, map[string]any{"company": f.company, "orders": []any{order(nil)}})
	e.Must(200, "POST", api+"/agents/telemetry", f.agent.Token, drive)
	e.Jobs.Rollup(time.Now().UTC())
	session, err := e.App.FindFirstRecordByFilter("sessions", "company = {:c} && agentSessionId = 'session-0001'", dbx.Params{"c": f.company})
	if err != nil {
		e.T.Fatal(err)
	}
	badges, _ := e.App.FindCollectionByNameOrId("badges")
	badge := core.NewRecord(badges)
	badge.Load(map[string]any{"company": f.company, "user": owner.ID, "badge": "distance", "level": 1, "at": time.Now().UTC()})
	if err := e.App.Save(badge); err != nil {
		e.T.Fatal(err)
	}
	e.Must(200, "POST", api+"/sessions/"+session.Id+"/vehicle", owner.Token, map[string]any{"vehicleId": f.ids["vehicles"], "remember": true})
	e.Must(200, "POST", api+"/cb", owner.Token, map[string]any{"company": f.company, "channel": 19, "text": "Radio check"})
	for _, c := range []string{"cb_messages", "memberships", "agents", "sessions", "live_vehicle_states", "trips", "audit_events", "invitations", "route_stops", "vehicle_links", "orders", "handlings", "challenge_runs", "ledger", "badges", "race_tracks", "race_laps"} {
		r, err := e.App.FindFirstRecordByData(c, "company", f.company)
		if err != nil {
			e.T.Fatalf("no %s record: %v", c, err)
		}
		f.ids[c] = r.Id
	}
	trip, err := e.App.FindFirstRecordByData("trips", "session", session.Id) // the other session is a race
	if err != nil {
		e.T.Fatal(err)
	}
	f.ids["sessions"], f.ids["trips"] = session.Id, trip.Id
	return f
}

func total(t *testing.T, r testutil.Response) int {
	t.Helper()
	if r.Status != 200 {
		return 0
	}
	n, ok := r.JSON["totalItems"].(float64)
	if !ok {
		t.Fatalf("unexpected list response: %s", r.Raw)
	}
	return int(n)
}

func TestNoCrossTenantAccess(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	alice, mallory := e.User("alice"), e.User("mallory")
	mine, other := populate(e, alice, "Alice Cargo"), populate(e, mallory, "Mallory Cargo")

	for collection, id := range mine.ids {
		if n := total(t, e.Call("GET", records(collection), alice.Token, nil)); n < 1 {
			t.Errorf("%s: the owner sees no records", collection)
		}
		for who, token := range map[string]string{"outsider": mallory.Token, "guest": "", "agent": mine.agent.Token} {
			list := e.Call("GET", records(collection)+"?perPage=200", token, nil)
			if strings.Contains(list.Raw, id) || strings.Contains(list.Raw, mine.company) {
				t.Errorf("%s: list leaks to %s", collection, who)
			}
			filtered := e.Call("GET", records(collection)+"?filter="+url.QueryEscape("company='"+mine.company+"'"), token, nil)
			if total(t, filtered) != 0 {
				t.Errorf("%s: filter leaks to %s", collection, who)
			}
			if r := e.Call("GET", records(collection)+"/"+id, token, nil); r.Status == 200 {
				t.Errorf("%s: view leaks to %s", collection, who)
			}
			if r := e.Call("PATCH", records(collection)+"/"+id, token, map[string]any{"label": "x", "name": "x", "company": other.company}); r.Status < 400 {
				t.Errorf("%s: update by %s returned %d", collection, who, r.Status)
			}
			if r := e.Call("DELETE", records(collection)+"/"+id, token, nil); r.Status < 400 {
				t.Errorf("%s: delete by %s returned %d", collection, who, r.Status)
			}
		}
	}

	// Creating records in a foreign company.
	if r := e.Call("POST", records("vehicles"), mallory.Token, map[string]any{"company": mine.company, "label": "x", "type": "car", "driverType": "ai"}); r.Status < 400 {
		t.Errorf("created a vehicle in a foreign company: %d", r.Status)
	}
	// Custom endpoints with foreign IDs.
	now := time.Now().UTC()
	span := "&from=" + now.Add(-time.Hour).Format(time.RFC3339) + "&to=" + now.Add(time.Hour).Format(time.RFC3339)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/trips/" + mine.ids["trips"] + "/track", nil},
		{"PATCH", "/trips/" + mine.ids["trips"], map[string]any{"earnings": 5}},
		{"GET", "/trips/export?company=" + mine.company + span, nil},
		{"GET", "/analytics/summary?company=" + mine.company + span, nil},
		{"GET", "/capabilities?company=" + mine.company, nil},
		{"GET", "/live/history?minutes=5&agent=" + mine.agent.ID, nil},
		{"GET", "/companies/" + mine.company + "/export", nil},
		{"POST", "/companies/" + mine.company + "/delete", map[string]any{"confirmName": "Alice Cargo"}},
		{"POST", "/sessions/" + mine.ids["sessions"] + "/vehicle", map[string]any{"vehicleId": other.ids["vehicles"]}},
		{"POST", "/agents/revoke", map[string]any{"agentId": mine.agent.ID}},
		{"POST", "/pairing/codes", map[string]any{"company": mine.company}},
		{"POST", "/invitations", map[string]any{"company": mine.company, "role": "viewer", "maxUses": 1}},
		{"POST", "/invitations/" + mine.ids["invitations"] + "/revoke", nil},
		{"POST", "/members/share", map[string]any{"company": mine.company, "shareLocation": false}},
		{"PATCH", "/members/" + mine.ids["memberships"], map[string]any{"role": "viewer"}},
		{"DELETE", "/members/" + mine.ids["memberships"], nil},
		{"POST", "/routes/save", map[string]any{"id": mine.ids["routes"], "company": other.company, "name": "x", "type": "bus", "status": "draft"}},
		{"POST", "/routes/preview", map[string]any{"company": other.company, "graph": mine.ids["route_graphs"]}},
		{"GET", "/integrations/discord?company=" + mine.company, nil},
		{"GET", "/map/driven?company=" + mine.company, nil},
		{"POST", "/map/driven/clear", map[string]any{"company": mine.company}},
		{"GET", "/ranking?company=" + mine.company + span, nil},
		{"POST", "/orders", map[string]any{"company": mine.company, "orders": []any{order(nil)}}},
		{"POST", "/orders/" + mine.ids["orders"] + "/take", nil},
		{"DELETE", "/orders/" + mine.ids["orders"], nil},
		{"GET", "/earnings?company=" + mine.company + span, nil},
		{"GET", "/accounts?company=" + mine.company + span, nil},
		{"GET", "/map/problems?kind=hot&company=" + mine.company + span, nil},
		{"GET", "/goals?company=" + mine.company, nil},
		{"POST", "/goals", map[string]any{"company": mine.company, "measure": "jobs", "target": 1, "period": "week"}},
		{"DELETE", "/goals/" + mine.ids["goals"], nil},
		{"GET", "/badges?company=" + mine.company, nil},
		{"PATCH", "/race-tracks/" + mine.ids["race_tracks"], map[string]any{"name": "x"}},
		{"GET", "/laps/" + mine.ids["race_laps"] + "/trace", nil},
		{"GET", "/laps/" + mine.ids["challenge_runs"] + "/trace", nil},
		{"POST", "/navigation", map[string]any{"company": mine.company, "from": map[string]any{"x": 0, "y": 0}, "nearest": "fuel"}},
		{"POST", "/cb", map[string]any{"company": mine.company, "channel": 19, "text": "Hello"}},
		{"POST", "/routes/distances", map[string]any{"company": mine.company, "pairs": []any{}}},
		{"POST", "/challenges", challenge(mine.company, nil)},
		{"GET", "/challenges/" + mine.ids["challenges"] + "/times", nil},
		{"DELETE", "/challenges/" + mine.ids["challenges"], nil},
		{"POST", "/routes/preview", map[string]any{"company": mine.company, "graph": "driven"}},
		{"POST", "/worlds/import?company=" + mine.company, worldFile(t, smallWorld("Island"))},
	} {
		r := e.Call(c.method, api+c.path, mallory.Token, c.body)
		if r.Status != 404 {
			t.Errorf("%s %s by an outsider: status %d, want 404: %s", c.method, c.path, r.Status, r.Raw)
		}
	}

	// Own records must not reference foreign ones, not even through relation expansion.
	for field, id := range map[string]string{"assignedRoute": mine.ids["routes"], "assignedUser": alice.ID} {
		if r := e.Call("PATCH", records("vehicles")+"/"+other.ids["vehicles"], mallory.Token, map[string]any{field: id}); r.Status != 400 {
			t.Errorf("vehicle.%s accepted a foreign record: %d", field, r.Status)
		}
	}
	if r := e.Call("PATCH", records("vehicles")+"/"+other.ids["vehicles"], mallory.Token, map[string]any{"company": mine.company}); r.Status < 400 {
		t.Error("a vehicle could be moved to another company")
	}
	if r := e.Call("GET", records("users")+"/"+alice.ID, mallory.Token, nil); r.Status == 200 {
		t.Error("an unrelated user is visible")
	}
}

func TestSecretsAreNeverReadable(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f := populate(e, owner, "Org")
	for _, c := range []string{"agent_credentials", "pairing_codes", "integration_configs", "telemetry_samples", "trip_breadcrumbs", "driven_roads", "push_subscriptions", "server_keys", "road_speeds", "road_problems"} {
		if r := e.Call("GET", records(c), owner.Token, nil); r.Status != 403 {
			t.Errorf("%s is readable by an owner: %d", c, r.Status)
		}
	}
	inv, err := e.App.FindRecordById("invitations", f.ids["invitations"])
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{records("invitations"), api + "/companies/" + f.company + "/export"} {
		r := e.Must(200, "GET", path, owner.Token, nil)
		if strings.Contains(r.Raw, inv.GetString("digest")) || strings.Contains(r.Raw, "digest") || strings.Contains(r.Raw, "mtfa_") {
			t.Errorf("%s exposes a secret", path)
		}
	}
	if r := e.Must(200, "GET", records("route_graphs"), owner.Token, nil); strings.Contains(r.Raw, `"nodes"`) {
		t.Error("the hidden graph field is exposed")
	}
}

func TestRoles(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, admin, dispatcher, viewer := e.User("owner"), e.User("admin"), e.User("dispatcher"), e.User("viewer")
	f := populate(e, owner, "Org")
	e.Join(f.company, owner, admin, "admin")
	e.Join(f.company, owner, dispatcher, "dispatcher")
	e.Join(f.company, owner, viewer, "viewer")

	vehicle := map[string]any{"company": f.company, "label": "New", "type": "car", "driverType": "ai"}
	route := map[string]any{"company": f.company, "name": "R", "type": "bus", "status": "draft"}
	invite := map[string]any{"company": f.company, "role": "viewer", "maxUses": 1}
	for _, c := range []struct {
		name         string
		method, path string
		body         any
		want         map[string]int // owner, admin, dispatcher, viewer
	}{
		{"create vehicle", "POST", records("vehicles"), vehicle, map[string]int{"owner": 200, "admin": 200, "dispatcher": 200, "viewer": 400}},
		{"update vehicle", "PATCH", records("vehicles") + "/" + f.ids["vehicles"], map[string]any{"label": "Y"}, map[string]int{"owner": 200, "admin": 200, "dispatcher": 200, "viewer": 404}},
		{"save route", "POST", api + "/routes/save", route, map[string]int{"owner": 200, "admin": 200, "dispatcher": 200, "viewer": 403}},
		{"rename company", "PATCH", records("companies") + "/" + f.company, map[string]any{"name": "Z"}, map[string]int{"owner": 200, "admin": 200, "dispatcher": 404, "viewer": 404}},
		{"invite", "POST", api + "/invitations", invite, map[string]int{"owner": 201, "admin": 201, "dispatcher": 403, "viewer": 403}},
		{"export company", "GET", api + "/companies/" + f.company + "/export", nil, map[string]int{"owner": 200, "admin": 200, "dispatcher": 403, "viewer": 403}},
		{"pair own agent", "POST", api + "/pairing/codes", map[string]any{"company": f.company}, map[string]int{"owner": 201, "admin": 201, "dispatcher": 201, "viewer": 201}},
		{"edit foreign trip", "PATCH", api + "/trips/" + f.ids["trips"], map[string]any{"earnings": 5}, map[string]int{"owner": 204, "admin": 204, "dispatcher": 204, "viewer": 403}},
		{"revoke foreign agent", "POST", api + "/agents/revoke", map[string]any{"agentId": f.agent.ID}, map[string]int{"dispatcher": 403, "viewer": 403}},
		{"clear driven roads", "POST", api + "/map/driven/clear", map[string]any{"company": f.company}, map[string]int{"dispatcher": 403, "viewer": 403}},
		{"create job", "POST", api + "/orders", map[string]any{"company": f.company, "orders": []any{order(nil)}}, map[string]int{"owner": 201, "admin": 201, "dispatcher": 201, "viewer": 403}},
		{"write job directly", "PATCH", records("orders") + "/" + f.ids["orders"], map[string]any{"status": "done"}, map[string]int{"owner": 403, "viewer": 403}},
		{"write handling directly", "PATCH", records("handlings") + "/" + f.ids["handlings"], map[string]any{"kg": 1}, map[string]int{"owner": 403, "viewer": 403}},
		{"create challenge", "POST", api + "/challenges", challenge(f.company, nil), map[string]int{"owner": 201, "admin": 201, "dispatcher": 201, "viewer": 201}},
		{"write time directly", "POST", records("challenge_runs"), map[string]any{"company": f.company, "challenge": f.ids["challenges"], "seconds": 1}, map[string]int{"owner": 403, "viewer": 403}},
		{"create goal", "POST", api + "/goals", map[string]any{"company": f.company, "measure": "jobs", "target": 1, "period": "week"}, map[string]int{"owner": 201, "admin": 201, "dispatcher": 201, "viewer": 403}},
		{"write goal directly", "PATCH", records("goals") + "/" + f.ids["goals"], map[string]any{"target": 2}, map[string]int{"owner": 403, "viewer": 403}},
		{"delete goal", "DELETE", api + "/goals/" + f.ids["goals"], nil, map[string]int{"viewer": 403}},
		{"talk on the CB without driving", "POST", api + "/cb", map[string]any{"company": f.company, "channel": 19, "text": "Hello"}, map[string]int{"admin": 409, "dispatcher": 409, "viewer": 409}},
		{"read the CB of others", "GET", records("cb_messages") + "/" + f.ids["cb_messages"], nil, map[string]int{"owner": 200, "admin": 404, "dispatcher": 404, "viewer": 404}},
		{"forge a CB message", "POST", records("cb_messages"), map[string]any{"company": f.company, "user": viewer.ID, "sender": owner.ID, "channel": 19, "text": "x"}, map[string]int{"owner": 403, "viewer": 403}},
		{"change a CB message", "PATCH", records("cb_messages") + "/" + f.ids["cb_messages"], map[string]any{"text": "x"}, map[string]int{"owner": 403, "viewer": 403}},
		{"give a badge", "POST", records("badges"), map[string]any{"company": f.company, "user": viewer.ID, "badge": "distance", "level": 4}, map[string]int{"owner": 403, "viewer": 403}},
		{"write ledger directly", "PATCH", records("ledger") + "/" + f.ids["ledger"], map[string]any{"amount": 1}, map[string]int{"owner": 403, "viewer": 403}},
		{"write lap directly", "PATCH", records("race_laps") + "/" + f.ids["race_laps"], map[string]any{"seconds": 1}, map[string]int{"owner": 403, "viewer": 403}},
		{"rename track", "PATCH", api + "/race-tracks/" + f.ids["race_tracks"], map[string]any{"name": "Oval"}, map[string]int{"owner": 204, "admin": 204, "dispatcher": 204, "viewer": 403}},
		{"delete challenge of others", "DELETE", api + "/challenges/" + f.ids["challenges"], nil, map[string]int{"viewer": 403}},
		{"import world", "POST", api + "/worlds/import?company=" + f.company, worldFile(t, smallWorld("New")), map[string]int{"owner": 201, "admin": 201, "dispatcher": 403, "viewer": 403}},
		{"read world", "GET", records("worlds") + "/" + f.ids["worlds"], nil, map[string]int{"owner": 200, "admin": 200, "dispatcher": 200, "viewer": 200}},
		{"change world directly", "PATCH", records("worlds") + "/" + f.ids["worlds"], map[string]any{"name": "x"}, map[string]int{"owner": 403, "viewer": 403}},
		{"delete world", "DELETE", records("worlds") + "/" + f.ids["worlds"], nil, map[string]int{"dispatcher": 404, "viewer": 404}},
		{"read vehicles", "GET", records("vehicles") + "/" + f.ids["vehicles"], nil, map[string]int{"owner": 200, "admin": 200, "dispatcher": 200, "viewer": 200}},
		{"write live state", "PATCH", records("live_vehicle_states") + "/" + f.ids["live_vehicle_states"], map[string]any{"status": "paused"}, map[string]int{"owner": 403, "viewer": 403}},
		{"write trip directly", "PATCH", records("trips") + "/" + f.ids["trips"], map[string]any{"distanceM": 1}, map[string]int{"owner": 403, "viewer": 403}},
		{"delete foreign trip", "DELETE", records("trips") + "/" + f.ids["trips"], nil, map[string]int{"dispatcher": 404, "viewer": 404}},
		{"add membership directly", "POST", records("memberships"), map[string]any{"company": f.company, "user": viewer.ID, "role": "owner"}, map[string]int{"owner": 403, "viewer": 403}},
	} {
		for role, user := range map[string]testutil.User{"owner": owner, "admin": admin, "dispatcher": dispatcher, "viewer": viewer} {
			want, ok := c.want[role]
			if !ok {
				continue
			}
			if r := e.Call(c.method, c.path, user.Token, c.body); r.Status != want {
				t.Errorf("%s as %s: status %d, want %d: %s", c.name, role, r.Status, want, r.Raw)
			}
		}
	}

	member := func(u testutil.User) string {
		m, err := kit.Membership(e.App, f.company, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		return api + "/members/" + m.Id
	}
	e.Must(403, "PATCH", member(viewer), viewer.Token, map[string]any{"role": "admin"})
	e.Must(403, "PATCH", member(viewer), admin.Token, map[string]any{"role": "admin"}) // only the owner appoints admins
	e.Must(403, "PATCH", member(owner), admin.Token, map[string]any{"role": "viewer"})
	e.Must(400, "PATCH", member(viewer), owner.Token, map[string]any{"role": "owner"})
	e.Must(403, "POST", api+"/invitations", admin.Token, map[string]any{"company": f.company, "role": "admin", "maxUses": 1})
	e.Must(409, "DELETE", member(owner), owner.Token, nil)
	if r := e.Call("PATCH", records("companies")+"/"+f.company, admin.Token, map[string]any{"owner": admin.ID}); r.Status < 400 {
		t.Error("an admin took over the company")
	}
	if r := e.Call("PATCH", records("companies")+"/"+f.company, owner.Token, map[string]any{"isDemo": true}); r.Status < 400 {
		t.Error("a normal company was turned into a demo company")
	}
}

// subscribe opens a real SSE connection and forwards the raw events.
func subscribe(t *testing.T, e *testutil.Env, token string, topics ...string) <-chan string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", e.URL+"/api/realtime", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	events := make(chan string, 100)
	client := make(chan string, 1)
	go func() {
		defer res.Body.Close()
		scanner := bufio.NewScanner(res.Body)
		scanner.Buffer(nil, 1<<20)
		connected := false
		for scanner.Scan() {
			data, ok := strings.CutPrefix(scanner.Text(), "data:")
			if !ok {
				continue
			}
			if !connected {
				connected = true
				var hello struct {
					ClientID string `json:"clientId"`
				}
				_ = json.Unmarshal([]byte(data), &hello)
				client <- hello.ClientID
				continue
			}
			events <- data
		}
	}()
	select {
	case id := <-client:
		e.Must(204, "POST", "/api/realtime", token, map[string]any{"clientId": id, "subscriptions": topics})
	case <-time.After(5 * time.Second):
		t.Fatal("no realtime connection")
	}
	return events
}

func TestRealtimeIsolationAndSharedMap(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, friend, outsider := e.User("owner"), e.User("friend"), e.User("outsider")
	company := e.Company(owner, "Org", false)
	e.Company(outsider, "Other", false)
	e.Join(company, owner, friend, "viewer")
	agent := e.Pair(company, friend)
	topics := []string{"live_vehicle_states/*", "agents/*", "trips/*", "memberships/*", "challenges/*", "challenge_runs/*", "ledger/*", "race_laps/*", "goals/*", "badges/*"}
	ownerEvents := subscribe(t, e, owner.Token, topics...)
	outsiderEvents, guestEvents := subscribe(t, e, outsider.Token, topics...), subscribe(t, e, "", topics...)
	agentEvents := subscribe(t, e, agent.Token, topics...)

	e.Must(200, "POST", api+"/agents/telemetry", agent.Token, testutil.Batch("session-0001", 1, 1, 5, time.Now(), protocol.SourceNativeUDP))
	select {
	case ev := <-ownerEvents: // the organization sees where its member is
		if !strings.Contains(ev, `"x":100`) || !strings.Contains(ev, friend.ID) {
			t.Fatalf("unexpected event: %s", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the owner received no live update")
	}
	time.Sleep(300 * time.Millisecond)
	for who, ch := range map[string]<-chan string{"outsider": outsiderEvents, "guest": guestEvents, "agent": agentEvents} {
		select {
		case ev := <-ch:
			t.Errorf("realtime leak to %s: %s", who, ev)
		default:
		}
	}

	// The shared map also needs the member's name, but not the e-mail address.
	r := e.Must(200, "GET", records("memberships")+"?expand=user", owner.Token, nil)
	if !strings.Contains(r.Raw, `"name":"friend"`) || strings.Contains(r.Raw, "friend@example.test") {
		t.Errorf("unexpected member list: %s", r.Raw)
	}
}

func TestStaticRulesCoverEveryCollection(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	collections, err := e.App.FindAllCollections(core.CollectionTypeBase, core.CollectionTypeAuth)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range collections {
		if c.System {
			continue
		}
		for name, rule := range map[string]*string{"list": c.ListRule, "view": c.ViewRule, "create": c.CreateRule, "update": c.UpdateRule, "delete": c.DeleteRule} {
			if c.Name == "users" && name == "create" && rule != nil && *rule == `@request.context = "oauth2"` {
				continue // only the server itself has this context, after Discord confirmed the person
			}
			if rule != nil && !strings.Contains(*rule, "@request.auth.id") {
				t.Errorf("%s: the %s rule does not require a user: %q", c.Name, name, *rule)
			}
		}
	}
}
