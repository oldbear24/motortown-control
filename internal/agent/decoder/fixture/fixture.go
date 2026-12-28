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

	CombinationKg   float32
	TrailersCargoKg float32
	TrailerCount    uint8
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
	w.f(0, 0, 0)             // angular velocity
	w.f(0, 0, 0)             // acceleration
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
	w.u8(0, 0, 0, f.FuelType, 0, 0, 0, 0, 1) // modes ... reverse gear count
	w.f(f.CoolantTempC, 0, 0, 0, f.EngineDamage, 0)
	w.f(0, 0, 0) // cruise, limiter, autopilot cap
	w.f(f.FuelAmount, f.FuelCapacity, 0, 0, 0)
	w.u64(math.Float64bits(f.OdometerKm))
	w.f(f.SpeedLimitKmh, f.DestinationM, f.GrossKg, f.CargoKg)
	w.f(0, 0, 0, 0)       // race times
	w.u16(0)              // lap
	w.u16(0)              // laps
	w.u8(0, 0)            // position, racers
	w.u16(math.MaxUint16) // section index -1
	w.u16(0)              // sections
	w.f(12, 20, 0)        // time of day, air temperature, rain
	w.u64(uint64(f.Money))
	w.u8(0)     // wheels
	w.zero(460) // wheel slots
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
