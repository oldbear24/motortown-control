package drive

import "sort"

// Buffer keeps the decoded points of open sessions between two calculations, so that a
// drive of several hours is not read again every few seconds. It only saves work: without
// it, everything is loaded from the samples. It is not safe for concurrent use.
type Buffer struct{ open map[string]buffered }

type buffered struct {
	from int64 // the points are complete from this sequence on
	pts  []Point
}

// Points returns all points of a session from a sequence on. load gets the ones that are
// not known yet.
func (b *Buffer) Points(session string, from int64, load func(from int64) ([]Point, error)) ([]Point, error) {
	var known []Point
	next := from
	if c, ok := b.open[session]; ok && from >= c.from {
		known = c.pts[sort.Search(len(c.pts), func(i int) bool { return c.pts[i].Seq >= from }):]
		if n := len(known); n > 0 {
			next = known[n-1].Seq + 1
		}
	}
	added, err := load(next)
	if err != nil {
		return nil, err
	}
	return append(known, added...), nil
}

// Keep remembers the points for the next calculation. The first done points have been
// stored, so their complete samples are not needed any more.
func (b *Buffer) Keep(session string, from int64, pts []Point, done int) {
	for i := range pts[:done] {
		pts[i].Data = nil
	}
	if b.open == nil {
		b.open = map[string]buffered{}
	}
	b.open[session] = buffered{from, pts}
}

// Drop forgets a session that ended or has to be read again.
func (b *Buffer) Drop(session string) { delete(b.open, session) }
