//go:build !windows

// Package tray shows the agent in the notification area. It is available on Windows only.
package tray

import (
	"context"
	"errors"

	"github.com/oldbear24/motortown-control/internal/agent/runner"
)

var errWindows = errors.New("only available on Windows")

func SetAutostart(on bool) error {
	if !on {
		return nil
	}
	return errWindows
}
func Autostart() (bool, error)                          { return false, nil }
func ShowError(string)                                  {}
func Run(context.Context, string, runner.Options) error { return errWindows }
