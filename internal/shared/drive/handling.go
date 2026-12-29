package drive

import (
	"math"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
	"github.com/oldbear24/motortown-control/internal/shared/units"
)

const (
	handlingKmh   = 20.0  // faster than this, a changed weight is lost cargo and not unloading
	handlingAreaM = 150.0 // one stop
	handlingStayM = 50.0  // the vehicle stood still while its driver was outside
	handlingMinKg = 3.0
	paidBefore    = 15 * time.Second // the payment may come before the weight changes
)

// Handling is cargo that was loaded (positive) or unloaded (negative) at one stop.
type Handling struct {
	Seq  int64
	At   time.Time
	Pos  *protocol.Position
	Kg   float64
	Open bool // the vehicle has not left yet, so the weight may still change
	// Paid is by how much the balance rose while cargo was unloaded. The game does not say
	// what for. Nil means that the balance is not known.
	Paid *int64
}

// Handlings finds loading and unloading by the weight of the cargo. The game reports no
// such event. A different number of trailers is coupling, not cargo.
func Handlings(pts []Point, sessionOpen bool) []Handling {
	var out []Handling
	var cur *Handling
	first, free := 0, 1 // where the stop began, and the first step that belongs to no earlier one
	finish := func(end int, open bool) {
		if cur != nil && math.Abs(cur.Kg) >= handlingMinKg {
			if cur.Kg < 0 {
				from := first
				for from > free && pts[first].At.Sub(pts[from-1].At) <= paidBefore {
					from--
				}
				cur.Paid = rise(pts, from, end)
			}
			cur.Kg, cur.Open = units.Round(cur.Kg, 1), open
			out = append(out, *cur)
			free = end + 1
		}
		cur = nil
	}
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		if a.CargoKg == nil || b.CargoKg == nil {
			finish(i-1, false)
			continue
		}
		fast := b.SpeedKmh != nil && *b.SpeedKmh >= handlingKmh
		if cur != nil && (fast || (b.Pos != nil && cur.Pos != nil && Distance(b.Pos, cur.Pos) > handlingAreaM)) {
			finish(i, false)
		}
		d := *b.CargoKg - *a.CargoKg
		if math.Abs(d) < 0.5 || fast || a.Trailers != b.Trailers {
			continue
		}
		// Telemetry stops while the driver walks. The weight may change meanwhile, but
		// only if it is the same place.
		if b.At.Sub(a.At) > gapNotice && (a.Pos == nil || b.Pos == nil || Distance(a.Pos, b.Pos) > handlingStayM) {
			finish(i-1, false)
			continue
		}
		if cur != nil && (cur.Kg > 0) != (d > 0) {
			finish(i-1, false)
		}
		if cur == nil {
			cur, first = &Handling{Seq: b.Seq, At: b.At, Pos: b.Pos}, i
		}
		cur.Kg += d
	}
	finish(len(pts)-1, sessionOpen)
	return out
}

// rise adds up the increases of the balance in the steps that end at from to end.
func rise(pts []Point, from, end int) *int64 {
	var sum *int64
	for i := max(from, 1); i <= end; i++ {
		a, b := pts[i-1].Money, pts[i].Money
		if a == nil || b == nil {
			continue
		}
		if sum == nil {
			sum = new(int64)
		}
		*sum += max(0, *b-*a)
	}
	return sum
}
