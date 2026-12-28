package backend_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/auth"
	"github.com/oldbear24/motortown-control/internal/backend/kit"
	"github.com/oldbear24/motortown-control/internal/backend/testutil"
)

// startAndReadSetupCode starts a server and reads the link from its output, as an operator does.
func startAndReadSetupCode(t *testing.T) (*testutil.Env, string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	e := testutil.New(t, nil)
	os.Stdout = stdout
	w.Close()
	out, _ := io.ReadAll(r)
	m := regexp.MustCompile(`/setup#([0-9A-Z]{20})`).FindStringSubmatch(string(out))
	if m == nil {
		t.Fatalf("no setup link in the log: %q", out)
	}
	return e, m[1]
}

func TestFirstAdministratorAndProfile(t *testing.T) { // not parallel: it captures the standard output
	e, code := startAndReadSetupCode(t)
	body := func(code string) map[string]any {
		return map[string]any{"code": code, "email": "Boss@example.test", "name": "Boss", "password": "the boss password"}
	}
	if c := e.Must(200, "GET", api+"/config", "", nil); c.JSON["setupNeeded"] != true || strings.Contains(c.Raw, code) {
		t.Fatalf("%s", c.Raw)
	}
	e.Must(403, "POST", api+"/setup", "", body(""))
	e.Must(403, "POST", api+"/setup", "", body(strings.Repeat("A", 20)))
	if n, _ := e.App.CountRecords("users"); n != 0 {
		t.Fatal("a wrong code created an account")
	}
	r := e.Must(200, "POST", api+"/setup", "", body(code))
	token := r.JSON["token"].(string)
	e.Company(testutil.User{Token: token}, "Org", false) // the profile works at once
	e.Must(409, "POST", api+"/setup", "", body(code))
	if c := e.Must(200, "GET", api+"/config", "", nil); c.JSON["setupNeeded"] != false {
		t.Fatalf("%s", c.Raw)
	}
	login := map[string]any{"identity": "boss@example.test", "password": "the boss password"}
	e.Must(200, "POST", "/api/collections/_superusers/auth-with-password", "", login)
	e.Must(200, "POST", "/api/collections/users/auth-with-password", "", login)
	if e.Call("GET", api+"/ops/metrics", token, nil).Status != 403 {
		t.Fatal("the ordinary profile has administrator rights")
	}
}

func TestSuperuserUsesTheNormalLogin(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	c, err := e.App.FindCollectionByNameOrId(core.CollectionNameSuperusers)
	if err != nil {
		t.Fatal(err)
	}
	admin := core.NewRecord(c)
	admin.SetEmail("root@example.test")
	admin.SetPassword("the root password")
	if err := e.App.Save(admin); err != nil {
		t.Fatal(err)
	}
	super, err := admin.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	e.Must(403, "POST", api+"/superuser/profile", "", map[string]any{"name": "X"})
	e.Must(403, "POST", api+"/superuser/profile", e.User("mallory").Token, map[string]any{"name": "X"})
	if r := e.Must(409, "POST", api+"/superuser/profile", super, map[string]any{}); r.JSON["code"] != "profile_needed" {
		t.Fatalf("%s", r.Raw)
	}
	first := e.Must(200, "POST", api+"/superuser/profile", super, map[string]any{"name": "Root"})
	again := e.Must(200, "POST", api+"/superuser/profile", super, map[string]any{})
	id := func(r testutil.Response) any { return r.JSON["record"].(map[string]any)["id"] }
	if id(first) != id(again) {
		t.Fatal("a second profile was created")
	}
	e.Company(testutil.User{Token: again.JSON["token"].(string)}, "Org", false)
}

