//go:build !windows

package speech

// Say does nothing on this system.
func Say(string) {}

// Info returns no voice on this system.
func Info() Voice { return Voice{} }
