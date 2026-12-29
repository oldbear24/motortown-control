package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/ui"
	"github.com/oldbear24/motortown-control/internal/agent/update"
)

// pace is "test" in builds for the test of the update, which cannot wait for minutes.
var pace = ""

type rhythm struct {
	tick   time.Duration
	idle   time.Duration // without data of the game, before anything is loaded or replaced
	first  time.Duration // after the start
	server time.Duration // between two looks at the own server
	github time.Duration
}

func rhythmOf(pace string) rhythm {
	if pace == "test" {
		return rhythm{200 * time.Millisecond, time.Second, 500 * time.Millisecond, time.Second, time.Second}
	}
	return rhythm{10 * time.Second, 2 * time.Minute, time.Minute, time.Hour, 24 * time.Hour}
}

// updates decides when a newer version is loaded and installed: never during a drive, and
// by itself only while nobody looks at the window.
type updates struct {
	*update.Updater
	engine  *runner.Engine
	log     *slog.Logger
	visible func() bool
	quit    func()
	rhythm  rhythm

	mu      sync.Mutex
	last    time.Time
	restart bool
	hidden  bool // start again without a window
}

func newUpdates(o *options, engine *runner.Engine, visible func() bool, quit func()) (*updates, error) {
	u, err := update.New(version)
	if err != nil {
		return nil, err
	}
	return &updates{Updater: u, engine: engine, log: o.engine.Log, visible: visible, quit: quit, rhythm: rhythmOf(pace)}, nil
}

// source is the own server while the app is connected, so the app never gets newer than
// the server that receives its drives.
func (u *updates) source() (address string, every time.Duration) {
	if c := u.engine.Config(); c.Connected() {
		return strings.TrimRight(c.ServerURL, "/") + "/download/", u.rhythm.server
	}
	return update.GitHub, u.rhythm.github
}

func (u *updates) run(ctx context.Context) {
	if u.engine.Demo || !u.State().Enabled {
		return
	}
	t := time.NewTicker(u.rhythm.tick)
	defer t.Stop()
	start := time.Now()
	cleaned := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if time.Since(start) < u.rhythm.first {
			continue
		}
		if !cleaned { // this version works, so the previous one is not needed any more
			u.Clean()
			cleaned = true
		}
		if !u.engine.Config().AutoUpdate || u.engine.Idle() < u.rhythm.idle {
			continue
		}
		address, every := u.source()
		u.mu.Lock()
		due := time.Since(u.last) >= every
		u.mu.Unlock()
		if due {
			_ = u.look(ctx, address)
		}
		if u.Ready() && !u.visible() && u.engine.Idle() >= u.rhythm.idle {
			u.begin(true)
			return
		}
	}
}

func (u *updates) look(ctx context.Context, address string) error {
	u.mu.Lock()
	u.last = time.Now()
	u.mu.Unlock()
	was := u.Ready()
	err := u.Check(ctx, address)
	if err != nil {
		u.log.Warn("looking for an update", "error", err)
	} else if !was && u.Ready() {
		u.log.Info("an update is ready", "version", u.State().Version)
	}
	return err
}

func (u *updates) begin(hidden bool) {
	u.mu.Lock()
	u.restart, u.hidden = true, hidden
	u.mu.Unlock()
	u.log.Info("restarting for an update", "version", u.State().Version)
	u.quit()
}

// The window uses the following functions.

func (u *updates) UpdateState() ui.UpdateState {
	return ui.UpdateState{State: u.State(), Driving: u.engine.Idle() < u.rhythm.idle}
}

func (u *updates) CheckNow(ctx context.Context) error {
	address, _ := u.source()
	return u.look(ctx, address)
}

func (u *updates) Restart() error {
	switch {
	case !u.Ready():
		return errors.New("no update is ready")
	case u.engine.Idle() < min(u.rhythm.idle, 10*time.Second):
		return errors.New("finish your drive first, because the restart would interrupt its recording")
	}
	go u.begin(false)
	return nil
}

// finish runs when everything is stored and closed. A version that is ready is also
// installed when the user quits the app.
func (u *updates) finish() {
	u.mu.Lock()
	restart, hidden := u.restart, u.hidden
	u.mu.Unlock()
	if !u.Ready() || (!restart && !u.engine.Config().AutoUpdate) {
		return
	}
	err := u.Install()
	if err != nil {
		u.log.Error("the update could not be installed", "error", err)
	} else {
		u.log.Info("the update is installed", "version", u.State().Version)
	}
	if !restart {
		return
	}
	if startErr := u.launch(hidden); startErr != nil && err == nil {
		u.log.Error("the new version did not start", "error", startErr)
		if err := errors.Join(u.Undo(), u.launch(hidden)); err != nil {
			u.log.Error("the previous version could not be restored", "error", err)
		}
	}
}

func (u *updates) launch(hidden bool) error {
	args := []string{"--after", strconv.Itoa(os.Getpid())}
	if hidden {
		args = append(args, "--background")
	}
	c := exec.Command(u.Program, append(args, keptArgs(os.Args[1:])...)...)
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

// keptArgs are the options of this start that also apply to the next one.
func keptArgs(args []string) (out []string) {
	for i := 0; i < len(args); i++ {
		name, _, joined := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		switch name {
		case "background":
		case "after":
			if !joined {
				i++
			}
		default:
			out = append(out, args[i])
		}
	}
	return out
}

// waitFor returns when the process has ended. The previous version holds the data and the
// icon until then.
func waitFor(pid int) {
	p, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	done := make(chan struct{})
	go func() {
		_, _ = p.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
	}
}
