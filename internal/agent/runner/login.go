package runner

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/transport"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// login waits for the answer of the website while the user signs in with the browser. The
// app therefore never sees a password or a Discord login. The website sends a pairing
// code, which works once and for minutes, to a port that only this PC can reach.
type login struct {
	server   *http.Server
	Finished bool   `json:"finished"`
	Error    string `json:"error"`
}

const loginTimeout = 10 * time.Minute

// BeginConnect returns the address that has to be opened in the browser.
func (e *Engine) BeginConnect(ctx context.Context, server, name string, withHistory bool) (string, error) {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	if !strings.Contains(server, "://") {
		server = "https://" + server
	}
	client, err := transport.New(server, "", e.Version)
	if err != nil {
		return "", err
	}
	info, err := client.Info(ctx)
	if err != nil {
		return "", err
	}
	if info.SchemaVersion < protocol.SchemaVersion {
		return "", errOutdated
	}
	e.CancelConnect()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", errors.New("this PC does not allow the answer of the browser")
	}
	secret := make([]byte, 24)
	_, _ = rand.Read(secret)
	state := base64.RawURLEncoding.EncodeToString(secret)
	l := &login{}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// The state proves that the answer belongs to the request of this app. Without it, a
		// website could connect the app to an organization of a stranger.
		if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(state)) != 1 {
			page(w, http.StatusForbidden, "This link is not valid", "Start again in the app.")
			return
		}
		if q.Get("code") == "" {
			e.finishLogin(l, errors.New("you did not allow the connection"))
			page(w, http.StatusOK, "Not connected", "You can close this page.")
			return
		}
		pairing, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		err := e.Pair(pairing, server, q.Get("code"), name, withHistory)
		e.finishLogin(l, err)
		if err != nil {
			page(w, http.StatusOK, "The connection failed", err.Error()+". Go back to the app and try again.")
			return
		}
		page(w, http.StatusOK, "Your PC is connected", "You can close this page and go back to the app.")
	})
	l.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, MaxHeaderBytes: 8 << 10}
	e.mu.Lock()
	e.login = l
	e.mu.Unlock()
	go func() { _ = l.server.Serve(listener) }()
	time.AfterFunc(loginTimeout, func() { e.finishLogin(l, errors.New("the browser did not answer in time")) })
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	query := url.Values{"port": {port}, "name": {name}}
	if e.Demo {
		query.Set("demo", "1") // the website then offers demo organizations only
	}
	return server + "/connect-app?" + query.Encode() + "#" + state, nil
}

// page is plain text in a minimal document. The texts are escaped.
func page(w http.ResponseWriter, status int, title, text string) {
	escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><meta charset="utf-8"><title>` + escape(title) + `</title>
<body style="font:18px system-ui;margin:0;min-height:100vh;display:grid;place-content:center;justify-items:center;text-align:center;background:#eef1ea;color:#17232d;padding:1rem">
<h1 style="font-size:28px;margin:0 0 .5rem">` + escape(title) + `</h1><p style="margin:0;max-width:34rem">` + escape(text) + `</p></body></html>`))
}

func (e *Engine) finishLogin(l *login, err error) {
	e.mu.Lock()
	if l.Finished {
		e.mu.Unlock()
		return
	}
	l.Finished = true
	if err != nil {
		l.Error = err.Error()
	}
	e.mu.Unlock()
	// Shut down in the background: the answer to the browser is still being sent.
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = l.server.Shutdown(ctx)
	}()
}

// ConnectState tells the window how the sign-in is going.
func (e *Engine) ConnectState() (waiting bool, problem string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.login == nil {
		return false, ""
	}
	return !e.login.Finished, e.login.Error
}

// CancelConnect stops waiting for the browser.
func (e *Engine) CancelConnect() {
	e.mu.Lock()
	l := e.login
	e.login = nil
	e.mu.Unlock()
	if l != nil {
		e.finishLogin(l, nil)
	}
}
