package tray

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// The test uses its own registry key, so the user's real autostart is never touched.
func TestAutostartRoundTrip(t *testing.T) {
	const key = `Software\MotorTownFleetAgentTest`
	t.Cleanup(func() { _ = registry.DeleteKey(registry.CURRENT_USER, key) })
	check := func(want bool) {
		t.Helper()
		if on, err := getRun(key); err != nil || on != want {
			t.Fatalf("got %v %v, want %v", on, err, want)
		}
	}
	check(false)
	for _, on := range []bool{true, false, false} {
		if err := setRun(key, on); err != nil {
			t.Fatal(err)
		}
		check(on)
	}
}
