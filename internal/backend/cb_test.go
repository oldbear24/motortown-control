package backend_test

import (
	"strings"
	"testing"
	"time"

	"github.com/pocketbase/dbx"

	"github.com/oldbear24/motortown-control/internal/backend/cb"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func TestRadioReachesDriversInRange(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner, near, far, parked, hidden, stranger := e.User("owner"), e.User("near"), e.User("far"), e.User("parked"), e.User("hidden"), e.User("stranger")
	company, other := e.Company(owner, "Org", false), e.Company(stranger, "Other", false)
	drive := func(company string, u testutil.User, x float64, end time.Time) testutil.Agent {
		t.Helper()
		pc := e.Pair(company, u)
		b := testutil.Batch("session-"+u.Name+"-0001", 1, 1, 3, end, protocol.SourceNativeUDP)
		for i := range b.Samples {
			b.Samples[i].Position.X = x + float64(i)
		}
		e.Must(200, "POST", api+"/agents/telemetry", pc.Token, b)
		return pc
	}
	for _, u := range []testutil.User{near, far, parked, hidden} {
		e.Join(company, owner, u, "viewer")
	}
	e.Must(204, "POST", api+"/members/share", hidden.Token, map[string]any{"company": company, "shareLocation": false})
	pcs := map[string]testutil.Agent{"near": drive(company, near, 500, time.Now()), "far": drive(company, far, 9000, time.Now()), "parked": drive(company, parked, 100, time.Now().Add(-5*time.Minute)),
		"hidden": drive(company, hidden, 100, time.Now()), "stranger": drive(other, stranger, 0, time.Now())}
	pc := drive(company, owner, 0, time.Now())

	events := map[string]<-chan string{}
	for _, u := range []testutil.User{near, far, parked, hidden, stranger} {
		events[u.Name] = subscribe(t, e, u.Token, "cb_messages/*")
	}
	body := map[string]any{"company": company, "channel": 19, "text": "  Bear ahead at\nthe bridge "}
	if r := e.Must(200, "POST", api+"/cb", owner.Token, body); r.JSON["inRange"] != 1.0 {
		t.Fatalf("%s", r.Raw)
	}
	select {
	case ev := <-events["near"]:
		if !strings.Contains(ev, `"text":"Bear ahead at the bridge"`) || !strings.Contains(ev, `"signal":9`) {
			t.Fatalf("%s", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the driver in range heard nothing")
	}
	time.Sleep(300 * time.Millisecond)
	for who, ch := range events {
		select {
		case ev := <-ch:
			t.Errorf("%s heard %s", who, ev)
		default:
		}
	}

	// The app of the listener, and that of the others.
	list := func(token string) []any {
		return e.Must(200, "GET", api+"/agents/cb", token, nil).JSON["messages"].([]any)
	}
	if m := list(pcs["near"].Token); len(m) != 1 || m[0].(map[string]any)["from"] != "owner" || m[0].(map[string]any)["own"] != false || m[0].(map[string]any)["channel"] != 19.0 || m[0].(map[string]any)["signal"] != 9.0 {
		t.Fatalf("%v", m)
	}
	if m := list(pc.Token); len(m) != 1 || m[0].(map[string]any)["own"] != true || m[0].(map[string]any)["signal"] != nil {
		t.Fatalf("%v", m)
	}
	for _, who := range []string{"far", "parked", "hidden", "stranger"} {
		if m := list(pcs[who].Token); len(m) != 0 {
			t.Errorf("%s: %v", who, m)
		}
	}
	if r := e.Must(200, "POST", api+"/agents/cb", pcs["near"].Token, map[string]any{"channel": 19, "text": "10-4"}); r.JSON["inRange"] != 1.0 {
		t.Fatalf("%s", r.Raw)
	}
	if m := list(pc.Token); len(m) != 2 || m[1].(map[string]any)["text"] != "10-4" {
		t.Fatalf("%v", m)
	}

	e.Must(409, "POST", api+"/agents/cb", pcs["hidden"].Token, map[string]any{"channel": 19, "text": "Hello"})
	e.Must(409, "POST", api+"/cb", parked.Token, body)
	for _, bad := range []map[string]any{{"channel": 0, "text": "x"}, {"channel": 41, "text": "x"}, {"channel": 19, "text": " \n"}, {"channel": 19, "text": strings.Repeat("x", 121)}, {"channel": 19, "text": "x", "sender": far.ID}} {
		bad["company"] = company
		e.Must(400, "POST", api+"/cb", owner.Token, bad)
	}
	for _, token := range []string{"", owner.Token} { // only a paired app may use this
		e.Must(401, "GET", api+"/agents/cb", token, nil)
		e.Must(401, "POST", api+"/agents/cb", token, map[string]any{"channel": 19, "text": "x"})
	}
	limited := false
	for range 8 {
		limited = limited || e.Call("POST", api+"/cb", owner.Token, body).Status == 429
	}
	if !limited {
		t.Error("nobody stops a member who sends without a pause")
	}

	if err := e.Jobs.Purge(time.Now().Add(cb.Keep - time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.App.CountRecords("cb_messages", dbx.HashExp{"company": company}); n == 0 {
		t.Fatal("deleted too early")
	}
	if err := e.Jobs.Purge(time.Now().Add(cb.Keep + time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n, _ := e.App.CountRecords("cb_messages"); n != 0 {
		t.Fatalf("%d messages are left", n)
	}
}
