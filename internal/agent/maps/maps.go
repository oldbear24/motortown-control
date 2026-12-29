// Package maps keeps a copy of the organization's map images on this PC, so that the map
// of the app also works without a connection.
package maps

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
)

// Map is one image with its place in the game world.
type Map struct {
	ID          string          `json:"id"`
	File        string          `json:"file"`
	Width       int             `json:"width"`
	Height      int             `json:"height"`
	Transform   json.RawMessage `json:"transform"`
	Attribution string          `json:"attribution"`
}

// World is what the app knows about the map of the organization.
type World struct {
	Maps   []Map           `json:"maps"`
	Places json.RawMessage `json:"places"` // points of interest, shown as the server sent them
}

// Source is the server.
type Source interface {
	Maps(ctx context.Context) (*World, error)
	MapFile(ctx context.Context, id string, w io.Writer) error
}

const index = "world.json"

// The names come from the server and become file names here.
var safe = regexp.MustCompile(`^[A-Za-z0-9_]{1,120}\.(png|jpg|jpeg|webp)$`)

// Folder is the copy on this PC. It is safe for concurrent use.
type Folder struct {
	Dir string
	mu  sync.Mutex
}

// World returns the stored copy.
func (f *Folder) World() *World {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.world()
}

func (f *Folder) world() *World {
	w := &World{}
	raw, err := os.ReadFile(filepath.Join(f.Dir, index))
	if err != nil || json.Unmarshal(raw, w) != nil {
		w = &World{}
	}
	if w.Maps == nil {
		w.Maps = []Map{}
	}
	if len(w.Places) == 0 || string(w.Places) == "null" {
		w.Places = json.RawMessage("[]")
	}
	return w
}

// Path returns the file of an image, or "".
func (f *Folder) Path(id string) string {
	for _, m := range f.World().Maps {
		if m.ID == id && safe.MatchString(m.File) {
			return filepath.Join(f.Dir, m.File)
		}
	}
	return ""
}

// Sync loads new images and removes those that the organization does not have any more.
// valid tells whether the source is still the right one when everything is loaded.
func (f *Folder) Sync(ctx context.Context, s Source, valid func() bool) error {
	w, err := s.Maps(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(f.Dir, 0o700); err != nil {
		return err
	}
	w.Maps = slices.DeleteFunc(w.Maps, func(m Map) bool { return !safe.MatchString(m.File) })
	for _, m := range w.Maps {
		name := filepath.Join(f.Dir, m.File)
		if _, err := os.Stat(name); err == nil {
			continue
		}
		if err := load(ctx, s, m.ID, name); err != nil {
			return err
		}
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !valid() {
		return nil // disconnected meanwhile
	}
	for _, old := range f.world().Maps {
		if safe.MatchString(old.File) && !slices.ContainsFunc(w.Maps, func(m Map) bool { return m.File == old.File }) {
			_ = os.Remove(filepath.Join(f.Dir, old.File))
		}
	}
	return os.WriteFile(filepath.Join(f.Dir, index), raw, 0o600)
}

func load(ctx context.Context, s Source, id, name string) error {
	part := name + ".part"
	w, err := os.OpenFile(part, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(s.MapFile(ctx, id, w), w.Close()); err != nil {
		_ = os.Remove(part)
		return err
	}
	return os.Rename(part, name)
}

// Clear removes the copy. It only touches files that Sync has written.
func (f *Folder) Clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.world().Maps {
		if safe.MatchString(m.File) {
			_ = os.Remove(filepath.Join(f.Dir, m.File))
		}
	}
	_ = os.Remove(filepath.Join(f.Dir, index))
}
