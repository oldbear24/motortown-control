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
)

// Handling is cargo that was loaded (positive) or unloaded (negative) at one stop.
type Handling struct {
	Seq  int64
	At   time.Time
	Pos  *protocol.Position
	Kg   float64
	Open bool // the vehicle has not left yet, so the weight may still change
}

// Handlings finds loading and unloading by the weight of the cargo. The game reports no
// such event. A different number of trailers is coupling, not cargo.
func Handlings(pts []Point, sessionOpen bool) []Handling {
	var out []Handling
	var cur *Handling
	finish := func(open bool) {
		if cur != nil && math.Abs(cur.Kg) >= handlingMinKg {
			cur.Kg, cur.Open = units.Round(cur.Kg, 1), open
			out = append(out, *cur)
		}
		cur = nil
	}
	for i := 1; i < len(pts); i++ {
		a, b := &pts[i-1], &pts[i]
		if a.CargoKg == nil || b.CargoKg == nil {
			finish(false)
			continue
		}
		fast := b.SpeedKmh != nil && *b.SpeedKmh >= handlingKmh
		if cur != nil && (fast || (b.Pos != nil && cur.Pos != nil && Distance(b.Pos, cur.Pos) > handlingAreaM)) {
			finish(false)
		}
		d := *b.CargoKg - *a.CargoKg
		if math.Abs(d) < 0.5 || fast || a.Trailers != b.Trailers {
			continue
		}
		// Telemetry stops while the driver walks. The weight may change meanwhile, but
		// only if it is the same place.
		if b.At.Sub(a.At) > gapNotice && (a.Pos == nil || b.Pos == nil || Distance(a.Pos, b.Pos) > handlingStayM) {
			finish(false)
			continue
		}
		if cur != nil && (cur.Kg > 0) != (d > 0) {
			finish(false)
		}
		if cur == nil {
			cur = &Handling{Seq: b.Seq, At: b.At, Pos: b.Pos}
		}
		cur.Kg += d
	}
	finish(sessionOpen)
	return out
}
