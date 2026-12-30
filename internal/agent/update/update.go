package update

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// GitHub offers the newest published release under a fixed address.
const GitHub = "https://github.com/oldbear24/motortown-control/releases/latest/download/"

// State is what the window shows.
type State struct {
	Enabled bool   `json:"enabled"` // false for development builds, which are not updated
	Phase   string `json:"phase"`   // "", "loading", "ready" or "failed"
	Version string `json:"version"`
	Problem string `json:"problem"`
}

// Updater looks for a newer version of one program file and replaces it.
type Updater struct {
	Current string // running version
	Program string // path of the running program
	Key     ed25519.PublicKey
	HTTP    *http.Client

	mu    sync.Mutex
	state State
	ready *Manifest
}

// New creates the updater of the running program.
func New(current string) (*Updater, error) {
	program, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(program); err == nil {
		program = real
	}
	u := &Updater{Current: current, Program: program, Key: Key(), HTTP: &http.Client{
		Timeout: 10 * time.Minute,
		CheckRedirect: func(r *http.Request, via []*http.Request) error { // GitHub forwards to its file storage
			if len(via) > 5 || (via[0].URL.Scheme == "https" && r.URL.Scheme != "https") {
				return errors.New("the download was forwarded to an unsafe address")
			}
			return nil
		},
	}}
	_, release := parse(current)
	u.state.Enabled = release && u.Key != nil
	return u, nil
}

const oldSuffix = ".old.exe"

func (u *Updater) next() string { return strings.TrimSuffix(u.Program, ".exe") + ".new.exe" }
func (u *Updater) old() string  { return strings.TrimSuffix(u.Program, ".exe") + oldSuffix }

// State returns the current state.
func (u *Updater) State() State {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

func (u *Updater) set(phase, version, problem string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.state.Phase, u.state.Version, u.state.Problem = phase, version, problem
}

// Check looks for a newer version below the address and prepares it. Nothing is replaced yet.
func (u *Updater) Check(ctx context.Context, base string) error {
	if !u.State().Enabled {
		return nil
	}
	m, err := u.manifest(ctx, base)
	if err != nil || m == nil {
		return err
	}
	if !newer(m.Version, u.Current) {
		return nil
	}
	u.mu.Lock()
	have := u.ready != nil && *u.ready == *m
	u.mu.Unlock()
	if have {
		return nil
	}
	u.set("loading", m.Version, "")
	if err := u.load(ctx, base, m); err != nil {
		u.set("failed", m.Version, err.Error())
		return err
	}
	u.mu.Lock()
	u.ready = m
	u.mu.Unlock()
	u.set("ready", m.Version, "")
	return nil
}

func (u *Updater) get(ctx context.Context, address string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	r.Header.Set("User-Agent", "MotorTownFleet")
	return u.HTTP.Do(r)
}

// manifest returns nil when the source offers no updates.
func (u *Updater) manifest(ctx context.Context, base string) (*Manifest, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := u.get(ctx, base+ManifestName)
	if err != nil {
		return nil, errors.New("the newest version could not be looked up")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the newest version could not be looked up (status %d)", res.StatusCode)
	}
	var m Manifest
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<10)).Decode(&m); err != nil {
		return nil, errors.New("the description of the update is not readable")
	}
	return &m, m.Verify(u.Key)
}

func (u *Updater) load(ctx context.Context, base string, m *Manifest) error {
	if u.matches(u.next(), m) == nil { // loaded before a restart
		return nil
	}
	f, err := os.OpenFile(u.next(), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return errors.New("the app cannot be replaced, because its folder is write-protected. Move it to another folder or download the new version yourself")
	}
	err = func() error {
		res, err := u.get(ctx, base+ProgramName)
		if err != nil {
			return errors.New("the download was interrupted")
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return fmt.Errorf("the download failed (status %d)", res.StatusCode)
		}
		if _, err := io.Copy(f, io.LimitReader(res.Body, m.Size+1)); err != nil {
			return errors.New("the download was interrupted")
		}
		return f.Sync()
	}()
	if err = errors.Join(err, f.Close()); err == nil {
		err = u.matches(u.next(), m)
	}
	if err == nil {
		err = u.selfTest(ctx, m)
	}
	if err != nil {
		_ = os.Remove(u.next())
	}
	return err
}

func (u *Updater) matches(file string, m *Manifest) error {
	sum, size, err := digest(file)
	if err != nil {
		return err
	}
	if size != m.Size || sum != m.SHA256 {
		return errors.New("the downloaded file is damaged")
	}
	return nil
}

// SelfTest is the flag with which a program only proves that it can start.
const SelfTest = "self-test"

// selfTest starts the new program once. It catches a file that this Windows, or its virus
// scanner, does not run, while the old version is still in place.
func (u *Updater) selfTest(ctx context.Context, m *Manifest) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := exec.CommandContext(ctx, u.next(), "--"+SelfTest+"="+m.Version).Run(); err != nil {
		return errors.New("the new version does not start on this PC")
	}
	return nil
}

// Ready reports whether a new version waits.
func (u *Updater) Ready() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.ready != nil
}

// Install puts the prepared version in the place of the running one. Windows allows to
// rename a running program, but not to delete it.
func (u *Updater) Install() error {
	u.mu.Lock()
	m := u.ready
	u.mu.Unlock()
	if m == nil {
		return errors.New("no update is ready")
	}
	if err := u.matches(u.next(), m); err != nil { // it may have been changed since the download
		return err
	}
	_ = os.Remove(u.old())
	if err := rename(u.Program, u.old()); err != nil {
		return err
	}
	if err := rename(u.next(), u.Program); err != nil {
		return errors.Join(err, rename(u.old(), u.Program))
	}
	return nil
}

// Undo brings the previous version back after Install.
func (u *Updater) Undo() error {
	return errors.Join(rename(u.Program, u.next()), rename(u.old(), u.Program))
}

// Successor returns the program that took the place of the running one, or "". After an
// update, the previous version lies next to the new one for a while. Explorer keeps a file
// selected when it is renamed, so people start the previous version by accident.
func Successor() string {
	program, err := os.Executable()
	if err != nil {
		return ""
	}
	return successor(program)
}

func successor(program string) string {
	base, ok := strings.CutSuffix(program, oldSuffix)
	if !ok {
		return ""
	}
	if info, err := os.Stat(base + ".exe"); err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return ""
	}
	return base + ".exe"
}

// Clean removes the previous version once the new one works.
func (u *Updater) Clean() { _ = os.Remove(u.old()) }

// Virus scanners briefly lock new files.
func rename(from, to string) (err error) {
	for range 20 {
		if err = os.Rename(from, to); err == nil {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return err
}
