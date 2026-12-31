// Package runner is the engine of the Windows app and the command line agent. It receives
// and stores telemetry with or without an account. While it is connected to an
// organization, it also uploads. The connection can change while the engine runs.
package runner

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/credentials"
	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/maps"
	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/agent/store"
	"github.com/oldbear24/motortown-control/internal/agent/transport"
	"github.com/oldbear24/motortown-control/internal/agent/udp"
	"github.com/oldbear24/motortown-control/internal/agent/voice"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/warn"
)

const (
	staleAfter     = 5 * time.Second
	heartbeatEvery = 10 * time.Second
	statusEvery    = 2 * time.Second
	processEvery   = 10 * time.Second
	warnEvery      = 2 * time.Second
	warnPause      = 15 * time.Minute
	mapsEvery      = 10 * time.Minute
	mapsWanted     = 10 * time.Second // while somebody looks at the map
	rotateBefore   = 30 * 24 * time.Hour
	blockedRetry   = 5 * time.Minute
	batchesPerTick = 25
)

// Options configure an engine.
type Options struct {
	Dir         string
	Version     string
	Demo        bool // simulated data, kept in a database of its own
	DemoVariant int
	Log         *slog.Logger
	OnStatus    func(diagnostics.Status) // called about every two seconds
	Beep        func()                   // plays the tone of a warning; nil is silent
	Say         func(text string)        // reads a sentence aloud without waiting; nil is silent
	NoReceive   bool                     // only manage the connection; Run must not be called
}

// link is the connection to an organization. It is replaced as a whole.
type link struct {
	client  *transport.Client
	cred    credentials.Credential
	outdate bool // the server does not understand this app
	checked time.Time
}

// Engine is created by Open and works until the context of Run ends.
type Engine struct {
	Options
	Store   *store.Store
	Maps    *maps.Folder
	sampler *providers.Sampler
	socket  *udp.Listener
	unlock  func()

	mu           sync.Mutex
	cfg          config.Config
	link         *link
	status       diagnostics.Status
	capabilities []string
	anyPacket    bool
	packet       *decoder.Packet
	packetAt     time.Time
	login        *login
	wake         chan struct{} // asks for an early heartbeat
	hurry        chan struct{} // asks for an early upload
	maps         chan struct{} // asks for the map images
	mapsAt       time.Time
	warnings     []warn.Warning
	warned       map[string]time.Time // last tone of each kind
	rangeM       *float64
	guide        voice.Choice
	upkeep       voice.Upkeep

	pilot pilot // used by the voice loop only
	radio radio // used by the radio loop only
}

// Open prepares everything that can fail: settings, database and UDP port.
func Open(o Options) (*Engine, error) {
	cfg, err := config.Load(o.Dir)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	unlock, err := lock(filepath.Join(o.Dir, "agent.lock"))
	if err != nil {
		return nil, ErrRunning
	}
	e := &Engine{Options: o, Maps: &maps.Folder{Dir: filepath.Join(o.Dir, "maps")}, cfg: cfg, unlock: unlock,
		wake: make(chan struct{}, 1), hurry: make(chan struct{}, 1), maps: make(chan struct{}, 1)}
	fail := func(err error) (*Engine, error) {
		if e.Store != nil {
			e.Store.Close()
		}
		unlock()
		return nil, err
	}
	if cfg.Connected() {
		if cfg.Demo != o.Demo {
			if cfg.Demo {
				return fail(errors.New("this PC is connected to a demo organization; start with --demo"))
			}
			return fail(errors.New("demo mode needs a demo organization, but this PC is connected to a normal one"))
		}
		cred, err := credentials.Load(o.Dir)
		if err != nil {
			return fail(err)
		}
		client, err := transport.New(cfg.ServerURL, cred.Token, o.Version)
		if err != nil {
			return fail(err)
		}
		e.link = &link{client: client, cred: cred}
	}
	name, source := "drives.db", protocol.SourceNativeUDP
	if o.Demo {
		name, source = "demo.db", protocol.SourceSynthetic
	}
	if e.Store, err = store.Open(filepath.Join(o.Dir, name), int64(cfg.StoreMaxMB)<<20); err != nil {
		return fail(err)
	}
	if n, err := e.Store.ImportSpool(filepath.Join(o.Dir, "spool")); err != nil {
		o.Log.Error("the old offline queue could not be imported", "error", err)
	} else if n > 0 {
		o.Log.Info("old offline queue imported", "samples", n)
	}
	e.sampler = providers.NewSampler(time.Duration(cfg.SampleMillis)*time.Millisecond, source, cfg.ShareMoney, func() (string, int64, error) {
		n, err := config.NextOrdinal(o.Dir)
		return uuid.NewString(), n, err
	})
	e.status = diagnostics.Status{PID: os.Getpid(), Version: o.Version, StartedAt: time.Now().UTC(), Demo: o.Demo, GameState: protocol.GameNoData,
		Invalid: map[string]int64{}, ListenAddress: cfg.ListenAddress, Connection: diagnostics.Local}
	if e.link != nil {
		e.status.Connection, e.status.Company, e.status.Server = diagnostics.Connecting, cfg.CompanyName, cfg.ServerURL
	}
	if o.Demo {
		e.status.ListenAddress = "simulator"
	} else if !o.NoReceive {
		if e.socket, err = udp.Listen(cfg.ListenAddress); err != nil {
			return fail(errors.New("cannot listen on " + cfg.ListenAddress + ": another program uses this port"))
		}
	}
	return e, nil
}

