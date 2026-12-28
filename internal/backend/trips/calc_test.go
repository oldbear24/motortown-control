package trips

import (
	"math"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

var t0 = time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)

// drive produces one point per second along +X at a constant speed.
func drive(from int64, seconds int, start time.Time, x0, kmh float64) []Point {
	pts := make([]Point, seconds)
	for i := range pts {
		x := x0 + kmh/3.6*float64(i)
		pts[i] = Point{Seq: from + int64(i), At: start.Add(time.Duration(i) * time.Second),
			Pos: &protocol.Position{X: x}, SpeedKmh: protocol.Ptr(kmh),
			FuelL: protocol.Ptr(100 - 0.01*float64(i)), OdometerKm: protocol.Ptr(1000 + x/1000)}
	}
	return pts
}

func near(t *testing.T, name string, got *float64, want, tolerance float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > tolerance {
		t.Fatalf("%s: got %v, want %v", name, deref(got), want)
	}
}

func deref(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func one(t *testing.T, trips []Trip) Trip {
	t.Helper()
	if len(trips) != 1 {
		t.Fatalf("got %d trips, want 1: %+v", len(trips), trips)
	}
	return trips[0]
}

func TestSteadyDrive(t *testing.T) {
	trip := one(t, Compute(drive(1, 101, t0, 0, 72), false)) // 20 m/s for 100 s
	near(t, "distance", trip.DistanceM, 2000, 0.5)
	near(t, "odometer", trip.OdometerM, 2000, 0.5)
	near(t, "fuel", trip.FuelUsedL, 1.0, 0.001)
	near(t, "average", trip.AvgMovingKmh, 72, 0.1)
	near(t, "max", trip.MaxSpeedKmh, 72, 0)
	if trip.DistanceMethod != "position" || trip.DurationS != 100 || trip.MovingS != 100 || trip.Active {
		t.Fatalf("%+v", trip)
	}
}

func TestUnknownStaysUnknown(t *testing.T) {
	pts := drive(1, 60, t0, 0, 72)
	for i := range pts {
		pts[i].FuelL, pts[i].Pos, pts[i].OdometerKm = nil, nil, nil
	}
	trip := one(t, Compute(pts, false))
	if trip.FuelUsedL != nil || trip.EnergyUsedKwh != nil || trip.BalanceChange != nil || trip.OdometerM != nil {
		t.Fatalf("unknown values must stay nil: %+v", trip)
	}
	if trip.DistanceMethod != "speed_estimate" {
		t.Fatalf("method %q", trip.DistanceMethod)
	}
	near(t, "estimated distance", trip.DistanceM, 59*20, 0.5)

	for i := range pts {
		pts[i].Pos, pts[i].SpeedKmh = nil, nil
	}
	if got := Compute(pts, false); len(got) != 0 {
		t.Fatalf("no movement evidence must not create a trip: %+v", got)
	}
}

func TestOdometerUsedWithoutPosition(t *testing.T) {
	pts := drive(1, 60, t0, 0, 72)
	for i := range pts {
		pts[i].Pos = nil // the member does not share the location
	}
	if trip := one(t, Compute(pts, false)); trip.DistanceMethod != "odometer" {
		t.Fatalf("method %q", trip.DistanceMethod)
	}
}

func TestTeleportIsNotDistance(t *testing.T) {
	pts := append(drive(1, 60, t0, 0, 72), drive(61, 60, t0.Add(60*time.Second), 50_000, 72)...)
	trip := one(t, Compute(pts, false))
	near(t, "distance", trip.DistanceM, 2*59*20, 1)
	if trip.Quality.PositionJumps != 1 {
		t.Fatalf("jumps %d", trip.Quality.PositionJumps)
	}
}

func TestRefuelIsNotConsumption(t *testing.T) {
	pts := drive(1, 100, t0, 0, 72)
	for i := 50; i < 100; i++ {
		pts[i].FuelL = protocol.Ptr(*pts[i].FuelL + 200)
	}
	trip := one(t, Compute(pts, false))
	near(t, "fuel", trip.FuelUsedL, 0.98, 0.001)
	if trip.Quality.Refuels != 1 {
		t.Fatalf("refuels %d", trip.Quality.Refuels)
	}
	for i := 50; i < 100; i++ {
		pts[i].FuelL = protocol.Ptr(*pts[i].FuelL - 250) // the level suddenly drops
	}
	trip = one(t, Compute(pts, false))
	near(t, "fuel after drop", trip.FuelUsedL, 0.98, 0.001)
	if trip.Quality.FuelAnomalies != 1 {
		t.Fatalf("anomalies %d", trip.Quality.FuelAnomalies)
	}
}

func TestPauseIsNotDrivingTime(t *testing.T) {
	pts := drive(1, 60, t0, 0, 72)
	last := pts[59]
	for i := range 30 {
		p := last
		p.Seq, p.At, p.Paused, p.SpeedKmh = int64(60+i), last.At.Add(time.Duration(i+1)*time.Second), true, protocol.Ptr(0.0)
		pts = append(pts, p)
	}
	pts = append(pts, drive(90, 60, pts[len(pts)-1].At.Add(time.Second), last.Pos.X, 72)...)
	trip := one(t, Compute(pts, false))
	if trip.PausedS != 31 || trip.MovingS != 118 {
		t.Fatalf("paused %v moving %v", trip.PausedS, trip.MovingS)
	}
	near(t, "distance", trip.DistanceM, 2*59*20, 1)
}

func TestSplitting(t *testing.T) {
	first := drive(1, 60, t0, 0, 72)
	gap := append(append([]Point{}, first...), drive(61, 60, t0.Add(10*time.Minute), 1200, 72)...)
	if got := Compute(gap, false); len(got) != 2 {
		t.Fatalf("a long hole must split: %d", len(got))
	}
	idle := append([]Point{}, first...)
	for i := range 700 {
		p := first[59]
		p.Seq, p.At, p.SpeedKmh = int64(60+i), first[59].At.Add(time.Duration(i+1)*time.Second), protocol.Ptr(0.0)
		idle = append(idle, p)
	}
	if got := one(t, Compute(idle, true)); got.Active || got.Last != 59 {
		t.Fatalf("a trip ends at its last movement after a long stop: %+v", got)
	}
	idle = append(idle, drive(760, 60, idle[len(idle)-1].At.Add(time.Second), first[59].Pos.X, 72)...)
	got := Compute(idle, true)
	if len(got) != 2 || got[0].Active || !got[1].Active {
		t.Fatalf("%+v", got)
	}
}

func TestShortMovementIsIgnored(t *testing.T) {
	if got := Compute(drive(1, 4, t0, 0, 72), false); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

// The processor recalculates only the tail of a session. That must equal a full run.
func TestTailEqualsFullCalculation(t *testing.T) {
	pts := append(drive(1, 60, t0, 0, 72), drive(61, 90, t0.Add(10*time.Minute), 1200, 54)...)
	full := Compute(pts, true)
	tail := Compute(pts[full[1].First:], true)
	if len(tail) != 1 || *tail[0].DistanceM != *full[1].DistanceM || tail[0].DurationS != full[1].DurationS {
		t.Fatalf("tail %+v, full %+v", tail, full[1])
	}
}

func TestDownsampleGrowsMonotonically(t *testing.T) {
	pts := drive(1, 120, t0, 0, 36)
	short, long := Downsample(pts[:60], false), Downsample(pts, true)
	for i := range short {
		if short[i].Seq != long[i].Seq {
			t.Fatalf("breadcrumb %d changed", i)
		}
	}
	if long[len(long)-1].Seq != 120 || len(long) > 26 {
		t.Fatalf("unexpected result: %d points", len(long))
	}
}
