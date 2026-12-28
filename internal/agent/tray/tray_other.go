//go:build !windows

// Package tray shows the app in the notification area. It is available on Windows only.
package tray

import "errors"

// Available tells whether this system has a notification area and a start at login.
const Available = false

// SetAutostart is not available here.
func SetAutostart(on bool) error {
	if !on {
		return nil
	}
	return errors.New("only available on Windows")
}

// Autostart is always off here.
func Autostart() (bool, error) { return false, nil }