// Release closes an engine that was opened but never run.
func (e *Engine) Release() {
	e.CancelConnect()
	e.Store.Close()
	e.unlock()
}

// ErrRunning means that another instance uses the data directory.
var ErrRunning = errors.New("the agent is already running")

// Run opens an engine and works until the context ends.
func Run(ctx context.Context, o Options) error {
	e, err := Open(o)
	if err != nil {
		return err
	}
	return e.Run(ctx)
}

// Run works until the context ends and then stores everything.
func (e *Engine) Run(ctx context.Context) error {
	defer e.unlock()
	defer e.Store.Close()
	var wg sync.WaitGroup
	var packets <-chan udp.Datagram
	if e.Demo {
		sim, err := providers.NewSimulator(e.DemoVariant)
		if err != nil {
			return err
		}
		ch := make(chan udp.Datagram, 16)
		packets = ch
		wg.Go(func() { simulate(ctx, sim, ch) })
	} else {
		packets = e.socket.C()
		wg.Go(func() {
			if err := e.socket.Run(ctx); err != nil {
				e.Log.Error("receiving stopped", "error", err)
			}
		})
	}
	e.Log.Info("started", "version", e.Version, "listen", e.Status().ListenAddress, "demo", e.Demo, "connection", e.Status().Connection)
	upload := e.uploader()
	wg.Go(func() { e.process(ctx, packets) })
	wg.Go(func() { every(ctx, time.Duration(e.cfg.UploadMillis)*time.Millisecond, e.hurry, upload) })
	wg.Go(func() { every(ctx, heartbeatEvery, e.wake, e.heartbeat) })
	wg.Go(func() { every(ctx, time.Hour, nil, e.rotate) })
	wg.Go(func() { every(ctx, warnEvery, nil, e.warn) })
	wg.Go(func() { every(ctx, voiceEvery, nil, e.lead) })
	wg.Go(func() { every(ctx, radioEvery, nil, e.listen) })
	wg.Go(func() { every(ctx, mapsEvery, e.maps, e.loadMaps) })
	wg.Go(func() { every(ctx, statusEvery, nil, func(context.Context) { e.publish(false) }) })
	wg.Go(func() {
		every(ctx, processEvery, nil, func(context.Context) {
			if err := e.Store.Process(time.Now()); err != nil {
				e.Log.Error("trips could not be calculated", "error", err)
			}
		})
	})
	wg.Wait()
	e.CancelConnect()

	// Everything has stopped. Finish the drive and send its end if that is possible.
	for _, out := range e.sampler.Close() {
		e.queue(out)
	}
	if err := e.Store.Process(time.Now()); err != nil {
		e.Log.Error("trips could not be calculated", "error", err)
	}
	final, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	e.uploader()(final)
	e.publish(true)
	e.Log.Info("stopped")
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

func every(ctx context.Context, d time.Duration, wake <-chan struct{}, f func(context.Context)) {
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

func poke(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

// ---- receiving

func (e *Engine) queue(out providers.Output) {
	if err := e.Store.Add(out); err != nil {
		e.Log.Error("the local database cannot be written", "error", err)
		e.mu.Lock()
		e.status.LastError = "The local database cannot be written. Is the disk full?"
		e.mu.Unlock()
	}
}

func (e *Engine) process(ctx context.Context, packets <-chan udp.Datagram) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case d, ok := <-packets:
			if !ok {
				return
			}
			e.handle(d)
		case now := <-tick.C:
			for _, out := range e.sampler.Expire(now) {
				e.queue(out)
			}
			e.updateGame(now)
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

func (e *Engine) handle(d udp.Datagram) {
	p, err := decoder.Decode(d.Data)
	if err != nil {
		e.mu.Lock()
		e.anyPacket = true
		e.status.Invalid[reason(err)]++
		e.mu.Unlock()
		return
	}
	outs, err := e.sampler.Push(p, d.At)
	if err != nil {
		e.mu.Lock()
		e.status.Invalid["value out of range"]++
		e.mu.Unlock()
		e.Log.Warn("sample rejected", "error", err)
	}
	for _, out := range outs {
		if out.Sample != nil {
			e.addCapabilities(providers.Capabilities(out.Sample))
		}
		e.queue(out)
	}
	e.mu.Lock()
	e.anyPacket = true
	at := d.At.UTC()
	e.packet, e.packetAt = p, d.At
	e.status.LastValidPacket = &at
	e.status.DetectedFormat = "Motor Town native " + p.Version()
	if e.Demo {
		e.status.Packets++
		e.status.Bytes += int64(len(d.Data))
	}
	e.mu.Unlock()
	e.updateGame(d.At)
}

func (e *Engine) addCapabilities(names []string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range names {
		if !slices.Contains(e.capabilities, n) {
			e.capabilities = append(e.capabilities, n)
		}
	}
}

func (e *Engine) updateGame(now time.Time) {
	e.mu.Lock()
	state := protocol.GameNoData
	switch last := e.status.LastValidPacket; {
	case last != nil && now.Sub(*last) <= staleAfter:
		state = protocol.GameReceiving
	case last != nil:
		state = protocol.GameInterrupted
	case e.anyPacket:
		state = protocol.GameInvalidData
	}
	changed := state != e.status.GameState
	e.status.GameState = state
	e.mu.Unlock()
	if changed {
		poke(e.wake)
	}
}

// Live is the newest packet with every value the game sent.
type Live struct {
	Sample   *protocol.Sample `json:"sample"`
	AgeMs    int64            `json:"ageMs"`
	Warnings []warn.Warning   `json:"warnings"`
	RangeM   *float64         `json:"rangeM"` // how far the fuel lasts
}

// Idle returns how long the game has not sent anything.
func (e *Engine) Idle() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.packetAt.IsZero() {
		return time.Since(e.status.StartedAt)
	}
	return time.Since(e.packetAt)
}

// warn looks for new warnings while driving, and reads them aloud or plays a tone.
func (e *Engine) warn(context.Context) {
	l := e.Live()
	if l.Sample == nil || time.Since(l.Sample.CapturedAt) > staleAfter || (l.Sample.Paused != nil && *l.Sample.Paused) {
		e.mu.Lock()
		e.warnings, e.rangeM = nil, nil
		e.mu.Unlock()
		return
	}
	var rangeM *float64
	if t := e.Store.Current(); t != nil {
		rangeM = warn.Range(l.Sample, t.FuelUsedL, t.EnergyUsedKwh, t.DistanceM)
	}
	list := warn.Check(l.Sample, rangeM)
	e.mu.Lock()
	e.warnings, e.rangeM = list, rangeM
	var fresh []string
	if e.warned == nil {
		e.warned = map[string]time.Time{}
	}
	for _, w := range list {
		// A value that moves around its limit must not play a tone again and again.
		if last, ok := e.warned[w.Kind]; !ok || time.Since(last) > warnPause {
			fresh = append(fresh, w.Message)
			e.warned[w.Kind] = time.Now()
		}
	}
	sound, aloud := e.cfg.Sound, e.cfg.Voice && e.Say != nil
	e.mu.Unlock()
	switch {
	case len(fresh) == 0:
	case aloud:
		for _, text := range fresh {
			e.Say(text)
		}
	case sound && e.Beep != nil:
		e.Beep()
	}
}

// Live returns the current values, or an empty value before the first packet.
func (e *Engine) Live() Live {
	e.mu.Lock()
	p, at, warnings, rangeM := e.packet, e.packetAt, e.warnings, e.rangeM
	e.mu.Unlock()
	if p == nil {
		return Live{}
	}
	source := protocol.SourceNativeUDP
	if e.Demo {
		source = protocol.SourceSynthetic
	}
	s := providers.Normalize(p, source, true) // stays on this PC, so the balance may be shown
	s.CapturedAt = at.UTC()
	return Live{Sample: &s, AgeMs: time.Since(at).Milliseconds(), Warnings: warnings, RangeM: rangeM}
}

// ---- uploading

func (e *Engine) current() *link {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.link
}

// ready checks once an hour whether the server understands this app. Nothing is sent to
// an older server, because it would refuse the drives. They stay on this PC meanwhile.
func (e *Engine) ready(ctx context.Context, l *link) error {
	e.mu.Lock()
	checked, outdated := l.checked, l.outdate
	e.mu.Unlock()
	if time.Since(checked) > time.Hour || (outdated && time.Since(checked) > time.Minute) {
		info, err := l.client.Info(ctx)
		if err != nil {
			return err
		}
		outdated = info.SchemaVersion < protocol.SchemaVersion
		e.mu.Lock()
		l.checked, l.outdate = time.Now(), outdated
		e.mu.Unlock()
	}
	if outdated {
		return errOutdated
	}
	return nil
}

var errOutdated = errors.New("the server is older than this app and has to be updated; your drives are kept on this PC")

// uploader returns the upload step with its own backoff state.
func (e *Engine) uploader() func(context.Context) {
	backoff := transport.Backoff{Min: time.Second, Max: time.Minute}
	var notBefore time.Time
	var last *link
	return func(ctx context.Context) {
		l := e.current()
		if l != last {
			last, notBefore = l, time.Time{}
			backoff.Reset()
		}
		if l == nil || time.Now().Before(notBefore) {
			return
		}
		if err := e.ready(ctx, l); err != nil {
			if ctx.Err() == nil {
				notBefore = time.Now().Add(e.failed(l, err, &backoff))
			}
			return
		}
		for range batchesPerTick {
			b, err := e.Store.Next()
			if err != nil {
				e.Log.Error("the queue could not be read", "error", err)
				return
			}
			if b == nil || e.current() != l {
				return
			}
			b.SentAt = e.sampler.Wall(time.Now())
			start := time.Now()
			ack, err := l.client.Send(ctx, b)
			if err == nil {
				backoff.Reset()
				if err := e.Store.Done(b, false); err != nil {
					e.Log.Error("the queue could not be written", "error", err)
					return
				}
				e.uploaded(l, time.Since(start))
				if ack.Rejected > 0 {
					e.Log.Warn("the server rejected samples", "count", ack.Rejected)
				}
				continue
			}
			var fail *transport.Error
			if errors.As(err, &fail) && fail.Kind == transport.Permanent {
				e.Log.Error("a batch was rejected and dropped", "error", err, "samples", len(b.Samples))
				if err := e.Store.Done(b, true); err != nil {
					return
				}
				e.setConnection(l, diagnostics.Online, err)
				continue
			}
			if ctx.Err() == nil {
				notBefore = time.Now().Add(e.failed(l, err, &backoff))
			}
			return
		}
	}
}

// failed records a failed request and returns the waiting time.
func (e *Engine) failed(l *link, err error, backoff *transport.Backoff) time.Duration {
	var fail *transport.Error
	switch {
	case errors.Is(err, errOutdated):
		e.setConnection(l, diagnostics.Outdated, err)
		return time.Minute
	case errors.As(err, &fail) && fail.Kind == transport.Unauthorized:
		e.setConnection(l, diagnostics.Unauthorized, err)
		return blockedRetry
	}
	e.setConnection(l, diagnostics.Offline, err)
	if fail != nil {
		return backoff.Next(fail.RetryAfter)
	}
	return backoff.Next(0)
}

func (e *Engine) setConnection(l *link, state string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link != l {
		return // the answer belongs to an earlier connection
	}
	if e.status.Connection != state {
		e.Log.Info("connection changed", "state", state, "error", err)
	}
	e.status.Connection, e.status.LastError = state, ""
	if err != nil {
		e.status.LastError = err.Error()
	}
}

func (e *Engine) uploaded(l *link, latency time.Duration) {
	e.setConnection(l, diagnostics.Online, nil)
	e.mu.Lock()
	defer e.mu.Unlock()
	now := time.Now().UTC()
	e.status.LastUpload = &now
	e.status.UploadLatencyMs = protocol.Ptr(latency.Milliseconds())
}

func (e *Engine) heartbeat(ctx context.Context) {
	l := e.current()
	if l == nil {
		return
	}
	backoff := &transport.Backoff{Min: time.Second, Max: time.Second}
	if err := e.ready(ctx, l); err != nil {
		if ctx.Err() == nil {
			e.failed(l, err, backoff)
		}
		return
	}
	s := e.Status()
	e.mu.Lock()
	caps := slices.Clone(e.capabilities)
	e.mu.Unlock()
	invalid := int64(0)
	for _, n := range s.Invalid {
		invalid += n
	}
	ack, err := l.client.Heartbeat(ctx, protocol.Heartbeat{
		SentAt: e.sampler.Wall(time.Now()), Version: e.Version, Platform: runtime.GOOS + "/" + runtime.GOARCH, GameState: s.GameState,
		DetectedFormat: s.DetectedFormat, LastPacketAt: s.LastValidPacket, PacketsReceived: s.Packets, PacketsInvalid: invalid,
		QueuedSamples: s.QueuedSamples, DroppedSamples: s.DroppedSamples, UploadLatencyMs: s.UploadLatencyMs,
		ListenAddress: s.ListenAddress, DemoMode: e.Demo, Capabilities: caps,
	})
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		e.failed(l, err, backoff)
		return
	}
	e.setConnection(l, diagnostics.Online, nil)
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link == l {
		e.status.SharePosition, e.status.Company = &ack.SharePosition, ack.CompanyName
	}
}

// rotate replaces the credential well before it expires.
func (e *Engine) rotate(ctx context.Context) {
	l := e.current()
	if l == nil || time.Until(l.cred.ExpiresAt) > rotateBefore {
		return
	}
	res, err := l.client.Rotate(ctx)
	if err != nil {
		e.Log.Warn("the credential could not be renewed", "error", err)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link != l {
		return
	}
	next := credentials.Credential{Token: res.Token, ExpiresAt: res.ExpiresAt}
	// Save first: the old credential stays valid until the new one is used.
	if err := credentials.Save(e.Dir, next); err != nil {
		e.Log.Error("the renewed credential could not be saved", "error", err)
		return
	}
	l.cred = next
	l.client.SetToken(next.Token)
	e.Log.Info("credential renewed", "expires", next.ExpiresAt)
}

// Team returns the organization's live state, or nil without a connection.
func (e *Engine) Team(ctx context.Context) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Team(ctx)
	}
	return nil, nil
}

