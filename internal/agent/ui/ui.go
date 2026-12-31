// Package ui is the interface between the engine and the window. It is an ordinary HTTP
// handler, but the window calls it inside the process: no network port is opened.
package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/speech"
	"github.com/oldbear24/motortown-control/internal/agent/store"
	"github.com/oldbear24/motortown-control/internal/agent/tray"
	"github.com/oldbear24/motortown-control/internal/agent/update"
	"github.com/oldbear24/motortown-control/internal/agent/voice"
)

// Handler answers the requests of the window.
type Handler struct {
	Engine *runner.Engine
	Assets fs.FS
	// OpenURL shows an address in the user's browser.
	OpenURL func(url string) error
	// Updates is nil when this program does not update itself.
	Updates Updates
	mux     *http.ServeMux
}

// UpdateState is what the window shows about updates.
type UpdateState struct {
	update.State
	Driving bool `json:"driving"` // a restart would interrupt a recording
}

// Updates looks for newer versions and installs them.
type Updates interface {
	UpdateState() UpdateState
	CheckNow(ctx context.Context) error
	Restart() error
}

const csp = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

// New creates the handler.
func New(e *runner.Engine, assets fs.FS, open func(string) error) *Handler {
	h := &Handler{Engine: e, Assets: assets, OpenURL: open, mux: http.NewServeMux()}
	get := func(path string, f func(r *http.Request) (any, error)) {
		h.mux.HandleFunc("GET /local"+path, answer(f))
	}
	post := func(path string, f func(r *http.Request) (any, error)) {
		h.mux.HandleFunc("POST /local"+path, answer(f))
	}
	get("/state", h.state)
	get("/live", func(*http.Request) (any, error) { return e.Live(), nil })
	get("/history", h.history)
	get("/trips", func(*http.Request) (any, error) { return e.Store.Trips(1000) })
	get("/trips/{id}/track", func(r *http.Request) (any, error) { return e.Store.Track(r.PathValue("id")) })
	post("/trips/{id}/delete", func(r *http.Request) (any, error) { return nil, e.Store.DeleteTrip(r.PathValue("id")) })
	get("/roads", h.roads)
	get("/maps", func(*http.Request) (any, error) { return e.World(), nil })
	h.mux.HandleFunc("GET /local/maps/{id}", func(w http.ResponseWriter, r *http.Request) {
		file := e.Maps.Path(r.PathValue("id"))
		if file == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		http.ServeFile(w, r, file)
	})
	get("/team", func(r *http.Request) (any, error) { return e.Team(r.Context()) })
	get("/team/roads", func(r *http.Request) (any, error) { return e.TeamRoads(r.Context(), number(r, "after")) })
	get("/orders", func(r *http.Request) (any, error) { return e.Orders(r.Context()) })
	post("/orders/{id}/{action}", func(r *http.Request) (any, error) {
		return nil, e.ChangeOrder(r.Context(), r.PathValue("id"), r.PathValue("action"))
	})
	for path, ask := range map[string]func(context.Context, json.RawMessage) (json.RawMessage, error){"/navigation": e.Navigate, "/distances": e.Distances, "/cb": e.Talk} {
		post(path, func(r *http.Request) (any, error) {
			var in json.RawMessage
			if err := decode(r, &in); err != nil {
				return nil, err
			}
			return ask(r.Context(), in)
		})
	}
	post("/voice/test", func(*http.Request) (any, error) { e.TestVoice(); return nil, nil })
	get("/cb", func(r *http.Request) (any, error) { return e.Radio(r.Context()) })
	post("/guide", func(r *http.Request) (any, error) {
		var in voice.Choice
		if err := decode(r, &in); err != nil {
			return nil, err
		}
		return nil, e.SetGuide(in)
	})
	get("/voice", func(*http.Request) (any, error) { return speech.Info(), nil })
	post("/connect", h.connect)
	post("/connect/cancel", func(*http.Request) (any, error) { e.CancelConnect(); return nil, nil })
	post("/disconnect", func(r *http.Request) (any, error) {
		told, err := e.Disconnect(r.Context())
		return map[string]bool{"told": told}, err
	})
	post("/settings", h.settings)
	post("/update/check", func(r *http.Request) (any, error) {
		if h.Updates == nil {
			return nil, errors.New("this program does not update itself")
		}
		return nil, h.Updates.CheckNow(r.Context())
	})
	post("/update/restart", func(*http.Request) (any, error) {
		if h.Updates == nil {
			return nil, errors.New("this program does not update itself")
		}
		return nil, h.Updates.Restart()
	})
	post("/website", func(*http.Request) (any, error) {
		server := e.Config().ServerURL
		if server == "" {
			return nil, errors.New("the app is not connected")
		}
		return nil, h.OpenURL(server)
	})
	h.mux.HandleFunc("GET /", h.page)
	return h
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) { h.mux.ServeHTTP(w, r) }

