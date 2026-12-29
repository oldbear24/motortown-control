// Package store keeps everything the player drives in a local database. The app works on
// it without any account. When the app is connected to an organization, the same data is
// the queue for uploads, so earlier drives can be sent later.
package store

import (
	"bytes"
	"compress/gzip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite" // database driver without cgo

	"github.com/oldbear24/motortown-control/internal/agent/providers"
	"github.com/oldbear24/motortown-control/internal/shared/drive"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

const (
	keepSamples = 30 * 24 * time.Hour // servers do not accept older drives by default
	batchSize   = 150
	tripVersion = 2 // increase it when trips keep more than before
	schema      = `
CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY, ordinal INTEGER NOT NULL, source TEXT NOT NULL, vehicle TEXT NOT NULL DEFAULT 'null',
	started INTEGER NOT NULL, last INTEGER NOT NULL, last_seq INTEGER NOT NULL DEFAULT 0, ended INTEGER NOT NULL DEFAULT 0,
	sync INTEGER NOT NULL DEFAULT 1, uploaded INTEGER NOT NULL DEFAULT 0, end_sent INTEGER NOT NULL DEFAULT 0,
	dirty INTEGER NOT NULL DEFAULT 1, drawn INTEGER NOT NULL DEFAULT 0, purged INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS sessions_ordinal ON sessions (ordinal);
CREATE TABLE IF NOT EXISTS samples (
	session TEXT NOT NULL, seq INTEGER NOT NULL, at INTEGER NOT NULL, data TEXT NOT NULL, PRIMARY KEY (session, seq)
) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS trips (
	session TEXT NOT NULL, idx INTEGER NOT NULL, started INTEGER NOT NULL, first_seq INTEGER NOT NULL, last_seq INTEGER NOT NULL,
	active INTEGER NOT NULL, hidden INTEGER NOT NULL DEFAULT 0, data TEXT NOT NULL, track BLOB NOT NULL, version INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (session, idx)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS trips_started ON trips (started);
CREATE TABLE IF NOT EXISTS roads (
	n INTEGER PRIMARY KEY AUTOINCREMENT, cx INTEGER NOT NULL, cy INTEGER NOT NULL, x REAL, y REAL, px REAL, py REAL, UNIQUE (cx, cy)
);`
)

// Store is safe for concurrent use.
type Store struct {
	db       *sql.DB
	mu       sync.Mutex
	maxBytes int64
	dropped  int64
	buf      drive.Buffer
}

// Open creates or opens the database.
func Open(path string, maxBytes int64) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// NORMAL with a write-ahead log survives a crash of the app; a power failure can cost
	// the last moments, but never the database.
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("the local database cannot be opened: %w", err)
	}
	if err := upgrade(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("the local database cannot be updated: %w", err)
	}
	s := &Store{db: db, maxBytes: maxBytes}
	// Sessions that were open when the app was closed or crashed cannot continue.
	if _, err := db.Exec(`UPDATE sessions SET ended = 1, dirty = 1 WHERE ended = 0`); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// upgrade adds what databases of older versions do not have.
func upgrade(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('trips') WHERE name = 'version'`).Scan(&n); err != nil || n > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE trips ADD COLUMN version INTEGER NOT NULL DEFAULT 0`)
	return err
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) tx(f func(tx *sql.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		return errors.Join(err, tx.Rollback())
	}
	return tx.Commit()
}

// Add stores a sample or the end of a session.
func (s *Store) Add(o providers.Output) error {
	return s.tx(func(tx *sql.Tx) error { return add(tx, o) })
}