// Orders returns the open jobs of the organization and the driver's own ones, or nil
// without a connection.
func (e *Engine) Orders(ctx context.Context) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Orders(ctx)
	}
	return nil, nil
}

// Navigate returns the way to a place by the roads that the organization knows.
func (e *Engine) Navigate(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Navigate(ctx, in)
	}
	return nil, errors.New("the app is not connected")
}

// Distances measures several ways by the roads that the organization knows.
func (e *Engine) Distances(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Distances(ctx, in)
	}
	return nil, errors.New("the app is not connected")
}

// Radio returns what the driver has heard on the CB radio during the last minutes, or nil
// without a connection.
func (e *Engine) Radio(ctx context.Context) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Radio(ctx)
	}
	return nil, nil
}

// Talk sends a message to everybody in range.
func (e *Engine) Talk(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Talk(ctx, in)
	}
	return nil, errors.New("the app is not connected")
}

// ChangeOrder takes, releases or finishes a job.
func (e *Engine) ChangeOrder(ctx context.Context, id, action string) error {
	if l := e.current(); l != nil {
		return l.client.ChangeOrder(ctx, id, action)
	}
	return errors.New("the app is not connected")
}

// TeamRoads returns the organization's driven roads, or nil without a connection.
func (e *Engine) TeamRoads(ctx context.Context, after int64) (json.RawMessage, error) {
	if l := e.current(); l != nil {
		return l.client.Driven(ctx, after)
	}
	return nil, nil
}

