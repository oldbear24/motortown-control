package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func open(t *testing.T, path string, max int64) *Store {
	t.Helper()
	s, err := Open(path, max)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// record stores n seconds at 72 km/h, ending at end.
func record(t *testing.T, s *Store, session string, ordinal, from int64, n int, end time.Time, ended bool) {
	t.Helper()
	for i := range n {
		seq := from + int64(i)
		o := providers.Output{SessionID: session, Ordinal: ordinal, Ended: ended && i == n-1, Sample: &protocol.Sample{Sequence: seq, Source: protocol.SourceNativeUDP,
			CapturedAt: end.Add(-time.Duration(n-1-i) * time.Second), Position: &protocol.Position{X: 20 * float64(seq), Y: 5}, SpeedKmh: protocol.Ptr(72.0),
			FuelL: protocol.Ptr(100 - 0.01*float64(seq)), VehicleRef: &protocol.VehicleRef{Name: "Truck"}}}
		if err := s.Add(o); err != nil {
			t.Fatal(err)
		}
	}
}

func upload(t *testing.T, s *Store) (seen []string) {
	t.Helper()
	for range 100 {
		b, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if b == nil {
			return seen
		}
		b.SentAt = time.Now()
		if err := b.ValidateEnvelope(); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, fmt.Sprintf("%s:%d:%t", b.AgentSessionID, len(b.Samples), b.SessionEnded))
		if err := s.Done(b, false); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("the queue never ends")
	return nil
}

func TestOfflineFirstThenUpload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	now := time.Now()
	s := open(t, path, 1<<30)
	record(t, s, "session-old", 1, 1, 200, now.Add(-48*time.Hour), true)
	record(t, s, "session-mid", 2, 1, 60, now.Add(-24*time.Hour), false) // the PC crashed
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path, 1<<30)
	record(t, s, "session-now", 3, 1, 60, now, false)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	trips, err := s.Trips(10)
	if err != nil || len(trips) != 3 || !trips[0].Active || trips[1].Active || trips[0].Synced || *trips[2].DistanceM != 199*20 || trips[2].Vehicle.Name != "Truck" {
		t.Fatalf("%+v %v", trips, err)
	}
	if s.Unsent() != 3 {
		t.Fatalf("%d unsent trips", s.Unsent())
	}
	if err := s.Connected(true); err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(upload(t, s))
	if want := "[session-now:60:false session-old:150:false session-old:50:true session-mid:60:true]"; got != want {
		t.Fatalf("uploaded %s, want %s", got, want)
	}
	record(t, s, "session-now", 3, 61, 5, now.Add(5*time.Second), true)
	if got := fmt.Sprint(upload(t, s)); got != "[session-now:5:true]" {
		t.Fatalf("uploaded %s", got)
	}
	if q, d, _ := s.Stats(); q != 0 || d != 0 || s.Unsent() != 0 {
		t.Fatalf("queued %d, dropped %d", q, d)
	}
	if trips, _ = s.Trips(10); !trips[0].Synced || !trips[2].Synced {
		t.Fatal("uploaded trips are not marked")
	}
}

func TestHistoryIsUploadedOnlyOnRequest(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "app.db"), 1<<30)
	now := time.Now()
	record(t, s, "session-old", 1, 1, 60, now.Add(-time.Hour), true)
	record(t, s, "session-now", 2, 1, 30, now, false)
	if err := s.Connected(false); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(upload(t, s)); got != "[session-now:30:false]" {
		t.Fatalf("uploaded %s", got)
	}
	// Another organization does not get what the first one received.
	record(t, s, "session-now", 2, 31, 5, now.Add(5*time.Second), true)
	if err := s.Connected(true); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(upload(t, s)); got != "[session-old:60:true]" {
		t.Fatalf("uploaded %s", got)
	}
}

