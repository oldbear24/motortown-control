// Package runner connects the agent's parts: receive, decode, sample, queue, upload and
// report. Every stage has its own goroutine and a bounded queue in front of it.
package runner

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/credentials"
	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/agent/spool"
	"github.com/oldbear24/motortown-control/internal/agent/transport"
	"github.com/oldbear24/motortown-control/internal/agent/udp"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	staleAfter     = 5 * time.Second
	heartbeatEvery = 10 * time.Second
	statusEvery    = 2 * time.Second
	rotateBefore   = 30 * 24 * time.Hour
	blockedRetry   = 5 * time.Minute
	batchesPerTick = 25
)

// Options configure a run.
type Options struct {
	Dir         string
	Version     string
	Demo        bool
	DemoVariant int
	Log         *slog.Logger
	OnStatus    func(diagnostics.Status) // called about every two seconds
}

type runner struct {
	Options
	cfg     config.Config
	client  *transport.Client
	cred    credentials.Credential
	spool   *spool.Spool
	sampler *providers.Sampler
	packets <-chan udp.Datagram
	socket  *udp.Listener

	mu           sync.Mutex
	status       diagnostics.Status
	capabilities []string
	anyPacket    bool
	wake         chan struct{} // asks for an early heartbeat
}

// Run works until the context ends. Only a problem at startup returns an error.
func Run(ctx context.Context, o Options) error {
	cfg, err := config.Load(o.Dir)
	if err != nil {
		return err
	}
	cred, err := credentials.Load(o.Dir)
	if err != nil {
		return err
	}
	if cfg.Demo != o.Demo {
		if cfg.Demo {
			return errors.New("this agent is paired with a demo organization; start it with: agent run --demo")
		}
		return errors.New("demo mode needs an agent that is paired with a demo organization")
	}
	unlock, err := lock(filepath.Join(o.Dir, "agent.lock"))
	if err != nil {
		return errors.New("the agent is already running")
	}
	defer unlock()
	client, err := transport.New(cfg.ServerURL, cred.Token, o.Version)
	if err != nil {
		return err
	}
	sp, err := spool.Open(filepath.Join(o.Dir, "spool"), int64(cfg.SpoolMaxMB)<<20, time.Duration(cfg.SpoolMaxAgeHour)*time.Hour)
	if err != nil {
		return err
	}
	source := protocol.SourceNativeUDP
	if o.Demo {
		source = protocol.SourceSynthetic
	}
	r := &runner{Options: o, cfg: cfg, client: client, cred: cred, spool: sp, wake: make(chan struct{}, 1),
		sampler: providers.NewSampler(time.Duration(cfg.SampleMillis)*time.Millisecond, source, cfg.ShareMoney, func() (string, int64, error) {
			n, err := config.NextOrdinal(o.Dir)
			return uuid.NewString(), n, err
		})}
	r.status = diagnostics.Status{PID: os.Getpid(), Version: o.Version, StartedAt: time.Now().UTC(), Demo: o.Demo,
		Connection: diagnostics.Connecting, GameState: protocol.GameNoData, Invalid: map[string]int64{}, ListenAddress: cfg.ListenAddress}

	var wg sync.WaitGroup
	if o.Demo {
		sim, err := providers.NewSimulator(o.DemoVariant)
		if err != nil {
			return err
		}
		ch := make(chan udp.Datagram, 16)
		r.packets, r.status.ListenAddress = ch, "simulator"
		wg.Go(func() { simulate(ctx, sim, ch) })
	} else {
		if r.socket, err = udp.Listen(cfg.ListenAddress); err != nil {
			return errors.New("cannot listen on " + cfg.ListenAddress + ": another program uses this port")
		}
		r.packets = r.socket.C()
		wg.Go(func() {
			if err := r.socket.Run(ctx); err != nil {
				o.Log.Error("receiving stopped", "error", err)
			}
		})
	}
	o.Log.Info("agent started", "version", o.Version, "listen", r.status.ListenAddress, "demo", o.Demo)
	wg.Go(func() { r.process(ctx) })
	wg.Go(func() { r.every(ctx, time.Duration(cfg.UploadMillis)*time.Millisecond, nil, r.uploader()) })
	wg.Go(func() { r.every(ctx, heartbeatEvery, r.wake, r.heartbeat) })
	wg.Go(func() { r.every(ctx, time.Hour, nil, r.rotate) })
	wg.Go(func() { r.every(ctx, statusEvery, nil, func(context.Context) { r.publish(false) }) })
	wg.Wait()

	// Everything has stopped. Send the end of the session if possible, otherwise keep it.
	for _, out := range r.sampler.Close() {
		r.queue(out)
	}
	final, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	r.uploader()(final)
	if err := r.spool.Close(); err != nil {
		o.Log.Error("the offline queue could not be saved", "error", err)
	}
	r.publish(true)
	o.Log.Info("agent stopped")
	return nil
}

