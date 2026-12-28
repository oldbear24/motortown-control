// Package diagnostics exposes the agent's state without secrets or full telemetry.
package diagnostics

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Connection states.
const (
	Local        = "local" // no organization: everything stays on this PC
	Connecting   = "connecting"
	Online       = "online"
	Offline      = "offline"
	Unauthorized = "unauthorized"
	Outdated     = "outdated" // the server is older than this app
)

// Status is written to status.json for the other commands and the tray.
type Status struct {
	PID             int                `json:"pid"`
	Version         string             `json:"version"`
	StartedAt       time.Time          `json:"startedAt"`
	UpdatedAt       time.Time          `json:"updatedAt"`
	Stopped         bool               `json:"stopped"`
	Demo            bool               `json:"demo"`
	ListenAddress   string             `json:"listenAddress"`
	Connection      string             `json:"connection"`
	LastError       string             `json:"lastError"`
	GameState       protocol.GameState `json:"gameState"`
	DetectedFormat  string             `json:"detectedFormat"`
	LastValidPacket *time.Time         `json:"lastValidPacket"`
	Packets         int64              `json:"packets"`
	Bytes           int64              `json:"bytes"`
	Invalid         map[string]int64   `json:"invalid"`
	ReceiveDropped  int64              `json:"receiveDropped"`
	QueuedSamples   int64              `json:"queuedSamples"`
	DroppedSamples  int64              `json:"droppedSamples"`
	StoreBytes      int64              `json:"storeBytes"`
	Company         string             `json:"company"`
	Server          string             `json:"server"`
	LastUpload      *time.Time         `json:"lastUpload"`
	UploadLatencyMs *int64             `json:"uploadLatencyMs"`
	SharePosition   *bool              `json:"sharePosition"`
}

func path(dir string) string { return filepath.Join(dir, "status.json") }

// Write stores the status.
func Write(dir string, s Status) error {
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteFile(path(dir), raw)
}

// Read returns the last status. running is false when it is outdated.
func Read(dir string) (s Status, running bool, err error) {
	raw, err := os.ReadFile(path(dir))
	if errors.Is(err, os.ErrNotExist) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return s, false, err
	}
	return s, !s.Stopped && time.Since(s.UpdatedAt) < 15*time.Second, nil
}

// Print shows the status in plain words.
func Print(w io.Writer, s Status, running bool) {
	if !running {
		fmt.Fprintln(w, "Agent:      not running")
		return
	}
	mode := ""
	if s.Demo {
		mode = " (DEMO: simulated data)"
	}
	fmt.Fprintf(w, "Agent:      running, version %s%s\n", s.Version, mode)
	fmt.Fprintf(w, "Server:     %s", s.Connection)
	if s.LastError != "" && s.Connection != Online {
		fmt.Fprintf(w, " - %s", s.LastError)
	}
	fmt.Fprintf(w, "\nGame:       %s\n", GameText(s.GameState))
	if s.DetectedFormat != "" {
		fmt.Fprintf(w, "Format:     %s\n", s.DetectedFormat)
	}
	if s.LastValidPacket != nil {
		fmt.Fprintf(w, "Last data:  %s ago\n", time.Since(*s.LastValidPacket).Round(time.Second))
	}
	fmt.Fprintf(w, "Listening:  %s\n", s.ListenAddress)
	fmt.Fprintf(w, "Packets:    %d received, %d invalid, %d skipped\n", s.Packets, sum(s.Invalid), s.ReceiveDropped)
	for reason, n := range s.Invalid {
		fmt.Fprintf(w, "            %d x %s\n", n, reason)
	}
	if s.Connection == Local {
		fmt.Fprintf(w, "Storage:    %d MB on this PC\n", s.StoreBytes>>20)
	} else {
		fmt.Fprintf(w, "Queue:      %d samples waiting, %d dropped, %d MB on this PC\n", s.QueuedSamples, s.DroppedSamples, s.StoreBytes>>20)
	}
	if s.UploadLatencyMs != nil {
		fmt.Fprintf(w, "Upload:     %d ms\n", *s.UploadLatencyMs)
	}
}

func sum(m map[string]int64) (n int64) {
	for _, v := range m {
		n += v
	}
	return n
}

// GameText explains a game state.
func GameText(g protocol.GameState) string {
	switch g {
	case protocol.GameReceiving:
		return "receiving telemetry"
	case protocol.GameInvalidData:
		return "packets arrive but cannot be read - select the \"Motor Town v1\" format in the game"
	case protocol.GameInterrupted:
		return "no current data - normal when you are not driving"
	default:
		return "no telemetry received yet"
	}
}

// RotatingFile is a log file with one older generation.
type RotatingFile struct {
	mu   sync.Mutex
	path string
	max  int64
	file *os.File
	size int64
}

// OpenLog opens the log for appending.
func OpenLog(path string, max int64) (*RotatingFile, error) {
	r := &RotatingFile{path: path, max: max}
	return r, r.open()
}

func (r *RotatingFile) open() error {
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	r.file, r.size = f, info.Size()
	return nil
}

func (r *RotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.size+int64(len(p)) > r.max {
		r.file.Close()
		_ = os.Rename(r.path, r.path+".1") // replaces the older generation
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

// Close closes the file.
func (r *RotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.file.Close()
}
