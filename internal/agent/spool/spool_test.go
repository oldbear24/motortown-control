package spool

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func add(t *testing.T, s *Spool, session string, from, n int, at time.Time) {
	t.Helper()
	for i := range n {
		sample := protocol.Sample{Sequence: int64(from + i), CapturedAt: at, Source: protocol.SourceNativeUDP}
		if err := s.Add(providers.Output{SessionID: session, Ordinal: 1, Sample: &sample}); err != nil {
			t.Fatal(err)
		}
	}
}

func drain(t *testing.T, s *Spool) (seqs []int64) {
	t.Helper()
	for {
		item, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if item == nil {
			return seqs
		}
		for _, sample := range item.Batch.Samples {
			seqs = append(seqs, sample.Sequence)
		}
		s.Done(item, false)
	}
}

func inOrder(t *testing.T, seqs []int64, first, n int) {
	t.Helper()
	if len(seqs) != n {
		t.Fatalf("%d samples, want %d", len(seqs), n)
	}
	for i, v := range seqs {
		if v != int64(first+i) {
			t.Fatalf("sample %d has sequence %d", i, v)
		}
	}
}

func TestQueueSurvivesRestartInOrder(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, 1<<20, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	add(t, s, "session-0001", 1, 100, time.Now())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(dir, 1<<20, time.Hour); err != nil {
		t.Fatal(err)
	}
	add(t, s, "session-0001", 101, 20, time.Now())
	if q, d, _ := s.Stats(); q != 120 || d != 0 {
		t.Fatalf("queued %d, dropped %d", q, d)
	}
	inOrder(t, drain(t, s), 1, 120)
	if files, _ := filepath.Glob(filepath.Join(dir, "*")); len(files) != 0 {
		t.Fatalf("files left: %v", files)
	}
}

func TestOnlineOperationDoesNotTouchTheDisk(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 1<<20, time.Hour)
	for i := range 30 {
		add(t, s, "session-0001", i+1, 1, time.Now())
		item, _ := s.Next()
		if item == nil || len(item.Batch.Samples) != 1 {
			t.Fatal("a fresh sample must be available at once")
		}
		s.Done(item, false)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("%d files written", len(files))
	}
}

func TestLimitsDropOldestAndCount(t *testing.T) {
	s, _ := Open(t.TempDir(), 40_000, time.Hour)
	add(t, s, "session-0001", 1, 1500, time.Now())
	queued, dropped, bytes := s.Stats()
	if bytes > 40_000 || dropped == 0 || queued+dropped != 1500 {
		t.Fatalf("queued %d, dropped %d, bytes %d", queued, dropped, bytes)
	}
	inOrder(t, drain(t, s), int(dropped)+1, int(queued)) // the newest data is kept

	s, _ = Open(t.TempDir(), 1<<20, time.Hour)
	add(t, s, "session-0001", 1, 15, time.Now().Add(-2*time.Hour))
	add(t, s, "session-0001", 16, 15, time.Now())
	inOrder(t, drain(t, s), 16, 15)
	if _, dropped, _ := s.Stats(); dropped != 15 {
		t.Fatalf("dropped %d", dropped)
	}
}

func TestDamagedFileIsSkipped(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, 1<<20, time.Hour)
	add(t, s, "session-0001", 1, 30, time.Now())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if err := os.WriteFile(files[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(dir, 1<<20, time.Hour); err != nil {
		t.Fatal(err)
	} else {
		inOrder(t, drain(t, s), 16, 15)
	}
}

func TestDoneIgnoresBatchRemovedByLimits(t *testing.T) {
	s, _ := Open(t.TempDir(), 1<<20, time.Hour)
	add(t, s, "session-0001", 1, 15, time.Now())
	item, _ := s.Next()
	s.Done(item, false)
	add(t, s, "session-0001", 16, 15, time.Now())
	s.Done(item, false) // a late second call
	inOrder(t, drain(t, s), 16, 15)
}
