// Package transport talks to the server.
package transport

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/maps"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const prefix = "/api/fleet/v1"

// Kind tells the caller how to react to a failure.
type Kind int

const (
	Transient    Kind = iota // retry with backoff
	Permanent                // this request can never succeed
	Unauthorized             // the credential was revoked or has expired
)

// Error is a failed request. It never contains the credential.
type Error struct {
	Kind       Kind
	Status     int
	Code       string
	Message    string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Status == 0 {
		return e.Message
	}
	return fmt.Sprintf("%s (HTTP %d %s)", e.Message, e.Status, e.Code)
}

// Client sends requests to one server.
type Client struct {
	base    string
	version string
	http    *http.Client
	mu      sync.RWMutex
	token   string
}

// New creates a client. Certificates are always validated and redirects are not
// followed, so that the credential only ever reaches the configured server.
func New(server, token, version string) (*Client, error) {
	if err := config.CheckServerURL(server); err != nil {
		return nil, err
	}
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	t.ResponseHeaderTimeout = 10 * time.Second
	return &Client{base: strings.TrimRight(server, "/") + prefix, version: version, token: token,
		http: &http.Client{Transport: t, Timeout: 15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

// SetToken replaces the credential after a rotation.
func (c *Client) SetToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.token = token
}

func (c *Client) post(ctx context.Context, path string, auth bool, in, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return &Error{Kind: Permanent, Message: "the request could not be encoded"}
	}
	return c.do(ctx, http.MethodPost, path, auth, bytes.NewReader(raw), out)
}

func (c *Client) get(ctx context.Context, path string, auth bool, out any) error {
	return c.do(ctx, http.MethodGet, path, auth, nil, out)
}

func (c *Client) do(ctx context.Context, method, path string, auth bool, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return &Error{Kind: Permanent, Message: "invalid server address"}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "MotorTownFleetAgent/"+c.version)
	if auth {
		c.mu.RLock()
		req.Header.Set("Authorization", "Bearer "+c.token)
		c.mu.RUnlock()
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var certificate *tls.CertificateVerificationError
		if errors.As(err, &certificate) {
			return &Error{Kind: Transient, Message: "the server's TLS certificate is not valid"}
		}
		return &Error{Kind: Transient, Message: "the server cannot be reached"}
	}
	defer res.Body.Close()
	if w, ok := out.(io.Writer); ok && res.StatusCode == http.StatusOK { // a file
		if n, err := io.Copy(w, io.LimitReader(res.Body, maxFile+1)); err != nil || n > maxFile {
			return &Error{Kind: Transient, Message: "the file could not be loaded"}
		}
		return nil
	}
	answer, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return &Error{Kind: Transient, Message: "the connection was interrupted"}
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(answer, out); err != nil {
			return &Error{Kind: Transient, Status: res.StatusCode, Message: "unexpected answer; is this the right server address?"}
		}
		return nil
	}
	return failure(res, answer)
}

func failure(res *http.Response, body []byte) *Error {
	e := &Error{Status: res.StatusCode, Message: "the server rejected the request"}
	var b protocol.ErrorBody
	if json.Unmarshal(body, &b) == nil && b.Code != "" {
		e.Code, e.Message = b.Code, b.Message
	}
	if s, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = min(time.Duration(s)*time.Second, 10*time.Minute)
	}
	switch {
	case res.StatusCode == http.StatusUnauthorized && e.Code != "":
		e.Kind = Unauthorized
	case e.Code != "" && res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != http.StatusTooManyRequests && res.StatusCode != http.StatusRequestTimeout:
		e.Kind = Permanent
	default:
		// Also covers error pages of a proxy: without our error code, nothing is known
		// about the request itself, so no data is thrown away.
		e.Kind = Transient
	}
	return e
}

// Pair enrolls the agent.
func (c *Client) Pair(ctx context.Context, in protocol.PairRequest) (out protocol.PairResponse, err error) {
	return out, c.post(ctx, "/agents/pair", false, in, &out)
}

// Send uploads a batch. SentAt is set by the caller.
func (c *Client) Send(ctx context.Context, b *protocol.Batch) (out protocol.BatchAck, err error) {
	return out, c.post(ctx, "/agents/telemetry", true, b, &out)
}