// fakeDiscord implements the three endpoints of the sign-in.
func fakeDiscord(t *testing.T, users map[string]map[string]any) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			id, secret, _ := r.BasicAuth()
			if id == "" {
				id, secret = r.Form.Get("client_id"), r.Form.Get("client_secret")
			}
			if id != "client" || secret != "secret" || r.Form.Get("code_verifier") == "" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": r.Form.Get("code"), "token_type": "Bearer", "expires_in": 600})
		case "/user":
			_ = json.NewEncoder(w).Encode(users[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")])
		}
	}))
	t.Cleanup(srv.Close)
	auth.SetDiscordEndpoints(srv.URL+"/authorize", srv.URL+"/token", srv.URL+"/user")
	t.Cleanup(func() { auth.SetDiscordEndpoints("", "", "") })
}

func TestDiscordSignIn(t *testing.T) { // not parallel: the endpoints are global
	fakeDiscord(t, map[string]map[string]any{
		"olga":       {"id": "1", "username": "olga", "global_name": "Olga", "email": "olga@example.test", "verified": true},
		"petr":       {"id": "2", "username": "petr", "global_name": strings.Repeat("ř", 80), "email": "petr@example.test", "verified": true},
		"unverified": {"id": "3", "username": "x", "email": "owner@example.test", "verified": false},
		"owner":      {"id": "4", "username": "owner", "email": "owner@example.test", "verified": true},
	})
	enable := func(signup bool) func(*kit.Config) {
		return func(c *kit.Config) {
			c.DiscordClientID, c.DiscordClientSecret, c.DiscordSignup = "client", "secret", signup
		}
	}
	sign := func(e *testutil.Env, code string, extra map[string]any) testutil.Response {
		return e.Call("POST", "/api/collections/users/auth-with-oauth2", "", map[string]any{"provider": "discord", "code": code,
			"codeVerifier": strings.Repeat("v", 43), "redirectURL": e.URL + "/api/oauth2-redirect", "createData": extra})
	}

	e := testutil.New(t, enable(true))
	if m := e.Must(200, "GET", "/api/collections/users/auth-methods", "", nil); !strings.Contains(m.Raw, "code_challenge") || strings.Contains(m.Raw, `"secret"`) {
		t.Fatalf("%s", m.Raw)
	}
	r := sign(e, "olga", map[string]any{"name": "Somebody else", "verified": true})
	if r.Status != 200 || r.JSON["record"].(map[string]any)["name"] != "Olga" {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	olga := testutil.User{Token: r.JSON["token"].(string)}
	company := e.Company(olga, "Org", false)
	if again := sign(e, "olga", nil); again.JSON["record"].(map[string]any)["id"] != r.JSON["record"].(map[string]any)["id"] {
		t.Fatal("a second account was created")
	}
	if r := sign(e, "petr", nil); r.Status != 200 {
		t.Fatalf("a long name was rejected: %s", r.Raw)
	}
	e.User("owner")
	if r := sign(e, "unverified", nil); r.Status == 200 {
		t.Fatal("an unconfirmed address gave access")
	}
	if e.Call("POST", records("users"), "", map[string]any{"email": "x@example.test", "password": "a long password", "passwordConfirm": "a long password", "name": "X"}).Status < 400 {
		t.Fatal("accounts can be created directly")
	}

	// Closed server: only existing accounts and invited people.
	closed := testutil.New(t, enable(false))
	boss := closed.User("owner")
	company = closed.Company(boss, "Closed", false)
	if r := sign(closed, "olga", nil); r.Status != 403 {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	inv := closed.Must(201, "POST", api+"/invitations", boss.Token, map[string]any{"company": company, "role": "viewer", "maxUses": 1})
	r = sign(closed, "olga", map[string]any{"invitation": inv.JSON["token"]})
	if r.Status != 200 {
		t.Fatalf("%d %s", r.Status, r.Raw)
	}
	closed.Must(200, "POST", api+"/invitations/accept", r.JSON["token"].(string), map[string]any{"token": inv.JSON["token"], "shareLocation": true})
	if r := sign(closed, "owner", nil); r.Status != 200 || r.JSON["record"].(map[string]any)["id"] != boss.ID {
		t.Fatalf("the existing account was not used: %s", r.Raw)
	}

	off := testutil.New(t, nil)
	if r := sign(off, "olga", nil); r.Status < 400 {
		t.Fatal("Discord works although it is not configured")
	}
}
