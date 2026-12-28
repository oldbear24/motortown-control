package backend_test

import (
	"archive/zip"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pocketbase/pocketbase/core"

	"github.com/oldbear24/motortown-control/internal/backend/testutil"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// TestBackupAndRestore follows docs/deployment.md: unpack the archive into an empty data
// directory and start the server on it.
func TestBackupAndRestore(t *testing.T) {
	t.Parallel()
	e := testutil.New(t, nil)
	owner := e.User("owner")
	f := populate(e, owner, "Org")
	if err := e.App.CreateBackup(t.Context(), "drill.zip"); err != nil {
		t.Fatal(err)
	}
	// Changes after the backup must not appear in the restored copy.
	e.Must(200, "POST", records("vehicles"), owner.Token, map[string]any{"company": f.company, "label": "Later", "type": "car", "driverType": "ai"})

	archive, err := zip.OpenReader(filepath.Join(e.Dir, core.LocalBackupsDirName, "drill.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	target := t.TempDir()
	for _, entry := range archive.File {
		path := filepath.Join(target, filepath.FromSlash(entry.Name))
		if !strings.HasPrefix(path, target) {
			t.Fatalf("unsafe path %q", entry.Name)
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		src, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		dst, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(dst, src); err != nil {
			t.Fatal(err)
		}
		src.Close()
		dst.Close()
	}
	r := testutil.Open(t, target, nil)
	login := r.Must(200, "POST", "/api/collections/users/auth-with-password", "", map[string]any{"identity": "owner@example.test", "password": "correct horse owner"})
	token := login.JSON["token"].(string)
	if n := total(t, r.Must(200, "GET", records("vehicles"), token, nil)); n != 1 {
		t.Fatalf("%d vehicles after the restore, want 1", n)
	}
	before := e.Must(200, "GET", records("trips")+"/"+f.ids["trips"], owner.Token, nil)
	after := r.Must(200, "GET", records("trips")+"/"+f.ids["trips"], token, nil)
	if before.Raw != after.Raw {
		t.Fatalf("the trip differs:\n%s\n%s", before.Raw, after.Raw)
	}
	// The paired agent keeps working and the trip continues.
	r.Must(200, "POST", api+"/agents/telemetry", f.agent.Token, testutil.Batch("session-0001", 1, 61, 30, time.Now().Add(30*time.Second-time.Second), protocol.SourceNativeUDP))
}

// TestLoad simulates the target size: 10 agents at 1 Hz and 20 dashboards. It runs only
// when FLEET_LOAD is set, for example FLEET_LOAD=60s.
func TestLoad(t *testing.T) {
	d, err := time.ParseDuration(os.Getenv("FLEET_LOAD"))
	if err != nil {
		t.Skip("set FLEET_LOAD=60s to run the load test")
	}
	const agents, viewers = 10, 20
	e := testutil.New(t, nil)
	owner := e.User("owner")
	company := e.Company(owner, "Load", false)
	paired := make([]testutil.Agent, agents)
	for i := range paired {
		// Pairing through HTTP is limited per address, so every agent gets its own driver.
		driver := e.User("driver" + string(rune('a'+i)))
		e.Join(company, owner, driver, "viewer")
		paired[i] = e.Pair(company, driver)
	}
	var mu sync.Mutex
	var uploads, delays []time.Duration
	var events atomic.Int64
	sent := sync.Map{} // sequence per agent -> time
	for range viewers {
		ch := subscribe(t, e, owner.Token, "live_vehicle_states/*")
		go func() {
			for ev := range ch {
				events.Add(1)
				agent, seq := field(ev, `"agent":"`), field(ev, `"sequence":`)
				if at, ok := sent.Load(agent + "/" + seq); ok {
					mu.Lock()
					delays = append(delays, time.Since(at.(time.Time)))
					mu.Unlock()
				}
			}
		}()
	}
	// Merge the write-ahead log first: it is reused, so it does not grow with the data.
	size := func() int64 {
		if _, err := e.App.NonconcurrentDB().NewQuery("PRAGMA wal_checkpoint(TRUNCATE)").Execute(); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(e.Dir, "data.db"))
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	sizeBefore := size()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	e.Jobs.Start()
	defer e.Jobs.Stop()
	var failures atomic.Int64
	var wg sync.WaitGroup
	for i, a := range paired {
		wg.Go(func() {
			time.Sleep(time.Duration(i) * time.Second / agents)
			tick := time.NewTicker(time.Second)
			defer tick.Stop()
			for seq := int64(1); ctx.Err() == nil; seq++ {
				b := testutil.Batch("session-0001", 1, seq, 1, time.Now(), protocol.SourceNativeUDP)
				// As much detail as the app sends for a truck with three axles.
				b.Samples[0].TorqueNm, b.Samples[0].PowerKw, b.Samples[0].FuelRateLph = protocol.Ptr(1200.0), protocol.Ptr(210.5), protocol.Ptr(420.5)
				b.Samples[0].Weather, b.Samples[0].TimeOfDayH, b.Samples[0].CoolantTempC = "sunny", protocol.Ptr(13.25), protocol.Ptr(88.5)
				for w := range 6 {
					b.Samples[0].Wheels = append(b.Samples[0].Wheels, protocol.Wheel{ForwardM: 4.75 - 2*float64(w/2), RightM: float64(w%2*2 - 1), TireTempC: 78, BrakeTempC: 210, Damage: 0.125, Surface: "asphalt"})
				}
				start := time.Now()
				sent.Store(a.ID+"/"+strconv.FormatInt(seq, 10), start)
				if r := e.Call("POST", api+"/agents/telemetry", a.Token, b); r.Status != 200 {
					failures.Add(1)
				}
				took := time.Since(start)
				mu.Lock()
				uploads = append(uploads, took)
				mu.Unlock()
				<-tick.C
			}
		})
	}
	wg.Wait()
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	rows, _ := e.App.CountRecords("telemetry_samples")
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	perSample := float64(size()-sizeBefore) / float64(rows)
	t.Logf("%d agents, %d viewers, %s", agents, viewers, d)
	t.Logf("uploads: %d, failed %d, median %s, 95%% %s, slowest %s", len(uploads), failures.Load(), pct(uploads, 50), pct(uploads, 95), pct(uploads, 100))
	t.Logf("browser events: %d of %d expected, median delay %s, 95%% %s, slowest %s", events.Load(), rows*viewers, pct(delays, 50), pct(delays, 95), pct(delays, 100))
	t.Logf("database: %.0f bytes per sample, %.0f MB per day for %d agents driving nonstop", perSample, perSample*86400*agents/1e6, agents)
	t.Logf("process memory (server and all test clients): %d MB; last rollup %s", mem.Sys>>20, e.Jobs.Stats().LastRollupTook)
	if failures.Load() > 0 || pct(delays, 95) > 2*time.Second || events.Load() < rows*viewers*99/100 {
		t.Error("the target was missed: every update must reach every dashboard within 2 seconds")
	}
}

// field reads a scalar that follows a key in the raw event.
func field(ev, key string) string {
	_, rest, _ := strings.Cut(ev, key)
	if i := strings.IndexAny(rest, `",}`); i >= 0 {
		return rest[:i]
	}
	return rest
}

func pct(d []time.Duration, p int) time.Duration {
	if len(d) == 0 {
		return 0
	}
	s := slices.Sorted(slices.Values(d))
	return s[min(len(s)-1, len(s)*p/100)].Round(100 * time.Microsecond)
}
