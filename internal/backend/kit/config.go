// Package kit contains the small helpers shared by all backend features.
package kit

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is read from the environment. See .env.example.
type Config struct {
	PublicURL           string
	HTTPAddr            string
	DataDir             string
	PublicDir           string
	EncryptionKey       []byte // nil when not configured: features that need it stay disabled
	AllowRegistration   bool
	DiscordClientID     string // sign-in with Discord is available when both are set
	DiscordClientSecret string
	DiscordSignup       bool // false: Discord accounts need an invitation or an existing account
	TrustedProxyHeader  string
	SuperuserIPs        []string
	BackupCron          string
	BackupKeep          int

	SampleRetention   time.Duration
	TrackRetention    time.Duration
	StaleAfter        time.Duration
	LostAfter         time.Duration
	AgentOfflineAfter time.Duration
	SessionTimeout    time.Duration
	PairingTTL        time.Duration
	InviteTTL         time.Duration
	AgentTokenTTL     time.Duration
}

// DefaultConfig holds safe defaults.
func DefaultConfig() Config {
	return Config{
		PublicURL: "http://localhost:8090", HTTPAddr: "127.0.0.1:8090", DataDir: "./pb_data", PublicDir: "./web/dist",
		BackupKeep: 7, DiscordSignup: true,
		SampleRetention: 24 * time.Hour, TrackRetention: 30 * 24 * time.Hour,
		StaleAfter: 5 * time.Second, LostAfter: 15 * time.Second, AgentOfflineAfter: 45 * time.Second,
		SessionTimeout: 15 * time.Minute, PairingTTL: 10 * time.Minute, InviteTTL: 7 * 24 * time.Hour,
		AgentTokenTTL: 90 * 24 * time.Hour,
	}
}

// ConfigFromEnv applies environment overrides and rejects invalid values.
func ConfigFromEnv() (Config, error) {
	c := DefaultConfig()
	var errs []error
	str := func(key string, dst *string) {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			*dst = v
		}
	}
	dur := func(key string, dst *time.Duration, min time.Duration) {
		v := strings.TrimSpace(os.Getenv(key))
		if v == "" {
			return
		}
		d, err := time.ParseDuration(v)
		if err != nil || d < min {
			errs = append(errs, fmt.Errorf("%s: expected a duration of at least %s", key, min))
			return
		}
		*dst = d
	}
	str("APP_PUBLIC_URL", &c.PublicURL)
	str("APP_HTTP_ADDR", &c.HTTPAddr)
	str("PB_DATA_DIR", &c.DataDir)
	str("APP_PUBLIC_DIR", &c.PublicDir)
	str("APP_TRUSTED_PROXY_HEADER", &c.TrustedProxyHeader)
	str("APP_BACKUP_CRON", &c.BackupCron)
	str("APP_DISCORD_CLIENT_ID", &c.DiscordClientID)
	str("APP_DISCORD_CLIENT_SECRET", &c.DiscordClientSecret)
	if (c.DiscordClientID == "") != (c.DiscordClientSecret == "") {
		errs = append(errs, errors.New("APP_DISCORD_CLIENT_ID and APP_DISCORD_CLIENT_SECRET must be set together"))
	}
	dur("APP_SAMPLE_RETENTION", &c.SampleRetention, time.Hour)
	dur("APP_TRACK_RETENTION", &c.TrackRetention, 24*time.Hour)
	dur("APP_STALE_AFTER", &c.StaleAfter, time.Second)
	dur("APP_LOST_AFTER", &c.LostAfter, 2*time.Second)
	dur("APP_AGENT_OFFLINE_AFTER", &c.AgentOfflineAfter, 15*time.Second)
	dur("APP_SESSION_TIMEOUT", &c.SessionTimeout, time.Minute)
	dur("APP_PAIRING_TTL", &c.PairingTTL, time.Minute)
	dur("APP_INVITE_TTL", &c.InviteTTL, time.Hour)
	dur("APP_AGENT_TOKEN_TTL", &c.AgentTokenTTL, 24*time.Hour)
	for key, dst := range map[string]*bool{"APP_ALLOW_REGISTRATION": &c.AllowRegistration, "APP_DISCORD_SIGNUP": &c.DiscordSignup} {
		if v := os.Getenv(key); v != "" {
			b, err := strconv.ParseBool(v)
			if err != nil {
				errs = append(errs, errors.New(key+": expected true or false"))
			}
			*dst = b
		}
	}
	if v := os.Getenv("APP_BACKUP_KEEP"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			errs = append(errs, errors.New("APP_BACKUP_KEEP: expected a positive number"))
		}
		c.BackupKeep = n
	}
	for ip := range strings.SplitSeq(os.Getenv("APP_SUPERUSER_IPS"), ",") {
		if ip = strings.TrimSpace(ip); ip != "" {
			c.SuperuserIPs = append(c.SuperuserIPs, ip)
		}
	}
	if v := strings.TrimSpace(os.Getenv("APP_ENCRYPTION_KEY")); v != "" {
		key, err := parseKey(v)
		if err != nil {
			errs = append(errs, err)
		}
		c.EncryptionKey = key
	}
	if c.LostAfter <= c.StaleAfter {
		errs = append(errs, errors.New("APP_LOST_AFTER must be longer than APP_STALE_AFTER"))
	}
	return c, errors.Join(errs...)
}

// parseKey accepts 32 bytes as hex or base64. The error never contains the value.
func parseKey(v string) ([]byte, error) {
	if b, err := hex.DecodeString(v); err == nil && len(b) == 32 {
		return b, nil
	}
	if b, err := base64.StdEncoding.DecodeString(v); err == nil && len(b) == 32 {
		return b, nil
	}
	return nil, errors.New("APP_ENCRYPTION_KEY: expected 32 bytes encoded as hex or base64")
}