// World returns the map on this PC and looks for a newer one soon.
func (e *Engine) World() *maps.World {
	e.mu.Lock()
	old := time.Since(e.mapsAt) > mapsWanted
	e.mu.Unlock()
	if old {
		poke(e.maps)
	}
	return e.Maps.World()
}

// loadMaps copies the organization's map images to this PC.
func (e *Engine) loadMaps(ctx context.Context) {
	e.mu.Lock()
	l := e.link
	e.mapsAt = time.Now()
	e.mu.Unlock()
	if l == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if e.ready(ctx, l) != nil {
		return // offline, or an older server without this
	}
	if err := e.Maps.Sync(ctx, l.client, func() bool { return e.current() == l }); err != nil {
		e.Log.Warn("the map images could not be loaded", "error", err)
	}
}

// ---- status and settings

// Status returns a copy of the current state.
func (e *Engine) Status() diagnostics.Status {
	queued, dropped, bytes := e.Store.Stats()
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.status
	s.Invalid = map[string]int64{}
	for k, v := range e.status.Invalid {
		s.Invalid[k] = v
	}
	if e.socket != nil {
		s.Packets, s.Bytes, s.ReceiveDropped = e.socket.Packets.Load(), e.socket.Bytes.Load(), e.socket.Dropped.Load()
	}
	if e.link == nil {
		queued = 0
	}
	s.QueuedSamples, s.DroppedSamples, s.StoreBytes, s.UpdatedAt = queued, dropped, bytes, time.Now().UTC()
	return s
}