func add(tx *sql.Tx, o providers.Output) error {
	if o.Sample != nil {
		data, err := json.Marshal(o.Sample)
		if err != nil {
			return err
		}
		vehicle, err := json.Marshal(o.Sample.VehicleRef)
		if err != nil {
			return err
		}
		at := o.Sample.CapturedAt.UnixMilli()
		if _, err := tx.Exec(`INSERT INTO sessions (id, ordinal, source, vehicle, started, last) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (id) DO NOTHING`,
			o.SessionID, o.Ordinal, o.Sample.Source, string(vehicle), at, at); err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO samples (session, seq, at, data) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			o.SessionID, o.Sample.Sequence, at, string(data)); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE sessions SET last = max(last, ?), last_seq = max(last_seq, ?), dirty = 1 WHERE id = ?`, at, o.Sample.Sequence, o.SessionID); err != nil {
			return err
		}
	}
	if o.Ended {
		_, err := tx.Exec(`UPDATE sessions SET ended = 1, dirty = 1 WHERE id = ?`, o.SessionID)
		return err
	}
	return nil
}

// Next returns the next batch to upload, or nil. The current drive goes first, so that the
// live map is right at once; older drives follow from the oldest to the newest.
func (s *Store) Next() (*protocol.Batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := &protocol.Batch{SchemaVersion: protocol.SchemaVersion, BatchID: uuid.NewString()}
	var last, uploaded int64
	var ended bool
	err := s.db.QueryRow(`SELECT id, ordinal, last_seq, uploaded, ended FROM sessions
		WHERE sync = 1 AND purged = 0 AND (last_seq > uploaded OR (ended = 1 AND end_sent = 0)) ORDER BY ended, ordinal LIMIT 1`).
		Scan(&b.AgentSessionID, &b.SessionOrdinal, &last, &uploaded, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT data FROM samples WHERE session = ? AND seq > ? ORDER BY seq LIMIT ?`, b.AgentSessionID, uploaded, batchSize)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var data string
		var sample protocol.Sample
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(data), &sample); err != nil {
			return nil, err
		}
		b.Samples = append(b.Samples, sample)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	n := len(b.Samples)
	b.SessionEnded = ended && (n < batchSize || b.Samples[n-1].Sequence >= last)
	if n == 0 && !b.SessionEnded { // cannot happen; never loop on an empty batch
		return nil, errors.New("inconsistent session " + b.AgentSessionID)
	}
	return b, nil
}

// Done marks a batch as uploaded. rejected counts it as lost.
func (s *Store) Done(b *protocol.Batch, rejected bool) error {
	return s.tx(func(tx *sql.Tx) error {
		if n := len(b.Samples); n > 0 {
			if _, err := tx.Exec(`UPDATE sessions SET uploaded = max(uploaded, ?) WHERE id = ?`, b.Samples[n-1].Sequence, b.AgentSessionID); err != nil {
				return err
			}
			if rejected {
				s.dropped += int64(n)
			}
		}
		if b.SessionEnded {
			_, err := tx.Exec(`UPDATE sessions SET end_sent = 1, uploaded = last_seq WHERE id = ?`, b.AgentSessionID)
			return err
		}
		return nil
	})
}

// Stats returns samples waiting for upload, lost samples and the size of the database.
func (s *Store) Stats() (queued, dropped, bytes int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(last_seq - uploaded), 0) FROM sessions WHERE sync = 1 AND purged = 0`).Scan(&queued)
	bytes, _ = s.size()
	return queued, s.dropped, bytes
}

func (s *Store) size() (int64, error) {
	var pages, free, size int64
	err := errors.Join(s.db.QueryRow(`PRAGMA page_count`).Scan(&pages), s.db.QueryRow(`PRAGMA freelist_count`).Scan(&free), s.db.QueryRow(`PRAGMA page_size`).Scan(&size))
	return (pages - free) * size, err
}

// Unsent returns the number of recorded trips that no organization has received yet.
func (s *Store) Unsent() (n int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM trips t JOIN sessions s ON s.id = t.session WHERE t.hidden = 0 AND s.uploaded = 0 AND s.purged = 0`).Scan(&n)
	return n
}

