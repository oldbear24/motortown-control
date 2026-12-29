package maps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type server struct {
	maps  []Map
	loads int
	fail  bool
}

func (s *server) Maps(context.Context) (*World, error) {
	return &World{Maps: slices.Clone(s.maps), Places: json.RawMessage(`[{"kind":"fuel"}]`)}, nil
}
func (s *server) MapFile(_ context.Context, id string, w io.Writer) error {
	s.loads++
	_, _ = io.WriteString(w, "half")
	if s.fail {
		return errors.New("interrupted")
	}
	_, err := fmt.Fprintf(w, " of %s", id)
	return err
}

func TestCopyOnThisPC(t *testing.T) {
	yes := func() bool { return true }
	s := &server{maps: []Map{{ID: "a", File: "a_1.png"}, {ID: "b", File: "b_1.webp"}, {ID: "c", File: "../../evil.png"}, {ID: "d", File: "run.exe"}}}
	f := &Folder{Dir: filepath.Join(t.TempDir(), "maps")}
	s.fail = true
	if f.Sync(t.Context(), s, yes) == nil || len(f.World().Maps) != 0 {
		t.Fatal("an interrupted download was accepted")
	}
	s.fail = false
	if err := f.Sync(t.Context(), s, yes); err != nil || len(f.World().Maps) != 2 {
		t.Fatalf("%v %v", f.World().Maps, err)
	}
	if raw, err := os.ReadFile(f.Path("a")); err != nil || string(raw) != "half of a" {
		t.Fatalf("%q %v", raw, err)
	}
	if f.Path("c") != "" || f.Path("nothing") != "" {
		t.Fatal("a file outside the folder")
	}
	if got := string(f.World().Places); got != `[{"kind":"fuel"}]` {
		t.Fatalf("places %s", got)
	}
	before := s.loads
	s.maps = []Map{{ID: "a", File: "a_2.png"}}
	if err := f.Sync(t.Context(), s, yes); err != nil || s.loads != before+1 || len(f.World().Maps) != 1 {
		t.Fatalf("%d downloads, %v", s.loads-before, err)
	}
	if files, _ := os.ReadDir(f.Dir); len(files) != 2 {
		t.Fatalf("old files were kept: %v", files)
	}
	s.maps = nil
	if err := f.Sync(t.Context(), s, func() bool { return false }); err != nil || len(f.World().Maps) != 1 {
		t.Fatal("a connection that has ended changed the copy")
	}
	f.Clear()
	if files, _ := os.ReadDir(f.Dir); len(files) != 0 || len(f.World().Maps) != 0 {
		t.Fatalf("%v", files)
	}
}
