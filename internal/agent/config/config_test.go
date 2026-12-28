package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServerURL(t *testing.T) {
	for url, ok := range map[string]bool{
		"https://fleet.example.com": true, "https://fleet.example.com:8443": true, "http://localhost:8090": true, "http://127.0.0.1:8090": true,
		"http://fleet.example.com": false, "http://192.168.1.5:8090": false, "ftp://localhost": false, "fleet.example.com": false,
		"https://user:pw@fleet.example.com": false, "https://fleet.example.com?x=1": false, "": false,
	} {
		if err := CheckServerURL(url); (err == nil) != ok {
			t.Errorf("%q: %v", url, err)
		}
	}
}

func TestValidate(t *testing.T) {
	for name, c := range map[string]struct {
		mutate func(*Config)
		ok     bool
	}{
		"defaults":      {func(*Config) {}, true},
		"network":       {func(c *Config) { c.ListenAddress = "0.0.0.0:33330" }, false},
		"opted in":      {func(c *Config) { c.ListenAddress, c.AllowLAN = "0.0.0.0:33330", true }, true},
		"low port":      {func(c *Config) { c.ListenAddress = "127.0.0.1:80" }, false},
		"host name":     {func(c *Config) { c.ListenAddress = "localhost:33330" }, false},
		"no storage":    {func(c *Config) { c.StoreMaxMB = 0 }, false},
		"too many msgs": {func(c *Config) { c.SampleMillis = 10 }, false},
	} {
		cfg := Default()
		c.mutate(&cfg)
		if err := cfg.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestOrdinalGrowsAcrossRestarts(t *testing.T) {
	dir := t.TempDir()
	for want := int64(1); want <= 3; want++ {
		if n, err := NextOrdinal(dir); err != nil || n != want {
			t.Fatalf("%d %v", n, err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "session-ordinal"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NextOrdinal(dir); err == nil {
		t.Fatal("a damaged counter must not restart at 1")
	}
}
