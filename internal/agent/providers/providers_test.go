package providers

import (
	"fmt"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/agent/decoder/fixture"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

func packet(t *testing.T, f fixture.Fields) *decoder.Packet {
	t.Helper()
	p, err := decoder.Decode(fixture.Encode(f))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func base() fixture.Fields {
	return fixture.Fields{Minor: 2, TimestampUs: 1_000_000, VehicleID: 7, ClassHash: 1, PositionCm: [3]float32{12345, -6000, 100},
		RotationXYZW: [4]float32{0, 0, 0, 1}, RPM: 1500, MaxRPM: 3000, Gear: 3, SpeedKmh: 50, Flags: 2, FuelRatio: 0.5, FuelType: 2,
		CoolantTempC: 91.25, FuelAmount: 150, FuelCapacity: 300, OdometerKm: 1234.5, DestinationM: -1, GrossKg: 9000, CargoKg: 1000,
		CombinationKg: 20000, TrailersCargoKg: 5000, TrailerCount: 1, Key: "K", Name: "N", Money: 42}
}

func TestNormalizeByVersion(t *testing.T) {
	f := base()
	s := Normalize(packet(t, f), protocol.SourceNativeUDP, false)
	if s.Position.X != 123.45 || s.Position.Y != -60 || *s.CoolantTempC != 91.3 || *s.EngineOverheated || *s.FuelL != 150 || s.EnergyKwh != nil ||
		*s.GrossWeightKg != 20000 || *s.TrailerCount != 1 || s.DestinationDistanceM != nil || s.SpeedLimitKmh != nil || s.MoneyBalance != nil {
		t.Fatalf("%+v", s)
	}
	f.Flags2 = decoder.Flag2Overheated
	if s = Normalize(packet(t, f), protocol.SourceNativeUDP, true); !*s.EngineOverheated || *s.MoneyBalance != 42 {
		t.Fatalf("%+v", s)
	}
	f.Minor = 1
	if s = Normalize(packet(t, f), protocol.SourceNativeUDP, false); s.TrailerCount != nil || s.TrailerCargoWeightKg != nil || *s.GrossWeightKg != 9000 {
		t.Fatalf("v1.1 must not claim trailer data: %+v", s)
	}
	f.Minor = 0
	s = Normalize(packet(t, f), protocol.SourceNativeUDP, true)
	if s.CoolantTempC != nil || s.FuelL != nil || s.OdometerKm != nil || s.GrossWeightKg != nil || s.AIDriving != nil || s.MoneyBalance != nil || *s.FuelPercent != 50 {
		t.Fatalf("v1.0 must leave newer fields unknown: %+v", s)
	}
}

func TestNormalizeDetails(t *testing.T) {
	f := base()
	f.Turn, f.Mission, f.Weather, f.Destination, f.TorqueNm, f.PowerKw, f.BoostBar, f.FuelRateLph, f.Hour, f.AirC = 1, 3, 1, 2, 800.4, 210.26, 1.234, 40.04, 13.5, 21
	f.CruiseKmh, f.LimiterKmh, f.AccelCmS2 = 80, 90, [3]float32{150, 0, 0}
	f.Wheels = []fixture.Wheel{{TireC: 81.6, BrakeC: 200, Damage: 0.1, ForwardM: 4, RightM: -1, Surface: 5, Contact: 1}, {Surface: 0}}
	s := Normalize(packet(t, f), protocol.SourceNativeUDP, false)
	if s.TurnSignal != "left" || s.Mission != "delivery" || s.Weather != "rain" || s.Destination != "cargo" || *s.TorqueNm != 800 || *s.PowerKw != 210.3 ||
		*s.BoostBar != 1.23 || *s.FuelRateLph != 40 || *s.TimeOfDayH != 13.5 || *s.AccelMs2 != 1.5 || s.Race != nil {
		t.Fatalf("%+v", s)
	}
	if s.CruiseKmh != nil || s.LimiterKmh != nil {
		t.Fatal("targets are shown only while the function is active")
	}
	if len(s.Wheels) != 2 || s.Wheels[0].TireTempC != 82 || s.Wheels[0].Surface != "asphalt" || s.Wheels[1].Surface != "" {
		t.Fatalf("%+v", s.Wheels)
	}
	if err := func() error { s.Sequence, s.CapturedAt = 1, time.Now(); return s.Validate() }(); err != nil {
		t.Fatal(err)
	}
	f.Flags |= decoder.FlagCruise
	f.Flags2 = decoder.Flag2LimiterActive
	f.RaceSource, f.Race, f.Lap, f.Mission = 1, [4]float32{60, 20, 0, 0}, 1, 200
	s = Normalize(packet(t, f), protocol.SourceNativeUDP, false)
	if *s.CruiseKmh != 80 || *s.LimiterKmh != 90 || s.Race.Kind != "event" || s.Race.LastLapS != nil || *s.Race.Lap != 1 || s.Race.Position != nil || s.Mission != "unknown" {
		t.Fatalf("%+v %+v", s, s.Race)
	}
	f.Minor = 0
	if s = Normalize(packet(t, f), protocol.SourceNativeUDP, false); s.Wheels != nil || s.Weather != "" || s.TorqueNm != nil || s.Steering != nil {
		t.Fatalf("v1.0 has no details: %+v", s)
	}
}

func TestNormalizeSpecialVehicles(t *testing.T) {
	f := base()
	f.FuelType = decoder.FuelElectric
	if s := Normalize(packet(t, f), protocol.SourceNativeUDP, false); s.FuelL != nil || *s.EnergyKwh != 150 {
		t.Fatal("electric vehicles report kWh, not litres")
	}
	f.FuelType = decoder.FuelNone
	if s := Normalize(packet(t, f), protocol.SourceNativeUDP, false); s.FuelL != nil || s.FuelPercent != nil {
		t.Fatal("a vehicle without a tank has no fuel level")
	}
	f.MaxRPM = 0
	if s := Normalize(packet(t, f), protocol.SourceNativeUDP, false); s.RPM != nil || s.CoolantTempC != nil {
		t.Fatal("a vehicle without an engine has no RPM or coolant temperature")
	}
}

func sampler() *Sampler {
	n := int64(0)
	return NewSampler(time.Second, protocol.SourceNativeUDP, false, func() (string, int64, error) {
		n++
		return fmt.Sprintf("session-%04d", n), n, nil
	})
}

func TestSamplerRateAndSessions(t *testing.T) {
	s, start, f := sampler(), time.Now(), base()
	var outs []Output
	push := func(offset time.Duration) {
		t.Helper()
		f.TimestampUs = 1_000_000 + offset.Microseconds()
		o, err := s.Push(packet(t, f), start.Add(offset))
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, o...)
	}
	for i := range 600 { // 10 seconds at 60 Hz
		push(time.Duration(i) * time.Second / 60)
	}
	if len(outs) != 10 || outs[9].Sample.Sequence != 10 {
		t.Fatalf("%d samples from 10 seconds", len(outs))
	}
	outs = nil
	f.VehicleID = 8
	push(11 * time.Second)
	if len(outs) != 2 || !outs[0].Ended || outs[1].Ordinal != 2 || outs[1].Sample.Sequence != 1 {
		t.Fatalf("a vehicle change starts a new session: %+v", outs)
	}
	outs = nil
	push(60 * time.Second) // a short stop outside the vehicle
	if len(outs) != 1 || outs[0].Ordinal != 2 {
		t.Fatalf("a short interruption keeps the session: %+v", outs)
	}
	if got := s.Expire(start.Add(100 * time.Second)); got != nil {
		t.Fatal("expired too early")
	}
	if got := s.Expire(start.Add(4 * time.Minute)); len(got) != 1 || !got[0].Ended {
		t.Fatal("silence ends the session")
	}
	outs = nil
	push(5 * time.Minute)
	if len(outs) != 1 || outs[0].Ordinal != 3 {
		t.Fatalf("%+v", outs)
	}
	f.TimestampUs = 5 // the game was restarted
	if o, _ := s.Push(packet(t, f), start.Add(5*time.Minute+time.Second)); len(o) != 2 || !o[0].Ended {
		t.Fatalf("a restarted game clock starts a new session: %+v", o)
	}
}

// The PC is busy for three seconds and then reads everything at once.
func TestLatePacketsKeepTheirTime(t *testing.T) {
	s, start, f := sampler(), time.Now(), base()
	var outs []Output
	for i := range 1200 { // 20 seconds at 60 Hz
		sent := time.Duration(i) * time.Second / 60
		received := sent + 2*time.Millisecond
		if sent >= 8*time.Second && sent < 11*time.Second {
			received = 11*time.Second + 2*time.Millisecond
		}
		f.TimestampUs = 77_000_000 + sent.Microseconds()
		o, err := s.Push(packet(t, f), start.Add(received))
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, o...)
	}
	if len(outs) != 20 {
		t.Fatalf("%d samples from 20 seconds", len(outs))
	}
	for i := 1; i < len(outs); i++ {
		if d := outs[i].Sample.CapturedAt.Sub(outs[i-1].Sample.CapturedAt); (d - time.Second).Abs() > 20*time.Millisecond {
			t.Fatalf("sample %d follows after %s", i+1, d)
		}
	}
}