func TestTripsGrowAndRoadsAreDrawnOnce(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "app.db"), 1<<30)
	now := time.Now()
	for i := range 10 { // processed several times while driving
		record(t, s, "session-one", 1, int64(1+i*30), 30, now.Add(time.Duration(i*30)*time.Second), i == 9)
		if err := s.Process(now); err != nil {
			t.Fatal(err)
		}
	}
	trips, _ := s.Trips(10)
	if len(trips) != 1 || *trips[0].DistanceM != 299*20 || trips[0].Active {
		t.Fatalf("%+v", trips)
	}
	cursor, lines, err := s.Roads(0)
	if err != nil || len(lines)/4 < 590 || len(lines)/4 > 600 {
		t.Fatalf("%d pieces, %v", len(lines)/4, err)
	}
	record(t, s, "session-two", 2, 1, 300, now.Add(time.Hour), true)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	if _, again, _ := s.Roads(cursor); len(again) != 0 {
		t.Fatal("the same road was drawn twice")
	}
	track, err := s.Track(trips[0].ID)
	if err != nil || len(track) < 50 || track[1].Break {
		t.Fatalf("%d points, %v", len(track), err)
	}
}

// wear stores n seconds in which one tyre wears down from 10 to 20 percent.
func wear(t *testing.T, s *Store, session string, n int, end time.Time, ended bool) {
	t.Helper()
	for i := range n {
		o := providers.Output{SessionID: session, Ordinal: 1, Ended: ended && i == n-1, Sample: &protocol.Sample{Sequence: int64(i + 1), Source: protocol.SourceNativeUDP,
			CapturedAt: end.Add(-time.Duration(n-1-i) * time.Second), Position: &protocol.Position{X: 20 * float64(i)}, SpeedKmh: protocol.Ptr(72.0), Horn: protocol.Ptr(false),
			EngineDamage: protocol.Ptr(0.02), Wheels: []protocol.Wheel{{ForwardM: 2, RightM: -1, TireTempC: 80, BrakeTempC: 100 + float64(i), Damage: 0.1 + 0.1*float64(i)/float64(n-1)}, {ForwardM: 2, RightM: 1, Damage: 0.05}}}}
		if err := s.Add(o); err != nil {
			t.Fatal(err)
		}
	}
}

func checkWear(t *testing.T, s *Store, points int) {
	t.Helper()
	trips, err := s.Trips(10)
	if err != nil || len(trips) != 1 || trips[0].Condition == nil || len(trips[0].Condition.Wheels) != 2 {
		t.Fatalf("%+v %v", trips, err)
	}
	if c := trips[0].Condition; c.Wheels[0].Start != 0.1 || c.Wheels[0].End != 0.2 || c.Wheels[1].End != 0.05 || *c.EngineEnd != 0.02 || *c.MaxBrakeC != 99+float64(points) {
		t.Fatalf("%+v", c)
	}
	track, err := s.Track(trips[0].ID)
	if err != nil || len(track) < points/5 {
		t.Fatalf("%d points, %v", len(track), err)
	}
	var last struct {
		Horn   *bool
		Wheels []protocol.Wheel
	}
	if err := json.Unmarshal(track[len(track)-1].Metrics, &last); err != nil || len(last.Wheels) != 2 || last.Wheels[0].Damage != 0.2 || last.Horn == nil {
		t.Fatalf("%s %v", track[len(track)-1].Metrics, err)
	}
}

