//go:build !windows

package tray

// Beep does nothing on this system.
func Beep() {}
