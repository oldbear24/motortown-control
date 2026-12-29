// Package speech reads short sentences aloud with the voices of Windows. The game may fill
// the screen, and the window of the app may be closed.
package speech

import "time"

// Voice describes the voice that is used.
type Voice struct {
	Available bool   `json:"available"`
	Name      string `json:"name"`
	// English is false when Windows has no English voice. The sentences are English, so
	// another voice pronounces them badly.
	English bool `json:"english"`
}

const (
	waiting  = 4
	tooLate  = 5 * time.Second // directions are useless after that
	language = "409"           // English (United States), the voice that Windows installs most
)

type sentence struct {
	text string
	at   time.Time
}
