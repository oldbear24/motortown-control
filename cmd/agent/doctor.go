package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/credentials"
	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/transport"
	"github.com/oldbear24/motortown-control/internal/agent/udp"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func doctor(ctx context.Context, dir, export string) error {
	r := report{CreatedAt: time.Now().UTC(), Version: version, Platform: runtime.GOOS + "/" + runtime.GOARCH}
	add := func(name string, ok bool, detail string) {
		r.Checks = append(r.Checks, check{name, ok, detail})
		fmt.Printf("[%s] %-14s %s\n", map[bool]string{true: " ok ", false: "FAIL"}[ok], name, detail)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		add("Settings", false, err.Error())
		return errors.New("fix the settings first")
	}
	add("Settings", true, "valid, UDP "+cfg.ListenAddress)
	cred, err := credentials.Load(dir)
	if !cfg.Connected() {
		err = nil
	}
	status, running, _ := diagnostics.Read(dir)
	r.Status = status
	r.Status.LastError = "" // may contain names from the server
	r.Status.Company, r.Status.Server = "", ""
	switch {
	case !cfg.Connected():
		add("Pairing", true, "not connected; drives are recorded on this PC only")
	case err != nil:
		add("Pairing", false, err.Error())
	default:
		add("Pairing", true, "credential valid until "+cred.ExpiresAt.Format(time.DateOnly))
	}
	if running {
		add("Agent", true, "running")
		if cfg.Connected() {
			add("Server", status.Connection == diagnostics.Online, status.Connection)
		}
	} else {
		add("Agent", true, "not running; checking directly")
		if err == nil && cfg.Connected() {
			client, cerr := transport.New(cfg.ServerURL, cred.Token, version)
			if cerr == nil {
				var ack protocol.HeartbeatAck
				sent := time.Now()
				ack, cerr = client.Heartbeat(ctx, protocol.Heartbeat{SentAt: sent.UTC(), Version: version, Platform: r.Platform,
					GameState: protocol.GameNoData, ListenAddress: cfg.ListenAddress, DemoMode: cfg.Demo})
				if cerr == nil {
					skew := time.Since(ack.ServerTime).Round(time.Second)
					add("Clock", skew.Abs() < time.Minute, fmt.Sprintf("differs from the server by %s", skew.Abs()))
				}
			}
			if cerr != nil {
				add("Server", false, cerr.Error())
			} else {
				add("Server", true, "reachable, credential accepted")
			}
		}
	}
	if cfg.Demo {
		add("Telemetry", true, "demo organization: simulated data")
	} else if running {
		add("Telemetry", status.GameState == protocol.GameReceiving, diagnostics.GameText(status.GameState))
	} else {
		fmt.Println("Listening for 5 seconds. Drive a vehicle in the game now.")
		listen(ctx, cfg.ListenAddress, 5*time.Second, add)
	}
	ok := !slices.ContainsFunc(r.Checks, func(c check) bool { return !c.OK })
	if !ok && !cfg.Demo {
		printGameSettings(cfg)
	}
	if export != "" {
		raw, err := json.MarshalIndent(r, "", "  ")
		if err != nil {
			return err
		}
		f, err := os.OpenFile(export, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		if _, err := f.Write(raw); err != nil {
			return err
		}
		fmt.Println("Redacted report written to", export)
	}
	if !ok {
		return errors.New("some checks failed")
	}
	return nil
}

func listen(ctx context.Context, address string, d time.Duration, add func(string, bool, string)) {
	l, err := udp.Listen(address)
	if err != nil {
		add("UDP port", false, "in use by another program")
		return
	}
	add("UDP port", true, "free")
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	go func() { _ = l.Run(ctx) }()
	packets, valid, last := 0, 0, error(nil)
	format := ""
	for p := range l.C() {
		packets++
		if pkt, err := decoder.Decode(p.Data); err != nil {
			last = err
		} else {
			valid++
			format = pkt.Version()
		}
	}
	switch {
	case valid > 0:
		add("Telemetry", true, fmt.Sprintf("%d packets, protocol %s", valid, format))
	case packets > 0:
		add("Telemetry", false, fmt.Sprintf("%d packets, none readable: %v", packets, last))
	default:
		add("Telemetry", false, "nothing received")
	}
}

// capture records raw packets for the protocol verification. The file stays on this PC.
func capture(ctx context.Context, dir, out, address string, d time.Duration) error {
	if out == "" {
		return errors.New("name a new file with --out")
	}
	if d <= 0 || d > 10*time.Minute {
		return errors.New("the duration must be at most 10m")
	}
	if address == "" {
		cfg, err := config.Load(dir)
		if err != nil {
			return err
		}
		address = cfg.ListenAddress
	}
	l, err := udp.Listen(address)
	if err != nil {
		return errors.New("the UDP port is in use; stop the agent while capturing")
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriter(f)
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	go func() { _ = l.Run(ctx) }()
	fmt.Printf("Recording %s on %s. Press Ctrl+C to stop early.\n", d, address)

	type span struct{ min, max float64 }
	spans, order := map[string]*span{}, []string{}
	see := func(name string, v float64) {
		s := spans[name]
		if s == nil {
			s = &span{v, v}
			spans[name] = s
			order = append(order, name)
		}
		s.min, s.max = min(s.min, v), max(s.max, v)
	}
	kinds := map[string]int{}
	var first, last time.Time
	n := 0
	for p := range l.C() {
		if n == 0 {
			first = p.At
		}
		n, last = n+1, p.At
		line, err := json.Marshal(map[string]any{"tMs": p.At.Sub(first).Milliseconds(), "hex": hex.EncodeToString(p.Data)})
		if err != nil {
			return err
		}
		if _, err := w.Write(append(line, '\n')); err != nil {
			return err
		}
		pkt, err := decoder.Decode(p.Data)
		if err != nil {
			kinds[fmt.Sprintf("%d bytes, rejected: %v", len(p.Data), err)]++
			continue
		}
		kinds[fmt.Sprintf("%d bytes, protocol %s", len(p.Data), pkt.Version())]++
		see("speed km/h", float64(pkt.SpeedKmh))
		see("rpm", float64(pkt.EngineRPM))
		see("gear", float64(pkt.Gear))
		see("fuel ratio", float64(pkt.FuelRatio))
		see("position X cm", float64(pkt.PositionCm[0]))
		see("position Y cm", float64(pkt.PositionCm[1]))
		if b := pkt.V11; b != nil {
			see("coolant C", float64(b.CoolantTempC))
			see("fuel amount", float64(b.FuelAmount))
			see("odometer km", b.OdometerKm)
			see("gross kg", float64(b.GrossWeightKg))
			see("cargo kg", float64(b.CargoWeightKg))
			kinds["vehicle "+b.VehicleName+" / "+b.VehicleKey]++
		}
		if b := pkt.V12; b != nil {
			see("trailers", float64(b.TrailerCount))
		}
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Printf("\n%d packets", n)
	if s := last.Sub(first).Seconds(); s > 0 {
		fmt.Printf(", %.1f per second", float64(n-1)/s)
	}
	fmt.Println()
	for k, c := range kinds {
		fmt.Printf("  %6d x %s\n", c, k)
	}
	for _, name := range order {
		fmt.Printf("  %-14s %.2f to %.2f\n", name, spans[name].min, spans[name].max)
	}
	fmt.Println(strings.TrimSpace(`
The recording contains your positions, vehicle and money balance. It stays on this PC; do not publish it unchanged.`))
	if n == 0 {
		return errors.New("nothing was received")
	}
	return nil
}