func simulate(ctx context.Context, sim *providers.Simulator, ch chan<- udp.Datagram) {
	defer close(ch)
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	last := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			select {
			case ch <- udp.Datagram{Data: sim.Step(min(now.Sub(last).Seconds(), 1)), At: now}:
			default:
			}
			last = now
		}
	}
}

func (r *runner) every(ctx context.Context, d time.Duration, wake <-chan struct{}, f func(context.Context)) {
	t := time.NewTicker(d)
	defer t.Stop()
	f(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-wake:
		}
		f(ctx)
	}
}

func (r *runner) queue(out providers.Output) {
	if err := r.spool.Add(out); err != nil {
		r.Log.Error("the offline queue cannot be written", "error", err)
	}
}

func (r *runner) process(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case d, ok := <-r.packets:
			if !ok {
				return
			}
			r.handle(d)
		case now := <-tick.C:
			for _, out := range r.sampler.Expire(now) {
				r.queue(out)
			}
			r.updateGame(now)
		}
	}
}

func reason(err error) string {
	for _, known := range []error{decoder.ErrForza, decoder.ErrTooShort, decoder.ErrTooLong, decoder.ErrMagic, decoder.ErrMajor,
		decoder.ErrLength, decoder.ErrNonFinite, decoder.ErrImplausible} {
		if errors.Is(err, known) {
			return known.Error() // a fixed set, so the counters stay bounded
		}
	}
	return "other"
}

func (r *runner) handle(d udp.Datagram) {
	p, err := decoder.Decode(d.Data)
	if err != nil {
		r.mu.Lock()
		r.anyPacket = true
		r.status.Invalid[reason(err)]++
		r.mu.Unlock()
		return
	}
	outs, err := r.sampler.Push(p, d.At)
	if err != nil {
		r.mu.Lock()
		r.status.Invalid["value out of range"]++
		r.mu.Unlock()
		r.Log.Warn("sample rejected", "error", err)
	}
	for _, out := range outs {
		if out.Sample != nil {
			r.addCapabilities(providers.Capabilities(out.Sample))
		}
		r.queue(out)
	}
	r.mu.Lock()
	r.anyPacket = true
	at := d.At.UTC()
	r.status.LastValidPacket = &at
	r.status.DetectedFormat = "Motor Town native " + p.Version()
	if r.Demo {
		r.status.Packets++
		r.status.Bytes += int64(len(d.Data))
	}
	r.mu.Unlock()
	r.updateGame(d.At)
}

func (r *runner) addCapabilities(names []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range names {
		if !slices.Contains(r.capabilities, n) {
			r.capabilities = append(r.capabilities, n)
		}
	}
}

func (r *runner) updateGame(now time.Time) {
	r.mu.Lock()
	state := protocol.GameNoData
	switch last := r.status.LastValidPacket; {
	case last != nil && now.Sub(*last) <= staleAfter:
		state = protocol.GameReceiving
	case last != nil:
		state = protocol.GameInterrupted
	case r.anyPacket:
		state = protocol.GameInvalidData
	}
	changed := state != r.status.GameState
	r.status.GameState = state
	r.mu.Unlock()
	if changed {
		select {
		case r.wake <- struct{}{}:
		default:
		}
	}
}

// uploader returns the upload step with its own backoff state.
func (r *runner) uploader() func(context.Context) {
	backoff := transport.Backoff{Min: time.Second, Max: time.Minute}
	var notBefore time.Time
	return func(ctx context.Context) {
		if time.Now().Before(notBefore) {
			return
		}
		for range batchesPerTick {
			item, err := r.spool.Next()
			if err != nil {
				r.Log.Error("a queued batch could not be read", "error", err)
				continue
			}
			if item == nil {
				return
			}
			item.Batch.SentAt = r.sampler.Wall(time.Now())
			start := time.Now()
			ack, err := r.client.Send(ctx, &item.Batch)
			if err == nil {
				backoff.Reset()
				r.spool.Done(item, false)
				r.connected(time.Since(start))
				if ack.Rejected > 0 {
					r.Log.Warn("the server rejected samples", "count", ack.Rejected)
				}
				continue
			}
			var fail *transport.Error
			if errors.As(err, &fail) && fail.Kind == transport.Permanent {
				r.Log.Error("a batch was rejected and dropped", "error", err, "samples", len(item.Batch.Samples))
				r.spool.Done(item, true)
				r.setConnection(diagnostics.Online, err)
				continue
			}
			if perr := r.spool.Persist(); perr != nil {
				r.Log.Error("the offline queue cannot be written", "error", perr)
			}
			if ctx.Err() != nil {
				return
			}
			notBefore = time.Now().Add(r.failed(err, &backoff))
			return
		}
	}
}

