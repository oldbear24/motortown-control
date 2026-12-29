// Package fixture builds synthetic native telemetry datagrams for tests and the
// simulator. It writes fields one after another, while the decoder reads absolute
// offsets, so a layout mistake in either one makes the round-trip tests fail.
package fixture

import (
	"encoding/binary"
	"math"
)

// Fields are the values to serialize. Unlisted wire fields are written as zero.
type Fields struct {
	Minor        uint8 // 0, 1 or 2
	TimestampUs  int64
	Frame        uint32
	VehicleID    int64
	ClassHash    uint32
	PositionCm   [3]float32
	RotationXYZW [4]float32
	VelocityCmS  [3]float32
	RPM, MaxRPM  float32
	Gear         int32
	ForwardGears int32
	SpeedKmh     float32
	Throttle     float32
	Brake        float32
	Clutch       float32
	Steering     float32
	Handbrake    uint8
	Flags        uint32
	FuelRatio    float32

	Flags2        uint32
	FuelType      uint8
	CoolantTempC  float32
	EngineDamage  float32
	FuelAmount    float32
	FuelCapacity  float32
	OdometerKm    float64
	SpeedLimitKmh float32
	DestinationM  float32
	GrossKg       float32
	CargoKg       float32
	Money         int64
	Name, Key     string

	Autopilot, Turn, Transmission, Mission, Weather, Destination, RaceSource uint8
	TorqueNm, PowerKw, BoostBar, GearRatio                                   float32
	CruiseKmh, LimiterKmh, AutopilotMaxKmh                                   float32
	FuelRateLph, EconomyKpl, EVPower                                         float32
	Race                                                                     [4]float32 // elapsed, lap, last, best
	Lap, Laps                                                                uint16
	Position, Racers                                                         uint8
	Hour, AirC, Rain                                                         float32
	Wheels                                                                   []Wheel
	AccelCmS2, AngularRadS                                                   [3]float32
	ReverseGears                                                             uint8
	Passed, Checkpoints                                                      int16 // checkpoints of a race

	CombinationKg   float32
	TrailersCargoKg float32
	TrailerCount    uint8
}

// Wheel is one wheel record in wire order.
type Wheel struct {
	Angular, SlipRatio, SlipAngle, SuspensionM, SuspensionRatio, TireC, BrakeC, LoadN, Damage, ForwardM, RightM float32
	Surface, Contact                                                                                            uint8
}

type writer struct{ b []byte }

func (w *writer) u8(v ...uint8) { w.b = append(w.b, v...) }
func (w *writer) u16(v uint16)  { w.b = binary.LittleEndian.AppendUint16(w.b, v) }
func (w *writer) u32(v uint32)  { w.b = binary.LittleEndian.AppendUint32(w.b, v) }
func (w *writer) u64(v uint64)  { w.b = binary.LittleEndian.AppendUint64(w.b, v) }
func (w *writer) f(vs ...float32) {
	for _, v := range vs {
		w.u32(math.Float32bits(v))
	}
}
func (w *writer) zero(n int) { w.b = append(w.b, make([]byte, n)...) }
func (w *writer) text(s string, n int) {
	raw := make([]byte, n)
	copy(raw, s)
	w.b = append(w.b, raw...)
}

// Encode serializes f as a native datagram of version 1.<Minor>.
func Encode(f Fields) []byte {
	w := &writer{}
	w.b = append(w.b, "MTTM"...)
	w.u8(1, f.Minor)
	w.u16([]uint16{145, 841, 850}[min(int(f.Minor), 2)])

	// v1.0
	w.u64(uint64(f.TimestampUs))
	w.u32(f.Frame)
	w.u64(uint64(f.VehicleID))
	w.u32(f.ClassHash)
	w.f(f.PositionCm[:]...)
	w.f(f.RotationXYZW[:]...)
	w.f(f.VelocityCmS[:]...) // world
	w.f(f.VelocityCmS[:]...) // local
	w.f(f.AngularRadS[:]...)
	w.f(f.AccelCmS2[:]...) // acceleration
	w.f(f.RPM, f.MaxRPM)
	w.u32(uint32(f.Gear))
	w.u32(uint32(f.ForwardGears))
	w.f(f.SpeedKmh, f.Throttle, f.Brake, f.Clutch, f.Steering)
	w.u8(f.Handbrake)
	w.u32(f.Flags)
	w.f(f.FuelRatio)
	if f.Minor == 0 {
		return w.b
	}

	// v1.1
	w.u32(f.Flags2)
	w.u8(f.Autopilot, f.Turn, f.Transmission, f.FuelType, f.Mission, f.Weather, f.Destination, f.RaceSource, max(1, f.ReverseGears))
	w.f(f.CoolantTempC, f.TorqueNm, f.PowerKw, f.BoostBar, f.EngineDamage, f.GearRatio)
	w.f(f.CruiseKmh, f.LimiterKmh, f.AutopilotMaxKmh)
	w.f(f.FuelAmount, f.FuelCapacity, f.FuelRateLph, f.EconomyKpl, f.EVPower)
	w.u64(math.Float64bits(f.OdometerKm))
	w.f(f.SpeedLimitKmh, f.DestinationM, f.GrossKg, f.CargoKg)
	w.f(f.Race[:]...)
	w.u16(f.Lap)
	w.u16(f.Laps)
	w.u8(f.Position, f.Racers)
	w.u16(uint16(f.Passed - 1)) // the index of the last one, -1 for none
	w.u16(uint16(f.Checkpoints))
	w.f(f.Hour, f.AirC, f.Rain)
	w.u64(uint64(f.Money))
	w.u8(uint8(len(f.Wheels)))
	used := min(len(f.Wheels), 10)
	for _, x := range f.Wheels[:used] {
		w.f(x.Angular, x.SlipRatio, x.SlipAngle, x.SuspensionM, x.SuspensionRatio, x.TireC, x.BrakeC, x.LoadN, x.Damage, x.ForwardM, x.RightM)
		w.u8(x.Surface, x.Contact)
	}
	w.zero((10 - used) * 46)
	w.text(f.Name, 64)
	w.text(f.Key, 32)
	if f.Minor == 1 {
		return w.b
	}

	// v1.2
	w.f(f.CombinationKg, f.TrailersCargoKg)
	w.u8(f.TrailerCount)
	return w.b
}
