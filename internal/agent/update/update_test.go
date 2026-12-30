package update

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// The test program plays the new version: it is started for the self-test.
func TestMain(m *testing.M) {
	for _, a := range os.Args[1:] {
		if v, ok := strings.CutPrefix(a, "--"+SelfTest+"="); ok {
			if v == "1.3.0" {
				os.Exit(0)
			}
			os.Exit(3)
		}
	}
	os.Exit(m.Run())
}

type source struct {
	*httptest.Server
	manifest  atomic.Value // []byte
	program   atomic.Value // []byte
	downloads atomic.Int32
}

type world struct {
	t       *testing.T
	private ed25519.PrivateKey
	source  *source
	u       *Updater
	dir     string
}

func setup(t *testing.T, current string) *world {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, private: private, source: &source{}, dir: t.TempDir()}
	w.source.Server = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/" + ManifestName:
			if raw, ok := w.source.manifest.Load().([]byte); ok {
				_, _ = rw.Write(raw)
				return
			}
		case "/download/" + ProgramName:
			w.source.downloads.Add(1)
			_, _ = rw.Write(w.source.program.Load().([]byte))
			return
		}
		http.NotFound(rw, r)
	}))
	t.Cleanup(w.source.Close)
	if w.u, err = New(current); err != nil {
		t.Fatal(err)
	}
	w.u.Key, w.u.state.Enabled = public, true
	w.u.Program = filepath.Join(w.dir, "App.exe")
	w.write("App.exe", "the running version")
	return w
}

func (w *world) write(name, content string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.dir, name), []byte(content), 0o700); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) read(name string) string {
	raw, err := os.ReadFile(filepath.Join(w.dir, name))
	if err != nil {
		return ""
	}
	return string(raw)
}

// offer publishes a version; the program is this test itself.
func (w *world) offer(version string, change func(m *Manifest)) []byte {
	w.t.Helper()
	self, err := os.Executable()
	if err != nil {
		w.t.Fatal(err)
	}
	program, err := os.ReadFile(self)
	if err != nil {
		w.t.Fatal(err)
	}
	m, err := Describe(self, version, w.private)
	if err != nil {
		w.t.Fatal(err)
	}
	if change != nil {
		change(m)
	}
	raw, _ := json.Marshal(m)
	w.source.manifest.Store(raw)
	w.source.program.Store(program)
	return program
}

func (w *world) check() error { return w.u.Check(w.t.Context(), w.source.URL+"/download/") }

func (w *world) files() (names []string) {
	entries, _ := os.ReadDir(w.dir)
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9")
	if err := w.check(); err != nil || w.u.Ready() {
		t.Fatalf("a source without updates is not a problem: %v", err)
	}
	program := w.offer("1.3.0", nil)
	for range 3 {
		if err := w.check(); err != nil {
			t.Fatal(err)
		}
	}
	if s := w.u.State(); s.Phase != "ready" || s.Version != "1.3.0" || w.source.downloads.Load() != 1 || w.read("App.exe") != "the running version" {
		t.Fatalf("%+v, %d downloads", s, w.source.downloads.Load())
	}
	if err := w.u.Install(); err != nil {
		t.Fatal(err)
	}
	if w.read("App.exe") != string(program) || w.read("App.old.exe") != "the running version" {
		t.Fatalf("%v", w.files())
	}
	if err := w.u.Undo(); err != nil || w.read("App.exe") != "the running version" {
		t.Fatalf("the previous version is lost: %v %v", w.files(), err)
	}
	if err := w.u.Install(); err != nil {
		t.Fatal(err)
	}
	w.u.Clean()
	if got := w.files(); len(got) != 1 || got[0] != "App.exe" {
		t.Fatalf("left over: %v", got)
	}
}

// On 2026-12-30 a real update was undone by accident: Explorer had kept the renamed
// program selected, and the next double-click started the previous version.
func TestPreviousVersionHandsOver(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9")
	w.offer("1.3.0", nil)
	if err := w.check(); err != nil {
		t.Fatal(err)
	}
	if got := successor(w.u.Program); got != "" {
		t.Fatalf("before the update: %q", got)
	}
	if err := w.u.Install(); err != nil {
		t.Fatal(err)
	}
	if got := successor(w.u.old()); got != w.u.Program {
		t.Fatalf("the previous version starts %q", got)
	}
	if got := successor(w.u.Program); got != "" {
		t.Fatalf("the new version starts %q", got)
	}
	if err := os.Remove(w.u.Program); err != nil {
		t.Fatal(err)
	}
	if got := successor(w.u.old()); got != "" {
		t.Fatalf("a missing program would be started: %q", got)
	}
}

