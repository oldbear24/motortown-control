//go:build desktop && windows

package main

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"github.com/wailsapp/wails/v2"
	wailsoptions "github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/tray"
	"github.com/oldbear24/motortown-control/internal/agent/ui"
)

func showError(err error) { tray.ShowError(ui.Sentence(err.Error())) }

// window remembers the context of the window, which exists only after its start.
type window struct {
	mu  sync.Mutex
	ctx context.Context
}

func (w *window) do(f func(ctx context.Context)) {
	w.mu.Lock()
	ctx := w.ctx
	w.mu.Unlock()
	if ctx != nil {
		f(ctx)
	}
}

func (w *window) open() {
	w.do(func(ctx context.Context) {
		runtime.WindowShow(ctx)
		runtime.WindowUnminimise(ctx)
	})
}

func show(ctx context.Context, o *options) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	w := &window{}
	var icon *tray.Tray
	var iconMu sync.Mutex
	o.engine.OnStatus = func(s diagnostics.Status) {
		iconMu.Lock()
		defer iconMu.Unlock()
		if icon != nil {
			icon.Update(s)
		}
	}
	engine, err := runner.Open(o.engine)
	running := errors.Is(err, runner.ErrRunning)
	if err != nil && !running {
		return err
	}
	id := "motortown-fleet-7c0e6a52"
	if o.demo {
		id += "-demo"
	}
	var handler *ui.Handler
	if !running {
		handler = ui.New(engine, o.assets, tray.OpenBrowser)
	}
	done := make(chan error, 1)
	title := "Motor Town Fleet"
	if o.demo {
		title += " (demo)"
	}
	settings := &wailsoptions.App{
		Title: title, Width: 1200, Height: 800, MinWidth: 420, MinHeight: 520, StartHidden: o.background,
		// Closing the window must not end the recording of a drive. Quit is in the tray menu.
		HideWindowOnClose: true,
		BackgroundColour:  wailsoptions.NewRGB(238, 241, 234),
		// A second start only brings the running window to the front.
		SingleInstanceLock: &wailsoptions.SingleInstanceLock{UniqueId: id, OnSecondInstanceLaunch: func(wailsoptions.SecondInstanceData) { w.open() }},
		Windows:            &windows.Options{WebviewUserDataPath: filepath.Join(o.dir, "webview")},
		OnStartup: func(wctx context.Context) {
			w.mu.Lock()
			w.ctx = wctx
			w.mu.Unlock()
			if running { // held by another program: only the message below is shown
				go runtime.Quit(wctx)
				return
			}
			go func() { done <- engine.Run(ctx) }()
			t := tray.Start(w.open, func() { w.do(runtime.Quit) })
			iconMu.Lock()
			icon = t
			iconMu.Unlock()
		},
	}
	if handler != nil {
		settings.AssetServer = &assetserver.Options{Handler: handler}
	} else {
		// If this app holds the data, the lock above ends this start and shows its window.
		settings.AssetServer, settings.StartHidden = &assetserver.Options{Assets: o.assets}, true
	}
	err = wails.Run(settings)
	if running {
		return errors.New("another program is already recording on this PC. If the old agent is running, quit it first")
	}
	cancel()
	select {
	case runErr := <-done:
		err = errors.Join(err, runErr)
	default:
		if w.ctx != nil {
			err = errors.Join(err, <-done)
		} else {
			engine.Release()
		}
	}
	iconMu.Lock()
	if icon != nil {
		icon.Stop()
	}
	iconMu.Unlock()
	return err
}
