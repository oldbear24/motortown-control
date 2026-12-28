// Package spool queues batches in memory while the server is reachable and on disk while
// it is not. Order is preserved, and both age and size are bounded.
package spool

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/oldbear24/motortown-control/internal/agent/config"
	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// sealAt bounds what a crash can lose while offline: about 15 seconds at 1 Hz.
const sealAt = 15

type entry struct {
	name    string // file name, "" while only in memory
	batch   *protocol.Batch
	samples int
	size    int64
	at      time.Time
}

// Spool is a FIFO queue of batches. All methods are safe for concurrent use.
type Spool struct {
	mu       sync.Mutex
	dir      string
	maxBytes int64
	maxAge   time.Duration
	queue    []*entry
	open     *protocol.Batch // receives new samples, not in queue yet
	next     int64
	bytes    int64
	dropped  int64
}

// Open loads batches left by an earlier run.
func Open(dir string, maxBytes int64, maxAge time.Duration) (*Spool, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	s := &Spool{dir: dir, maxBytes: maxBytes, maxAge: maxAge, next: 1}
	names := []string{}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), ".tmp-") {
			_ = os.Remove(filepath.Join(dir, f.Name())) // an interrupted write of ours
		} else if strings.HasSuffix(f.Name(), ".json") {
			names = append(names, f.Name())
		}
	}
	slices.Sort(names)
	for _, name := range names {
		var n int64
		if _, err := fmt.Sscanf(name, "%d.json", &n); err != nil {
			continue
		}
		s.next = max(s.next, n+1)
		raw, err := os.ReadFile(filepath.Join(dir, name))
		var b protocol.Batch
		if err != nil || json.Unmarshal(raw, &b) != nil || b.ValidateEnvelope() != nil {
			s.dropped++ // damaged; counting samples is not possible
			_ = os.Remove(filepath.Join(dir, name))
			continue
		}
		s.queue = append(s.queue, &entry{name: name, samples: len(b.Samples), size: int64(len(raw)), at: batchTime(&b)})
		s.bytes += int64(len(raw))
	}
	s.enforce(time.Now())
	return s, nil
}

func batchTime(b *protocol.Batch) time.Time {
	if n := len(b.Samples); n > 0 {
		return b.Samples[n-1].CapturedAt
	}
	return b.SentAt
}

// Add queues a sample or a session end.
func (s *Spool) Add(o providers.Output) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.open != nil && s.open.AgentSessionID != o.SessionID {
		s.sealLocked()
	}
	if s.open == nil {
		s.open = &protocol.Batch{SchemaVersion: protocol.SchemaVersion, BatchID: uuid.NewString(),
			AgentSessionID: o.SessionID, SessionOrdinal: o.Ordinal, SentAt: time.Now().UTC()}
	}
	if o.Sample != nil {
		s.open.Samples = append(s.open.Samples, *o.Sample)
	}
	if o.Ended {
		s.open.SessionEnded = true
	}
	if o.Ended || len(s.open.Samples) >= sealAt {
		s.sealLocked()
		// Batches pile up only when uploads fail; then they have to survive a restart.
		if len(s.queue) > 2 {
			return s.persistLocked()
		}
	}
	return nil
}

func (s *Spool) sealLocked() {
	if s.open != nil {
		s.queue = append(s.queue, &entry{batch: s.open, samples: len(s.open.Samples), at: batchTime(s.open)})
		s.open = nil
	}
}

// Item is a batch handed out by Next. Batch is a copy whose header may be changed.
type Item struct {
	Batch protocol.Batch
	entry *entry
}

// Next returns the oldest batch without removing it, or nil. The caller sends it and then
// calls Done or Persist.
func (s *Spool) Next() (*Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enforce(time.Now())
	if len(s.queue) == 0 {
		s.sealLocked()
	}
	if len(s.queue) == 0 {
		return nil, nil
	}
	e := s.queue[0]
	if e.batch != nil {
		return &Item{Batch: *e.batch, entry: e}, nil
	}
	raw, err := os.ReadFile(filepath.Join(s.dir, e.name))
	if err != nil {
		s.removeLocked(0, true)
		return nil, err
	}
	var b protocol.Batch
	if err := json.Unmarshal(raw, &b); err != nil {
		s.removeLocked(0, true)
		return nil, err
	}
	return &Item{Batch: b, entry: e}, nil
}

// Done removes a batch. rejected counts its samples as dropped. Nothing happens if the
// limits removed the batch while it was being sent.
func (s *Spool) Done(item *Item, rejected bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) > 0 && s.queue[0] == item.entry {
		s.removeLocked(0, rejected)
	}
}

func (s *Spool) removeLocked(i int, dropped bool) {
	e := s.queue[i]
	if e.name != "" {
		_ = os.Remove(filepath.Join(s.dir, e.name))
		s.bytes -= e.size
	}
	if dropped {
		s.dropped += int64(e.samples)
	}
	s.queue = slices.Delete(s.queue, i, i+1)
}

// Persist writes everything that is still in memory to disk. It is called after a failed
// upload and on shutdown.
func (s *Spool) Persist() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistLocked()
}

// Close stores the open batch as well.
func (s *Spool) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sealLocked()
	return s.persistLocked()
}

func (s *Spool) persistLocked() error {
	var errs []error
	for _, e := range s.queue {
		if e.name != "" {
			continue
		}
		raw, err := json.Marshal(e.batch)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		name := fmt.Sprintf("%016d.json", s.next)
		if err := config.WriteFile(filepath.Join(s.dir, name), raw); err != nil {
			errs = append(errs, err) // stays in memory and is retried
			break
		}
		s.next++
		e.name, e.size, e.batch = name, int64(len(raw)), nil
		s.bytes += e.size
	}
	s.enforce(time.Now())
	return errors.Join(errs...)
}

// enforce drops the oldest batches beyond the limits and counts them.
func (s *Spool) enforce(now time.Time) {
	for len(s.queue) > 0 && (s.bytes > s.maxBytes || now.Sub(s.queue[0].at) > s.maxAge || len(s.queue) > 50_000) {
		s.removeLocked(0, true)
	}
}

// Stats returns the queued and dropped samples and the size on disk.
func (s *Spool) Stats() (queued, dropped, bytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.queue {
		queued += int64(e.samples)
	}
	if s.open != nil {
		queued += int64(len(s.open.Samples))
	}
	return queued, s.dropped, s.bytes
}
