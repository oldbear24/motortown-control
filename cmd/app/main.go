// Command app is the Motor Town Fleet app for Windows. It shows and records the game's
// telemetry without any account, and can be connected to an organization at any time.
//
// Build it with the tag "desktop" to get the window. Without the tag, the same interface
// is served to a browser on this PC, for development and tests.
package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/update"
)

var version = "0.8.0-dev" // set by the release build

//go:embed all:dist
var dist embed.FS

type options struct {
	dir        string
	demo       bool
	background bool
	port       int
	engine     runner.Options
	assets     fs.FS
	updates    *updates
	open       bool // development only: behave as if the window were open
}

func main() {
	var o options
	vehicle := flag.Int("vehicle", 0, "simulated vehicle, 0 to 2 (with --demo)")
	flag.BoolVar(&o.demo, "demo", false, "simulate a drive instead of receiving the game's telemetry")
	flag.BoolVar(&o.background, "background", false, "start in the notification area")
	flag.IntVar(&o.port, "port", 0, "development only: port of the interface")
	flag.BoolVar(&o.open, "window-open", false, "development only: nothing is updated by itself")
	after := flag.Int("after", 0, "wait until this process has ended (used after an update)")
	selfTest := flag.String(update.SelfTest, "", "only check that this program is the given version and can start")
	flag.Parse()
	if *selfTest != "" {
		if *selfTest != version {
			os.Exit(1)
		}
		if _, err := fs.Stat(dist, "dist/index.html"); err != nil {
			os.Exit(1)
		}
		return
	}
	// After an update, only the new version runs, also when somebody starts the previous one.
	if program := update.Successor(); program != "" && exec.Command(program, os.Args[1:]...).Start() == nil {
		return
	}
	if *after > 0 {
		waitFor(*after)
	}
	if err := start(&o, *vehicle); err != nil {
		showError(err)
		os.Exit(1)
	}
}

func start(o *options, vehicle int) (err error) {
	if o.dir, err = config.Dir(); err != nil {
		return err
	}
	if o.demo { // a demo never touches the settings or the connection of the real app
		o.dir += "-demo"
	}
	if err := os.MkdirAll(o.dir, 0o700); err != nil {
		return err
	}
	file, err := diagnostics.OpenLog(filepath.Join(o.dir, "app.log"), 2<<20)
	if err != nil {
		return err
	}
	defer file.Close()
	if o.assets, err = fs.Sub(dist, "dist"); err != nil {
		return err
	}
	if _, err := fs.Stat(o.assets, "index.html"); err != nil {
		return fmt.Errorf("the interface is missing in this build")
	}
	o.engine = runner.Options{Dir: o.dir, Version: version, Demo: o.demo, DemoVariant: vehicle, Log: slog.New(slog.NewTextHandler(file, nil))}
	err = show(context.Background(), o)
	if o.updates != nil {
		o.updates.finish()
	}
	return err
}
