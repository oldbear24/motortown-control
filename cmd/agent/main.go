// Command agent receives Motor Town telemetry on this PC and sends it to the fleet server.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/credentials"
	"github.com/oldbear24/motortown-control/internal/agent/diagnostics"
	"github.com/oldbear24/motortown-control/internal/agent/runner"
	"github.com/oldbear24/motortown-control/internal/agent/transport"
	"github.com/oldbear24/motortown-control/internal/agent/tray"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Set by the release build. The windowed build uses "tray" as default command.
var (
	version        = "0.1.0-dev"
	defaultCommand = "help"
)

const usage = `Motor Town Fleet Agent

  agent pair --server https://fleet.example.com   connect this PC to your organization
  agent run                                       receive and send telemetry
  agent tray                                      the same with an icon in the notification area
  agent status                                    show what the running agent is doing
  agent doctor [--export report.json]             check the setup step by step
  agent capture --out FILE [--duration 60s]       record raw packets on this PC only
  agent set KEY VALUE                             change a setting (port, share-money, allow-lan)
  agent autostart on|off|status                   start the tray at login
  agent unpair                                    revoke access and remove local data
  agent version
`

func main() {
	args := os.Args[1:]
	command := defaultCommand
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	if err := execute(command, args); err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "Error:", err)
		if defaultCommand == "tray" {
			tray.ShowError(err.Error())
		}
		os.Exit(1)
	}
}

func execute(command string, args []string) error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	switch command {
	case "pair":
		server := fs.String("server", "", "server address, for example https://fleet.example.com")
		name := fs.String("name", "", "name of this PC in the dashboard")
		if err := fs.Parse(args); err != nil {
			return err
		}
		return pair(ctx, dir, *server, *name)
	case "run", "tray":
		demo := fs.Bool("demo", false, "send simulated data to a demo organization")
		variant := fs.Int("vehicle", 0, "simulated vehicle, 0 to 2 (demo mode only)")
		if err := fs.Parse(args); err != nil {
			return err
		}
		return run(ctx, dir, command == "tray", *demo, *variant)
	case "status":
		s, running, err := diagnostics.Read(dir)
		if err != nil {
			return err
		}
		diagnostics.Print(os.Stdout, s, running)
		return nil
	case "doctor":
		export := fs.String("export", "", "write a redacted report to this new file")
		if err := fs.Parse(args); err != nil {
			return err
		}
		return doctor(ctx, dir, *export)
	case "capture":
		out := fs.String("out", "", "new file for the recording")
		listen := fs.String("listen", "", "UDP address; default is the configured one")
		duration := fs.Duration("duration", time.Minute, "length of the recording, at most 10m")
		if err := fs.Parse(args); err != nil {
			return err
		}
		return capture(ctx, dir, *out, *listen, *duration)
	case "set":
		if len(args) != 2 {
			return errors.New("usage: agent set port|share-money|allow-lan VALUE")
		}
		return set(dir, args[0], args[1])
	case "autostart":
		if len(args) != 1 {
			return errors.New("usage: agent autostart on|off|status")
		}
		return autostart(args[0])
	case "unpair":
		return unpair(ctx, dir)
	case "version":
		fmt.Printf("%s (schema %d, %s/%s)\n", version, protocol.SchemaVersion, runtime.GOOS, runtime.GOARCH)
		return nil
	case "help", "-h", "--help":
		fmt.Print(usage)
		return nil
	}
	fmt.Print(usage)
	return fmt.Errorf("unknown command %q", command)
}