// failed records a failed request and returns the waiting time.
func (r *runner) failed(err error, backoff *transport.Backoff) time.Duration {
	var fail *transport.Error
	if errors.As(err, &fail) && fail.Kind == transport.Unauthorized {
		r.setConnection(diagnostics.Unauthorized, err)
		return blockedRetry
	}
	r.setConnection(diagnostics.Offline, err)
	if fail != nil {
		return backoff.Next(fail.RetryAfter)
	}
	return backoff.Next(0)
}

func (r *runner) setConnection(state string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.status.Connection != state {
		r.Log.Info("connection changed", "state", state, "error", err)
	}
	r.status.Connection = state
	r.status.LastError = ""
	if err != nil {
		r.status.LastError = err.Error()
	}
}

func (r *runner) connected(latency time.Duration) {
	r.setConnection(diagnostics.Online, nil)
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	r.status.LastUpload = &now
	r.status.UploadLatencyMs = protocol.Ptr(latency.Milliseconds())
}

func (r *runner) snapshot() diagnostics.Status {
	queued, dropped, bytes := r.spool.Stats()
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.status
	s.Invalid = map[string]int64{}
	for k, v := range r.status.Invalid {
		s.Invalid[k] = v
	}
	if r.socket != nil {
		s.Packets, s.Bytes, s.ReceiveDropped = r.socket.Packets.Load(), r.socket.Bytes.Load(), r.socket.Dropped.Load()
	}
	s.QueuedSamples, s.DroppedSamples, s.SpoolBytes, s.UpdatedAt = queued, dropped, bytes, time.Now().UTC()
	return s
}

func (r *runner) publish(stopped bool) {
	s := r.snapshot()
	s.Stopped = stopped
	if err := diagnostics.Write(r.Dir, s); err != nil {
		r.Log.Warn("status could not be written", "error", err)
	}
	if r.OnStatus != nil {
		r.OnStatus(s)
	}
}

func (r *runner) heartbeat(ctx context.Context) {
	s := r.snapshot()
	r.mu.Lock()
	caps := slices.Clone(r.capabilities)
	r.mu.Unlock()
	invalid := int64(0)
	for _, n := range s.Invalid {
		invalid += n
	}
	ack, err := r.client.Heartbeat(ctx, protocol.Heartbeat{
		SentAt: r.sampler.Wall(time.Now()), Version: r.Version, Platform: runtime.GOOS + "/" + runtime.GOARCH, GameState: s.GameState,
		DetectedFormat: s.DetectedFormat, LastPacketAt: s.LastValidPacket, PacketsReceived: s.Packets, PacketsInvalid: invalid,
		QueuedSamples: s.QueuedSamples, DroppedSamples: s.DroppedSamples, UploadLatencyMs: s.UploadLatencyMs,
		ListenAddress: s.ListenAddress, DemoMode: r.Demo, Capabilities: caps,
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		r.failed(err, &transport.Backoff{Min: time.Second, Max: time.Second})
		return
	}
	r.setConnection(diagnostics.Online, nil)
	r.mu.Lock()
	r.status.SharePosition = &ack.SharePosition
	r.mu.Unlock()
}

// rotate replaces the credential well before it expires.
func (r *runner) rotate(ctx context.Context) {
	if time.Until(r.cred.ExpiresAt) > rotateBefore {
		return
	}
	res, err := r.client.Rotate(ctx)
	if err != nil {
		r.Log.Warn("the credential could not be renewed", "error", err)
		return
	}
	next := credentials.Credential{Token: res.Token, ExpiresAt: res.ExpiresAt}
	// Save first: the old credential stays valid until the new one is used.
	if err := credentials.Save(r.Dir, next); err != nil {
		r.Log.Error("the renewed credential could not be saved", "error", err)
		return
	}
	r.cred = next
	r.client.SetToken(next.Token)
	r.Log.Info("credential renewed", "expires", next.ExpiresAt)
}