// Config returns a copy of the settings.
func (e *Engine) Config() config.Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}

// Configure changes settings. Port and network changes take effect after a restart.
func (e *Engine) Configure(change func(*config.Config)) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	next := e.cfg
	change(&next)
	if err := config.Save(e.Dir, next); err != nil {
		return err
	}
	e.cfg = next
	return nil
}

func (e *Engine) publish(stopped bool) {
	s := e.Status()
	s.Stopped = stopped
	if err := diagnostics.Write(e.Dir, s); err != nil {
		e.Log.Warn("status could not be written", "error", err)
	}
	if e.OnStatus != nil {
		e.OnStatus(s)
	}
}

// ---- connecting

// Pair connects with a code from the website.
func (e *Engine) Pair(ctx context.Context, server, code, name string, withHistory bool) error {
	server = strings.TrimRight(strings.TrimSpace(server), "/")
	client, err := transport.New(server, "", e.Version)
	if err != nil {
		return err
	}
	info, err := client.Info(ctx)
	if err != nil {
		return err
	}
	if info.SchemaVersion < protocol.SchemaVersion {
		return errOutdated
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "My PC"
	}
	res, err := client.Pair(ctx, protocol.PairRequest{Code: code, Name: name, Platform: runtime.GOOS + "/" + runtime.GOARCH, Version: e.Version})
	if err != nil {
		return err
	}
	client.SetToken(res.Token)
	undo := func(err error) error {
		_ = client.Unpair(ctx) // the server must not keep an agent that nobody uses
		return err
	}
	if res.Demo != e.Demo {
		if res.Demo {
			return undo(errors.New("this is a demo organization, which accepts simulated drives only; start the app with --demo"))
		}
		return undo(errors.New("the simulator can only be connected to a demo organization"))
	}
	cred := credentials.Credential{Token: res.Token, ExpiresAt: res.ExpiresAt}
	if err := credentials.Save(e.Dir, cred); err != nil {
		return undo(errors.New("the access key could not be stored on this PC"))
	}
	if err := e.Store.Connected(withHistory); err != nil {
		return undo(err)
	}
	err = e.Configure(func(c *config.Config) {
		c.ServerURL, c.LastServer, c.AgentID, c.CompanyName, c.Demo = server, server, res.AgentID, res.CompanyName, res.Demo
	})
	if err != nil {
		return undo(err)
	}
	e.mu.Lock()
	e.link = &link{client: client, cred: cred, checked: time.Now()}
	e.status.Connection, e.status.Company, e.status.Server, e.status.LastError = diagnostics.Connecting, res.CompanyName, server, ""
	e.mu.Unlock()
	poke(e.wake)
	poke(e.hurry)
	poke(e.maps)
	e.Log.Info("connected to an organization", "history", withHistory)
	return nil
}

// Disconnect gives up the access and returns to local operation. Drives stay on this PC.
// told is false when the server could not be informed.
func (e *Engine) Disconnect(ctx context.Context) (told bool, err error) {
	e.mu.Lock()
	l := e.link
	e.link = nil
	e.guide = voice.Choice{} // the place may belong to the organization
	e.status.Connection, e.status.Company, e.status.Server, e.status.LastError, e.status.SharePosition = diagnostics.Local, "", "", "", nil
	e.mu.Unlock()
	if l != nil {
		told = l.client.Unpair(ctx) == nil
	}
	e.Maps.Clear() // they belong to the organization
	err = errors.Join(credentials.Delete(e.Dir), e.Configure(func(c *config.Config) { c.ServerURL, c.AgentID, c.CompanyName, c.Demo = "", "", "", false }))
	return told, err
}