func pair(ctx context.Context, dir, server, name string) error {
	in := bufio.NewReader(os.Stdin)
	ask := func(prompt string) string {
		fmt.Print(prompt)
		line, _ := in.ReadString('\n')
		return strings.TrimSpace(line)
	}
	if _, err := credentials.Load(dir); err == nil {
		return errors.New("this PC is already paired; run \"agent unpair\" first")
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	if server == "" {
		server = ask("Server address (https://...): ")
	}
	if err := config.CheckServerURL(server); err != nil {
		return err
	}
	if name == "" {
		if name = ask("Name for this PC in the dashboard [My PC]: "); name == "" {
			name = "My PC"
		}
	}
	// The code is read from standard input, so that it is not stored in the shell history.
	code := ask("Pairing code from the dashboard: ")
	client, err := transport.New(server, "", version)
	if err != nil {
		return err
	}
	res, err := client.Pair(ctx, protocol.PairRequest{Code: code, Name: name, Platform: runtime.GOOS + "/" + runtime.GOARCH, Version: version})
	if err != nil {
		return err
	}
	if err := credentials.Save(dir, credentials.Credential{Token: res.Token, ExpiresAt: res.ExpiresAt}); err != nil {
		return fmt.Errorf("the credential could not be stored: %w", err)
	}
	cfg.ServerURL, cfg.AgentID, cfg.CompanyName, cfg.Demo = strings.TrimRight(server, "/"), res.AgentID, res.CompanyName, res.Demo
	if err := config.Save(dir, cfg); err != nil {
		return err
	}
	fmt.Printf("\nPaired with %q.\n", res.CompanyName)
	if res.Demo {
		fmt.Println("This is a demo organization. Start the simulator with: agent run --demo")
		return nil
	}
	fmt.Println("Start the agent with: agent run")
	printGameSettings(cfg)
	return nil
}

func printGameSettings(cfg config.Config) {
	host, port, _ := strings.Cut(cfg.ListenAddress, ":")
	if host == "0.0.0.0" {
		host = "the IP address of this PC"
	}
	fmt.Printf("\nIn Motor Town open Options > Gameplay and set:\n  Enable Telemetry Output    on\n  Telemetry Output Format    Motor Town v1\n"+
		"  Telemetry Target Address   %s\n  Telemetry Port             %s\nThen take the driver's seat of a vehicle.\n", host, port)
}

func logger(dir string, console bool) (*slog.Logger, io.Closer, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	file, err := diagnostics.OpenLog(filepath.Join(dir, "agent.log"), 2<<20)
	if err != nil {
		return nil, nil, err
	}
	var w io.Writer = file
	if console {
		w = io.MultiWriter(file, os.Stderr)
	}
	return slog.New(slog.NewTextHandler(w, nil)), file, nil
}

func run(ctx context.Context, dir string, withTray, demo bool, variant int) error {
	log, file, err := logger(dir, !withTray)
	if err != nil {
		return err
	}
	defer file.Close()
	o := runner.Options{Dir: dir, Version: version, Demo: demo, DemoVariant: variant, Log: log}
	if !withTray {
		return runner.Run(ctx, o)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	return tray.Run(ctx, cfg.ServerURL, o)
}

func set(dir, key, value string) error {
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	on := value == "on" || value == "true" || value == "yes"
	switch key {
	case "port":
		host, _, _ := strings.Cut(cfg.ListenAddress, ":")
		cfg.ListenAddress = host + ":" + value
	case "share-money":
		cfg.ShareMoney = on
	case "allow-lan":
		cfg.AllowLAN = on
		_, port, _ := strings.Cut(cfg.ListenAddress, ":")
		cfg.ListenAddress = map[bool]string{true: "0.0.0.0:", false: "127.0.0.1:"}[on] + port
	default:
		return errors.New("known settings: port, share-money, allow-lan")
	}
	if err := config.Save(dir, cfg); err != nil {
		return err
	}
	fmt.Println("Saved. Restart the agent to apply the change.")
	if key != "share-money" {
		printGameSettings(cfg)
	}
	return nil
}

func autostart(mode string) error {
	switch mode {
	case "on", "off":
		if err := tray.SetAutostart(mode == "on"); err != nil {
			return err
		}
	case "status":
	default:
		return errors.New("usage: agent autostart on|off|status")
	}
	on, err := tray.Autostart()
	if err != nil {
		return err
	}
	fmt.Println("Start at login:", map[bool]string{true: "on", false: "off"}[on])
	return nil
}

func unpair(ctx context.Context, dir string) error {
	if _, running, _ := diagnostics.Read(dir); running {
		return errors.New("stop the running agent first")
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return err
	}
	revoked := false
	if cred, err := credentials.Load(dir); err == nil {
		if client, err := transport.New(cfg.ServerURL, cred.Token, version); err == nil {
			revoked = client.Unpair(ctx) == nil
		}
	}
	_ = tray.SetAutostart(false)
	if err := credentials.Delete(dir); err != nil {
		return err
	}
	// Only files that the agent itself created are removed.
	for _, name := range []string{"config.json", "session-ordinal", "status.json", "agent.log", "agent.log.1", "agent.lock"} {
		_ = os.Remove(filepath.Join(dir, name))
	}
	if files, err := filepath.Glob(filepath.Join(dir, "spool", "*.json")); err == nil {
		for _, f := range files {
			_ = os.Remove(f)
		}
	}
	_ = os.Remove(filepath.Join(dir, "spool"))
	fmt.Println("Local agent data was removed.")
	if !revoked {
		fmt.Println("The server could not be told about it. Please revoke this agent in the dashboard.")
	}
	return nil
}

// report is the redacted diagnostic export. It has no credential, server address,
// organization, user or position.
type report struct {
	CreatedAt time.Time          `json:"createdAt"`
	Version   string             `json:"version"`
	Platform  string             `json:"platform"`
	Checks    []check            `json:"checks"`
	Status    diagnostics.Status `json:"status"`
}

type check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}