func answer(f func(r *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		out, err := f(r)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, store.ErrNotFound) {
				status = http.StatusNotFound
			}
			w.WriteHeader(status)
			out = map[string]string{"message": Sentence(err.Error())}
		}
		_ = json.NewEncoder(w).Encode(out)
	}
}

// Sentence turns an error text into a sentence for the user.
func Sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, ")") {
		s += "."
	}
	return s
}

func decode(r *http.Request, dst any) error {
	d := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return errors.New("invalid request")
	}
	return nil
}

func number(r *http.Request, name string) int64 {
	n, _ := strconv.ParseInt(r.URL.Query().Get(name), 10, 64)
	return n
}

func (h *Handler) state(*http.Request) (any, error) {
	cfg := h.Engine.Config()
	waiting, problem := h.Engine.ConnectState()
	autostart, _ := tray.Autostart()
	_, port, _ := strings.Cut(cfg.ListenAddress, ":")
	var updates UpdateState
	if h.Updates != nil {
		updates = h.Updates.UpdateState()
	}
	return map[string]any{
		"update": updates,
		"status": h.Engine.Status(), "connected": cfg.Connected(), "lastServer": cfg.LastServer,
		"guide": h.Engine.Guide(), "unsentTrips": h.Engine.Store.Unsent(), "waitingForBrowser": waiting, "connectProblem": Sentence(problem),
		"settings": map[string]any{"port": port, "shareMoney": cfg.ShareMoney, "autoUpdate": cfg.AutoUpdate, "sound": cfg.Sound, "voice": cfg.Voice, "cb": cfg.CB, "cbChannel": cfg.CBChannel, "autostart": autostart, "autostartAvailable": tray.Available},
	}, nil
}

func (h *Handler) history(r *http.Request) (any, error) {
	minutes := min(max(number(r, "minutes"), 1), 60)
	points, err := h.Engine.Store.History(time.Now().Add(-time.Duration(minutes) * time.Minute))
	return map[string]any{"points": points}, err
}

func (h *Handler) roads(r *http.Request) (any, error) {
	cursor, lines, err := h.Engine.Store.Roads(number(r, "after"))
	return map[string]any{"cursor": cursor, "lines": lines}, err
}

// connect starts the sign-in. The address is opened in the browser, where the user is
// probably signed in already, or can use Discord.
func (h *Handler) connect(r *http.Request) (any, error) {
	var in struct {
		Server  string `json:"server"`
		Name    string `json:"name"`
		History bool   `json:"history"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	url, err := h.Engine.BeginConnect(ctx, in.Server, in.Name, in.History)
	if err != nil {
		return nil, err
	}
	if err := h.OpenURL(url); err != nil {
		h.Engine.CancelConnect()
		return nil, errors.New("the browser could not be opened")
	}
	return map[string]bool{"opened": true}, nil
}

func (h *Handler) settings(r *http.Request) (any, error) {
	var in struct {
		Port       *string `json:"port"`
		ShareMoney *bool   `json:"shareMoney"`
		Autostart  *bool   `json:"autostart"`
		AutoUpdate *bool   `json:"autoUpdate"`
		Sound      *bool   `json:"sound"`
		Voice      *bool   `json:"voice"`
		CB         *bool   `json:"cb"`
		CBChannel  *int    `json:"cbChannel"`
	}
	if err := decode(r, &in); err != nil {
		return nil, err
	}
	if in.Autostart != nil {
		if err := tray.SetAutostart(*in.Autostart); err != nil {
			return nil, err
		}
	}
	return nil, h.Engine.Configure(func(c *config.Config) {
		if in.Port != nil {
			host, _, _ := strings.Cut(c.ListenAddress, ":")
			c.ListenAddress = host + ":" + *in.Port
		}
		if in.Sound != nil {
			c.Sound = *in.Sound
		}
		if in.Voice != nil {
			c.Voice = *in.Voice
		}
		if in.CB != nil {
			c.CB = *in.CB
		}
		if in.CBChannel != nil {
			c.CBChannel = *in.CBChannel
		}
		if in.AutoUpdate != nil {
			c.AutoUpdate = *in.AutoUpdate
		}
		if in.ShareMoney != nil {
			c.ShareMoney = *in.ShareMoney
		}
	})
}

// page serves the built interface.
func (h *Handler) page(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	name := strings.TrimPrefix(r.URL.Path, "/")
	if info, err := fs.Stat(h.Assets, name); name == "" || err != nil || info.IsDir() {
		if strings.HasPrefix(name, "assets/") || strings.HasPrefix(name, "local/") {
			http.NotFound(w, r)
			return
		}
		name = "index.html"
	}
	http.ServeFileFS(w, r, h.Assets, name)
}
