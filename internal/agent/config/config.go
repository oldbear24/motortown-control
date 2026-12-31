// Package config stores the agent's ordinary settings. It never contains secrets.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Config is saved as config.json in the data directory.
type Config struct {
	ServerURL     string `json:"serverUrl"`
	AgentID       string `json:"agentId"`
	CompanyName   string `json:"companyName"`
	Demo          bool   `json:"demo"`
	ListenAddress string `json:"listenAddress"`
	// AllowLAN must be set to receive telemetry from another PC.
	AllowLAN bool `json:"allowLan"`
	// ShareMoney includes the player's balance. It is off unless the user enables it.
	ShareMoney   bool `json:"shareMoney"`
	SampleMillis int  `json:"sampleMillis"`
	UploadMillis int  `json:"uploadMillis"`
	StoreMaxMB   int  `json:"storeMaxMb"`
	// Sound plays a tone with a new warning.
	Sound bool `json:"sound"`
	// Voice reads directions and warnings aloud. It is off unless the user enables it.
	Voice bool `json:"voice"`
	// CB is the switch of the CB radio, and CBChannel what it is tuned to.
	CB        bool `json:"cb"`
	CBChannel int  `json:"cbChannel"`
	// AutoUpdate installs newer versions of the app while it is not needed.
	AutoUpdate bool `json:"autoUpdate"`
	// LastServer fills the form after a disconnect.
	LastServer string `json:"lastServer"`
}

// Connected reports whether the app belongs to an organization.
func (c Config) Connected() bool { return c.ServerURL != "" && c.AgentID != "" }

// Default returns safe defaults.
func Default() Config {
	return Config{ListenAddress: "127.0.0.1:33330", SampleMillis: 1000, UploadMillis: 1000, StoreMaxMB: 500, AutoUpdate: true, Sound: true, CB: true, CBChannel: 19}
}

// Dir returns the per-user data directory. MTFLEET_AGENT_DIR overrides it, for tests and
// for running several agents.
func Dir() (string, error) {
	if d := os.Getenv("MTFLEET_AGENT_DIR"); d != "" {
		return d, nil
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		var err error
		if base, err = os.UserConfigDir(); err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "MotorTownFleetAgent"), nil
}

// Load reads the configuration. A missing file yields the defaults.
func Load(dir string) (Config, error) {
	c := Default()
	raw, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("config.json is damaged: %w", err)
	}
	return c, c.Validate()
}

// Validate checks all values.
func (c *Config) Validate() error {
	if c.ServerURL != "" {
		if err := CheckServerURL(c.ServerURL); err != nil {
			return err
		}
	}
	host, port, err := net.SplitHostPort(c.ListenAddress)
	if err != nil {
		return errors.New("listenAddress must look like 127.0.0.1:33330")
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return errors.New("listenAddress needs an IP address")
	}
	if !ip.IsLoopback() && !c.AllowLAN {
		return errors.New("listening on the network needs allowLan: true in config.json")
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1024 || n > 65535 {
		return errors.New("the UDP port must be between 1024 and 65535")
	}
	if c.SampleMillis < 200 || c.SampleMillis > 10_000 || c.UploadMillis < 500 || c.UploadMillis > 60_000 {
		return errors.New("sampleMillis or uploadMillis is out of range")
	}
	if c.CBChannel < 1 || c.CBChannel > 40 {
		return errors.New("cbChannel must be between 1 and 40")
	}
	if c.StoreMaxMB < 10 || c.StoreMaxMB > 100_000 {
		return errors.New("storeMaxMb is out of range")
	}
	return nil
}

// CheckServerURL requires HTTPS. Plain HTTP is allowed only on this computer, because the
// credential would otherwise cross the network unprotected.
func CheckServerURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("enter the server address, for example https://fleet.example.com")
	}
	if u.Scheme == "https" {
		return nil
	}
	ip, err := netip.ParseAddr(u.Hostname())
	if u.Scheme == "http" && (u.Hostname() == "localhost" || (err == nil && ip.IsLoopback())) {
		return nil
	}
	return errors.New("the server address must start with https://")
}

// Save writes the configuration atomically.
func Save(dir string, c Config) error {
	if err := c.Validate(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return WriteFile(filepath.Join(dir, "config.json"), raw)
}

// WriteFile replaces a file atomically, so that a crash leaves the old or the new content.
func WriteFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails after a successful rename, which is fine
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	// Virus scanners briefly lock new files on Windows.
	for attempt := 0; ; attempt++ {
		if err = os.Rename(tmp.Name(), path); err == nil || attempt == 5 {
			return err
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// NextOrdinal returns a number that grows with every telemetry session and survives
// restarts. The server uses it for ordering, independently of the PC clock.
func NextOrdinal(dir string) (int64, error) {
	path := filepath.Join(dir, "session-ordinal")
	var n int64
	raw, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return 0, err
	default:
		if n, err = strconv.ParseInt(string(raw), 10, 64); err != nil || n < 0 {
			return 0, errors.New("session-ordinal is damaged; unpair and pair the agent again")
		}
	}
	n++
	return n, WriteFile(path, []byte(strconv.FormatInt(n, 10)))
}