func TestLoadedFileIsUsedAfterARestart(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9")
	w.offer("1.3.0", nil)
	if err := w.check(); err != nil {
		t.Fatal(err)
	}
	again, _ := New("1.2.9")
	again.Key, again.Program, again.state.Enabled = w.u.Key, w.u.Program, true
	if err := again.Check(t.Context(), w.source.URL+"/download/"); err != nil || !again.Ready() || w.source.downloads.Load() != 1 {
		t.Fatalf("%d downloads, %v", w.source.downloads.Load(), err)
	}
}

func TestNothingIsInstalledWithout(t *testing.T) {
	t.Parallel()
	_, foreign, _ := ed25519.GenerateKey(nil)
	for name, c := range map[string]struct {
		version string
		change  func(m *Manifest)
		problem string
	}{
		"a newer version":       {"1.2.9", nil, ""},
		"a later release":       {"1.1.0", nil, ""}, // an old but correctly signed one is offered again
		"a signature":           {"1.3.0", func(m *Manifest) { m.Signature = "" }, "not signed"},
		"the right signature":   {"1.3.0", func(m *Manifest) { x, _ := Describe(os.Args[0], "1.3.0", foreign); m.Signature = x.Signature }, "not signed"},
		"a signed version":      {"1.2.8", func(m *Manifest) { m.Version = "1.3.0" }, "not signed"},
		"a signed size":         {"1.3.0", func(m *Manifest) { m.Size-- }, "not signed"},
		"the signed file":       {"1.3.0", nil, "damaged"},
		"a program that starts": {"1.4.0", nil, "does not start"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := setup(t, "1.2.9")
			w.offer(c.version, c.change)
			if c.problem == "damaged" {
				changed := bytes.Clone(w.source.program.Load().([]byte))
				changed[len(changed)/2]++
				w.source.program.Store(changed)
			}
			err := w.check()
			if (c.problem == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.problem)) {
				t.Fatalf("%v, want %q", err, c.problem)
			}
			if w.u.Ready() || w.u.Install() == nil || w.read("App.exe") != "the running version" || len(w.files()) != 1 {
				t.Fatalf("ready %v, files %v", w.u.Ready(), w.files())
			}
		})
	}
}

func TestAFileThatChangesAfterTheDownload(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9")
	w.offer("1.3.0", nil)
	if err := w.check(); err != nil {
		t.Fatal(err)
	}
	w.write("App.new.exe", "something else")
	if w.u.Install() == nil || w.read("App.exe") != "the running version" {
		t.Fatal("a changed file was installed")
	}
}

func TestVersions(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.4.0", "0.3.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.99.99", true}, {"0.3.1", "0.3.0", true},
		{"0.3.0", "0.3.0", false}, {"0.2.9", "0.3.0", false}, {"0.4.0", "0.3.0-dev", false}, {"0.4.0-ci.7", "0.3.0", false},
		{"", "0.3.0", false}, {"0.4", "0.3.0", false}, {"99999999.0.0", "0.3.0", false},
	} {
		if got := newer(c.a, c.b); got != c.want {
			t.Errorf("newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestDevelopmentBuildsAreLeftAlone(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9-dev")
	u, err := New("1.2.9-dev")
	if err != nil || u.State().Enabled {
		t.Fatal("a development build would replace itself")
	}
	u.Program = w.u.Program
	w.offer("1.3.0", nil)
	if err := u.Check(t.Context(), w.source.URL+"/download/"); err != nil || u.Ready() {
		t.Fatalf("ready %v, %v", u.Ready(), err)
	}
}

func TestDownloadsAreNotForwardedToUnsafeAddresses(t *testing.T) {
	t.Parallel()
	w := setup(t, "1.2.9")
	secure := httptest.NewTLSServer(http.RedirectHandler(w.source.URL+"/download/"+ManifestName, http.StatusFound))
	defer secure.Close()
	w.offer("1.3.0", nil)
	w.u.HTTP.Transport = secure.Client().Transport
	if err := w.u.Check(t.Context(), secure.URL+"/"); err == nil || w.u.Ready() {
		t.Fatal("followed a redirect from https to http")
	}
}