// Heartbeat reports the agent's state.
func (c *Client) Heartbeat(ctx context.Context, h protocol.Heartbeat) (out protocol.HeartbeatAck, err error) {
	return out, c.post(ctx, "/agents/heartbeat", true, h, &out)
}

// Rotate requests a new credential.
func (c *Client) Rotate(ctx context.Context) (out protocol.RotateResponse, err error) {
	return out, c.post(ctx, "/agents/rotate", true, struct{}{}, &out)
}

// ServerInfo is the public description of a server.
type ServerInfo struct {
	Version       string  `json:"version"`
	SchemaVersion int     `json:"schemaVersion"`
	MaxAgeHours   float64 `json:"maxAgeHours"`
}

// Info asks a server what it is. It also tells a fleet server from any other website.
func (c *Client) Info(ctx context.Context) (out ServerInfo, err error) {
	if err = c.get(ctx, "/config", false, &out); err == nil && out.SchemaVersion == 0 {
		err = &Error{Kind: Transient, Message: "there is no Motor Town Fleet server at this address"}
	}
	return out, err
}

// Team returns the organization's live state as the server sent it.
func (c *Client) Team(ctx context.Context) (out json.RawMessage, err error) {
	return out, c.get(ctx, "/agents/team", true, &out)
}

// Driven returns a page of the organization's driven roads.
func (c *Client) Driven(ctx context.Context, after int64) (out json.RawMessage, err error) {
	return out, c.get(ctx, "/agents/driven?after="+strconv.FormatInt(after, 10), true, &out)
}

const maxFile = 41 << 20

// Maps describes the organization's map.
func (c *Client) Maps(ctx context.Context) (*maps.World, error) {
	var out maps.World
	err := c.get(ctx, "/agents/maps", true, &out)
	return &out, err
}

// MapFile writes a map image to w.
func (c *Client) MapFile(ctx context.Context, id string, w io.Writer) error {
	return c.get(ctx, "/agents/maps/"+url.PathEscape(id), true, w)
}

// Orders returns the jobs that the driver can take or has taken.
func (c *Client) Orders(ctx context.Context) (json.RawMessage, error) {
	var out json.RawMessage
	err := c.get(ctx, "/agents/orders", true, &out)
	return out, err
}

// Navigate asks for the way to a place, or to the nearest one of a kind. The server uses
// the position for the answer only.
func (c *Client) Navigate(ctx context.Context, in json.RawMessage) (out json.RawMessage, err error) {
	return out, c.post(ctx, "/agents/navigation", true, in, &out)
}

// Distances measures several ways by the known roads.
func (c *Client) Distances(ctx context.Context, in json.RawMessage) (out json.RawMessage, err error) {
	return out, c.post(ctx, "/agents/distances", true, in, &out)
}

// Radio returns the latest messages that the driver has heard on the CB radio.
func (c *Client) Radio(ctx context.Context) (out json.RawMessage, err error) {
	return out, c.get(ctx, "/agents/cb", true, &out)
}

// Talk sends a message on the CB radio.
func (c *Client) Talk(ctx context.Context, in json.RawMessage) (out json.RawMessage, err error) {
	return out, c.post(ctx, "/agents/cb", true, in, &out)
}

// ChangeOrder applies an action to a job.
func (c *Client) ChangeOrder(ctx context.Context, id, action string) error {
	return c.post(ctx, "/agents/orders/"+url.PathEscape(id)+"/"+url.PathEscape(action), true, struct{}{}, nil)
}

// Unpair revokes the agent's own credential.
func (c *Client) Unpair(ctx context.Context) error {
	var out struct {
		Revoked bool `json:"revoked"`
	}
	return c.post(ctx, "/agents/unpair", true, struct{}{}, &out)
}

// Backoff calculates retry delays: exponential with full jitter in the upper half.
type Backoff struct {
	Min, Max time.Duration
	attempt  int
}

// Next returns the next delay and never less than atLeast.
func (b *Backoff) Next(atLeast time.Duration) time.Duration {
	d := b.Max
	if b.attempt < 20 {
		d = min(b.Max, b.Min<<b.attempt)
	}
	b.attempt++
	return max(atLeast, d/2+rand.N(d/2+1))
}

// Reset is called after a success.
func (b *Backoff) Reset() { b.attempt = 0 }
