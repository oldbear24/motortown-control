// Package credentials stores the agent token encrypted for the current Windows user.
package credentials

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
)

// Credential authenticates the agent. It must never be logged.
type Credential struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// String protects against accidental logging.
func (Credential) String() string { return "[credential]" }

// GoString protects against accidental logging with %#v.
func (Credential) GoString() string { return "[credential]" }

// ErrNotPaired means that no credential is stored.
var ErrNotPaired = errors.New("this agent is not paired")

func path(dir string) string { return filepath.Join(dir, "credential.bin") }

// Save encrypts and stores the credential.
func Save(dir string, c Credential) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	sealed, err := protect(raw)
	if err != nil {
		return err
	}
	return config.WriteFile(path(dir), sealed)
}

// Load decrypts the stored credential.
func Load(dir string) (Credential, error) {
	var c Credential
	sealed, err := os.ReadFile(path(dir))
	if errors.Is(err, os.ErrNotExist) {
		return c, ErrNotPaired
	}
	if err != nil {
		return c, err
	}
	raw, err := unprotect(sealed)
	if err != nil {
		return c, errors.New("the stored credential belongs to another Windows user or is damaged; pair the agent again")
	}
	return c, json.Unmarshal(raw, &c)
}

// Delete removes the credential.
func Delete(dir string) error {
	err := os.Remove(path(dir))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