func TestTracksKeepEveryValue(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "app.db"), 1<<30)
	now := time.Now()
	wear(t, s, "session-one", 101, now, false)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	checkWear(t, s, 101) // while driving
	if err := s.Add(providers.Output{SessionID: "session-one", Ordinal: 1, Ended: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	checkWear(t, s, 101)
}

// The database of version 0.2 kept few values per trip. They are added from the samples.
func TestDatabaseOfVersion02(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.db")
	now := time.Now()
	s := open(t, path, 1<<30)
	wear(t, s, "session-one", 101, now, true)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	old := `[{"at":"2026-12-28T15:00:00Z","position":null,"metrics":{"speedKmh":50},"break":false}]`
	for _, q := range []string{`ALTER TABLE trips DROP COLUMN version`, `UPDATE trips SET data = json_remove(data, '$.condition'), track = '` + old + `'`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	id := "session-one.0"
	s.Close()
	s = open(t, path, 1<<30)
	if track, err := s.Track(id); err != nil || len(track) != 1 {
		t.Fatalf("the old form is not readable: %v", err)
	}
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	checkWear(t, s, 101)

	// Without samples, the old trip stays as it is.
	if _, err := s.db.Exec(`UPDATE trips SET version = 0, track = '` + old + `'; DELETE FROM samples`); err != nil {
		t.Fatal(err)
	}
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	if track, err := s.Track(id); err != nil || len(track) != 1 {
		t.Fatalf("an old track was lost: %d points, %v", len(track), err)
	}
}

func TestDeletedTripIsGone(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "app.db"), 1<<30)
	now := time.Now()
	record(t, s, "session-one", 1, 1, 60, now, true)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	trips, _ := s.Trips(10)
	if err := s.DeleteTrip(trips[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE sessions SET dirty = 1`); err != nil {
		t.Fatal(err)
	}
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	if trips, _ := s.Trips(10); len(trips) != 0 {
		t.Fatal("the trip came back")
	}
	if got := upload(t, s); len(got) != 0 {
		t.Fatalf("a deleted drive was uploaded: %v", got)
	}
	for _, id := range []string{"", "x", "session-one.0", "session-one.99", "'; DROP TABLE trips;--.1"} {
		if s.DeleteTrip(id) == nil {
			t.Errorf("deleted %q", id)
		}
	}
}

func TestLimits(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "app.db"), 1<<30)
	now := time.Now()
	record(t, s, "session-ancient", 1, 1, 60, now.Add(-31*24*time.Hour), true)
	record(t, s, "session-uploaded", 2, 1, 300, now.Add(-3*time.Hour), true)
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	if _, dropped, _ := s.Stats(); dropped != 60 {
		t.Fatalf("dropped %d", dropped)
	}
	upload(t, s)
	record(t, s, "session-waiting", 3, 1, 300, now.Add(-2*time.Hour), true)
	record(t, s, "session-now", 4, 1, 10, now, false)
	_, _, bytes := s.Stats()
	s.maxBytes = bytes - 50_000
	if err := s.Process(now); err != nil {
		t.Fatal(err)
	}
	if q, d, _ := s.Stats(); q != 310 || d != 60 {
		t.Fatalf("queued %d, dropped %d: uploaded drives must go first", q, d)
	}
	if trips, _ := s.Trips(10); len(trips) != 4 {
		t.Fatalf("%d trips: summaries and tracks must stay", len(trips))
	}
}

func TestImportOfTheOldQueue(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "spool")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, from := range []int64{101, 116} {
		b := protocol.Batch{SchemaVersion: 1, BatchID: "batch-0001", AgentSessionID: "session-one", SessionOrdinal: 4, SentAt: time.Now()}
		for k := range int64(15) {
			b.Samples = append(b.Samples, protocol.Sample{Sequence: from + k, CapturedAt: time.Now(), Source: protocol.SourceNativeUDP})
		}
		raw, _ := json.Marshal(b)
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%016d.json", i)), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "0000000000000009.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := open(t, filepath.Join(filepath.Dir(dir), "app.db"), 1<<30)
	if n, err := s.ImportSpool(dir); n != 30 || err != nil {
		t.Fatalf("%d %v", n, err)
	}
	if q, _, _ := s.Stats(); q != 30 {
		t.Fatalf("queued %d", q)
	}
	if got := fmt.Sprint(upload(t, s)); got != "[session-one:30:true]" {
		t.Fatalf("uploaded %s", got)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Fatal("the old queue still exists")
	}
}