// Connected prepares the queue for a new connection. Drives that another organization
// received, even in part, stay there. Earlier drives are sent only if the user wants it.
func (s *Store) Connected(withHistory bool) error {
	return s.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE sessions SET sync = CASE WHEN uploaded = 0 AND (? OR ended = 0) THEN 1 ELSE 0 END`, withHistory)
		return err
	})
}

// ---- trips

// Trip is a stored trip.
type Trip struct {
	ID        string               `json:"id"`
	StartedAt time.Time            `json:"startedAt"`
	EndedAt   time.Time            `json:"endedAt"`
	Active    bool                 `json:"active"`
	Synced    bool                 `json:"synced"`
	Vehicle   *protocol.VehicleRef `json:"vehicleRef"`
	Source    string               `json:"source"`

	DurationS         float64          `json:"durationS"`
	MovingS           float64          `json:"movingS"`
	DistanceM         *float64         `json:"distanceM"`
	DistanceMethod    string           `json:"distanceMethod"`
	MaxSpeedKmh       *float64         `json:"maxSpeedKmh"`
	AvgMovingSpeedKmh *float64         `json:"avgMovingSpeedKmh"`
	FuelUsedL         *float64         `json:"fuelUsedL"`
	EnergyUsedKwh     *float64         `json:"energyUsedKwh"`
	Quality           drive.Quality    `json:"quality"`
	Condition         *drive.Condition `json:"condition"`
	Stats             *drive.Stats     `json:"stats"`
}

// Process calculates trips and roads from new samples and applies the limits.
func (s *Store) Process(now time.Time) error {
	s.mu.Lock()
	var ids []string
	rows, err := s.db.Query(`SELECT id FROM sessions WHERE dirty = 1 AND purged = 0 ORDER BY ordinal LIMIT 50`)
	if err == nil {
		for rows.Next() {
			var id string
			if err = rows.Scan(&id); err != nil {
				break
			}
			ids = append(ids, id)
		}
		err = errors.Join(err, rows.Err(), rows.Close())
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.tx(func(tx *sql.Tx) error { return s.processSession(tx, id) }); err != nil {
			return fmt.Errorf("session %s: %w", id, err)
		}
	}
	if err := s.refresh(); err != nil {
		return err
	}
	return s.limit(now)
}

func (s *Store) processSession(tx *sql.Tx, id string) error {
	var ended bool
	var drawn, from int64
	var source, vehicle string
	if err := tx.QueryRow(`SELECT ended, drawn, source, vehicle FROM sessions WHERE id = ?`, id).Scan(&ended, &drawn, &source, &vehicle); err != nil {
		return err
	}
	base := 0
	// Completed trips are final: continue with the open one, or after the last one.
	var idx int
	var first, last int64
	var active bool
	switch err := tx.QueryRow(`SELECT idx, first_seq, last_seq, active FROM trips WHERE session = ? ORDER BY idx DESC LIMIT 1`, id).Scan(&idx, &first, &last, &active); {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return err
	case active:
		from, base = first, idx
	default:
		from, base = last+1, idx+1
	}
	pts, err := s.buf.Points(id, from, func(next int64) ([]drive.Point, error) { return points(tx, id, next, math.MaxInt64) })
	if err != nil {
		return err
	}
	trips := drive.Compute(pts, !ended)
	for i, t := range trips {
		path := pts[t.First : t.Last+1]
		data, err := summary(&t, path)
		if err != nil {
			return err
		}
		track := []byte{} // the track of an open trip is read from its samples
		if !t.Active {
			full, err := points(tx, id, path[0].Seq, path[len(path)-1].Seq) // with all values
			if err != nil {
				return err
			}
			if track, err = pack(full); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO trips (session, idx, started, first_seq, last_seq, active, data, track, version) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (session, idx) DO UPDATE SET last_seq = excluded.last_seq, active = excluded.active, data = excluded.data, track = excluded.track, version = excluded.version`,
			id, base+i, path[0].At.UnixMilli(), path[0].Seq, path[len(path)-1].Seq, t.Active, data, track, tripVersion); err != nil {
			return err
		}
		for len(path) > 1 && path[1].Seq <= drawn {
			path = path[1:]
		}
		for _, p := range drive.RoadPieces(path) {
			if _, err := tx.Exec(`INSERT INTO roads (cx, cy, x, y, px, py) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (cx, cy) DO NOTHING`, p.CX, p.CY, p.X, p.Y, p.PX, p.PY); err != nil {
				return err
			}
		}
		drawn = max(drawn, path[len(path)-1].Seq)
	}
	if _, err = tx.Exec(`UPDATE sessions SET dirty = 0, drawn = ? WHERE id = ?`, drawn, id); err != nil {
		return err
	}
	if ended {
		s.buf.Drop(id)
	} else {
		s.buf.Keep(id, from, pts, len(pts))
	}
	return nil
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func points(q querier, session string, from, to int64) ([]drive.Point, error) {
	rows, err := q.Query(`SELECT seq, at, data FROM samples WHERE session = ? AND seq BETWEEN ? AND ? ORDER BY seq`, session, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var pts []drive.Point
	for rows.Next() {
		var seq, at int64
		var data []byte
		if err := rows.Scan(&seq, &at, &data); err != nil {
			return nil, err
		}
		p, err := drive.Decode(seq, time.UnixMilli(at).UTC(), data)
		if err != nil {
			return nil, err
		}
		pts = append(pts, p)
	}
	return pts, rows.Err()
}

// pack stores a completed track. All values of a long drive are several megabytes of
// text, which shrink to a tenth.
func pack(path []drive.Point) ([]byte, error) {
	track, err := drive.Track(drive.Downsample(path, true))
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if err := errors.Join(json.NewEncoder(w).Encode(track), w.Close()); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// unpack also reads the plain text of version 0.2.
func unpack(raw []byte) (track []drive.TrackPoint, err error) {
	if len(raw) > 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		r, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		err = json.NewDecoder(r).Decode(&track)
		return track, err
	}
	err = json.Unmarshal(raw, &track)
	return track, err
}

func summary(t *drive.Trip, path []drive.Point) (string, error) {
	data, err := json.Marshal(Trip{StartedAt: path[0].At, EndedAt: path[len(path)-1].At, DurationS: t.DurationS, MovingS: t.MovingS, DistanceM: t.DistanceM,
		DistanceMethod: t.DistanceMethod, MaxSpeedKmh: t.MaxSpeedKmh, AvgMovingSpeedKmh: t.AvgMovingKmh, FuelUsedL: t.FuelUsedL, EnergyUsedKwh: t.EnergyUsedKwh,
		Quality: t.Quality, Condition: t.Condition, Stats: t.Stats})
	return string(data), err
}

// refresh calculates trips of older versions again while their samples exist, so that
// they get the values which that version did not keep. Few at a time: driving goes first.
func (s *Store) refresh() error {
	return s.tx(func(tx *sql.Tx) error {
		for range 5 {
			var session string
			var idx int
			var first, last int64
			switch err := tx.QueryRow(`SELECT t.session, t.idx, t.first_seq, t.last_seq FROM trips t JOIN sessions s ON s.id = t.session
				WHERE t.version < ? AND t.active = 0 AND t.hidden = 0 AND s.purged = 0 ORDER BY t.started DESC LIMIT 1`, tripVersion).Scan(&session, &idx, &first, &last); {
			case errors.Is(err, sql.ErrNoRows):
				return nil
			case err != nil:
				return err
			}
			path, err := points(tx, session, first, last)
			if err != nil {
				return err
			}
			// Without all samples the stored result is the better one.
			if len(path) < 2 || path[0].Seq != first || path[len(path)-1].Seq != last {
				if _, err := tx.Exec(`UPDATE trips SET version = ? WHERE session = ? AND idx = ?`, tripVersion, session, idx); err != nil {
					return err
				}
				continue
			}
			t := drive.Measure(path)
			data, err := summary(&t, path)
			if err != nil {
				return err
			}
			track, err := pack(path)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE trips SET data = ?, track = ?, version = ? WHERE session = ? AND idx = ?`, data, track, tripVersion, session, idx); err != nil {
				return err
			}
		}
		return nil
	})
}

func tripID(session string, idx int) string { return fmt.Sprintf("%s.%d", session, idx) }

func parseTripID(id string) (session string, idx int, err error) {
	session, n, ok := strings.Cut(id, ".")
	if !ok {
		return "", 0, errors.New("invalid trip")
	}
	_, err = fmt.Sscanf(n, "%d", &idx)
	return session, idx, err
}

// Trips returns the newest trips first.
func (s *Store) Trips(limit int) ([]Trip, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT t.session, t.idx, t.active, t.data, s.vehicle, s.source, s.uploaded >= t.last_seq FROM trips t JOIN sessions s ON s.id = t.session
		WHERE t.hidden = 0 ORDER BY t.started DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Trip{}
	for rows.Next() {
		var t Trip
		var session, data, vehicle, source string
		var idx int
		var active, synced bool
		if err := rows.Scan(&session, &idx, &active, &data, &vehicle, &source, &synced); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(data), &t), json.Unmarshal([]byte(vehicle), &t.Vehicle)); err != nil {
			return nil, err
		}
		t.ID, t.Active, t.Synced, t.Source = tripID(session, idx), active, synced, source
		out = append(out, t)
	}
	return out, rows.Err()
}

// Current returns the trip that is being driven, or nil.
func (s *Store) Current() *Trip {
	s.mu.Lock()
	defer s.mu.Unlock()
	var data string
	if err := s.db.QueryRow(`SELECT t.data FROM trips t JOIN sessions s ON s.id = t.session WHERE t.active = 1 AND s.ended = 0 ORDER BY t.started DESC LIMIT 1`).Scan(&data); err != nil {
		return nil
	}
	var t Trip
	if json.Unmarshal([]byte(data), &t) != nil {
		return nil
	}
	return &t
}

// ErrNotFound means that a trip does not exist.
var ErrNotFound = errors.New("this trip does not exist")

// Track returns the track of a trip.
func (s *Store) Track(id string) ([]drive.TrackPoint, error) {
	session, idx, err := parseTripID(id)
	if err != nil {
		return nil, ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw []byte
	var active bool
	var first, last int64
	if err := s.db.QueryRow(`SELECT track, active, first_seq, last_seq FROM trips WHERE session = ? AND idx = ? AND hidden = 0`, session, idx).Scan(&raw, &active, &first, &last); err != nil {
		return nil, ErrNotFound
	}
	var track []drive.TrackPoint
	if active {
		path, err := points(s.db, session, first, last)
		if err != nil {
			return nil, err
		}
		if track, err = drive.Track(drive.Downsample(path, true)); err != nil {
			return nil, err
		}
	} else if track, err = unpack(raw); err != nil {
		return nil, err
	}
	return drive.Finish(track, drive.MaxTrackPoints), nil
}

// DeleteTrip removes a trip from this PC. A drive without other trips is not uploaded any
// more. What an organization has already received stays there.
func (s *Store) DeleteTrip(id string) error {
	session, idx, err := parseTripID(id)
	if err != nil {
		return ErrNotFound
	}
	return s.tx(func(tx *sql.Tx) error {
		res, err := tx.Exec(`UPDATE trips SET hidden = 1, track = '[]' WHERE session = ? AND idx = ? AND active = 0 AND hidden = 0`, session, idx)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(`UPDATE sessions SET sync = 0 WHERE id = ? AND ended = 1 AND NOT EXISTS (SELECT 1 FROM trips WHERE session = ? AND hidden = 0)`, session, session)
		return err
	})
}

// Roads returns driven pieces after a cursor as a flat list of x1, y1, x2, y2.
func (s *Store) Roads(after int64) (cursor int64, lines []float64, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT n, px, py, x, y FROM roads WHERE n > ? ORDER BY n`, after)
	if err != nil {
		return after, nil, err
	}
	defer rows.Close()
	cursor, lines = after, []float64{}
	for rows.Next() {
		var px, py, x, y float64
		if err := rows.Scan(&cursor, &px, &py, &x, &y); err != nil {
			return after, nil, err
		}
		lines = append(lines, px, py, x, y)
	}
	return cursor, lines, rows.Err()
}

// HistoryPoint is a recent sample.
type HistoryPoint struct {
	At     time.Time       `json:"at"`
	Sample json.RawMessage `json:"sample"`
}

// History returns the samples since a time.
func (s *Store) History(since time.Time) ([]HistoryPoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT p.at, p.data FROM sessions s JOIN samples p ON p.session = s.id
		WHERE s.last >= ? AND p.at >= ? ORDER BY p.at LIMIT 5000`, since.UnixMilli(), since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryPoint{}
	for rows.Next() {
		var at int64
		var data string
		if err := rows.Scan(&at, &data); err != nil {
			return nil, err
		}
		out = append(out, HistoryPoint{time.UnixMilli(at).UTC(), json.RawMessage(data)})
	}
	return out, rows.Err()
}

// limit removes the detailed samples of old drives. Trips, tracks and roads stay. Beyond
// the size limit, drives that were uploaded go first.
func (s *Store) limit(now time.Time) error {
	return s.tx(func(tx *sql.Tx) error {
		purge := func(where string, args ...any) (int64, error) {
			var lost int64
			if err := tx.QueryRow(`SELECT COALESCE(SUM(last_seq - uploaded), 0) FROM sessions WHERE sync = 1 AND purged = 0 AND ended = 1 AND dirty = 0 AND `+where, args...).Scan(&lost); err != nil {
				return 0, err
			}
			if _, err := tx.Exec(`DELETE FROM samples WHERE session IN (SELECT id FROM sessions WHERE purged = 0 AND ended = 1 AND dirty = 0 AND `+where+`)`, args...); err != nil {
				return 0, err
			}
			res, err := tx.Exec(`UPDATE sessions SET purged = 1 WHERE purged = 0 AND ended = 1 AND dirty = 0 AND `+where, args...)
			if err != nil {
				return 0, err
			}
			s.dropped += lost
			return res.RowsAffected()
		}
		if _, err := purge(`last < ?`, now.Add(-keepSamples).UnixMilli()); err != nil {
			return err
		}
		for range 200 {
			var pages, free, size int64
			if err := errors.Join(tx.QueryRow(`PRAGMA page_count`).Scan(&pages), tx.QueryRow(`PRAGMA freelist_count`).Scan(&free), tx.QueryRow(`PRAGMA page_size`).Scan(&size)); err != nil {
				return err
			}
			if (pages-free)*size <= s.maxBytes {
				return nil
			}
			n, err := purge(`id = (SELECT id FROM sessions WHERE purged = 0 AND ended = 1 AND dirty = 0 ORDER BY (uploaded < last_seq AND sync = 1), ordinal LIMIT 1)`)
			if err != nil || n == 0 {
				return err
			}
		}
		return nil
	})
}

// ImportSpool takes over the queue files of agent 0.1.0 and removes them.
func (s *Store) ImportSpool(dir string) (int, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		return 0, err
	}
	slices.Sort(files)
	n := 0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			return n, err
		}
		var b protocol.Batch
		if json.Unmarshal(raw, &b) == nil && b.ValidateEnvelope() == nil {
			err := s.tx(func(tx *sql.Tx) error {
				for i := range b.Samples {
					if err := add(tx, providers.Output{SessionID: b.AgentSessionID, Ordinal: b.SessionOrdinal, Sample: &b.Samples[i]}); err != nil {
						return err
					}
				}
				if len(b.Samples) == 0 {
					return nil
				}
				// The server already has everything before the first queued sample.
				if _, err := tx.Exec(`UPDATE sessions SET uploaded = ? WHERE id = ? AND uploaded = 0 AND (SELECT MIN(seq) FROM samples WHERE session = ?) = ?`,
					b.Samples[0].Sequence-1, b.AgentSessionID, b.AgentSessionID, b.Samples[0].Sequence); err != nil {
					return err
				}
				_, err := tx.Exec(`UPDATE sessions SET ended = 1 WHERE id = ?`, b.AgentSessionID)
				return err
			})
			if err != nil {
				return n, err
			}
			n += len(b.Samples)
		}
		if err := os.Remove(f); err != nil {
			return n, err
		}
	}
	_ = os.Remove(dir)
	return n, nil
}