// A game clock that has nothing to do with the arrival time must not produce old samples.
func TestImplausibleGameClockIsIgnored(t *testing.T) {
	s, start, f := sampler(), time.Now(), base()
	for i := range 60 {
		at := start.Add(time.Duration(i) * time.Second)
		f.TimestampUs = 1_000_000 + int64(i)*1000 // almost stands still
		outs, err := s.Push(packet(t, f), at)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range outs {
			if late := at.Sub(o.Sample.CapturedAt); late > maxDelay {
				t.Fatalf("a current sample is dated %s back", late)
			}
		}
	}
}

func TestSimulatorIsPlausible(t *testing.T) {
	for variant := range 3 {
		sim, err := NewSimulator(variant)
		if err != nil {
			t.Fatal(err)
		}
		var prev *decoder.Packet
		moved, stopped := 0.0, false
		for range 6000 { // 10 minutes
			p, err := decoder.Decode(sim.Step(0.1))
			if err != nil {
				t.Fatal(err)
			}
			if prev != nil {
				dx, dy := float64(p.PositionCm[0]-prev.PositionCm[0])/100, float64(p.PositionCm[1]-prev.PositionCm[1])/100
				d := dx*dx + dy*dy
				if d > 9 {
					t.Fatalf("vehicle %d jumped %.1f m² at %v", variant, d, p.PositionCm)
				}
				moved += float64(p.SpeedKmh) / 36
				stopped = stopped || (p.SpeedKmh == 0 && moved > 100)
			}
			prev = p
		}
		if moved < 3000 || !stopped || prev.V11.CoolantTempC < 80 {
			t.Fatalf("vehicle %d: moved %.0f m, stopped %v, coolant %.0f", variant, moved, stopped, prev.V11.CoolantTempC)
		}
	}
}
