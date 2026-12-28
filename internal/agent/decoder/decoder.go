// Package decoder reads Motor Town's native UDP telemetry datagrams.
//
// The layout is implemented from the protocol document installed with the game
// (Documentation/Telemetry/MotorTownTelemetryProtocol.md, revision 3, protocol 1.2).
// See docs/telemetry-protocol.md for the evidence level of each field.
package decoder

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"unicode/utf8"
)

// Datagram framing.
const (
	HeaderSize   = 8
	PayloadV10   = 145
	PayloadV11   = 841
	PayloadV12   = 850
	MaxDatagram  = 4096 // far above any known version, far below the UDP maximum
	forzaDashLen = 311
)

// Decoding errors. They are sentinel values so that diagnostics can count them.
var (
	ErrTooShort    = errors.New("datagram is shorter than a header")
	ErrTooLong     = errors.New("datagram exceeds the supported size")
	ErrForza       = errors.New("Forza-compatible packet: select the \"Motor Town v1\" format in the game")
	ErrMagic       = errors.New("not a Motor Town telemetry packet")
	ErrMajor       = errors.New("unsupported protocol major version")
	ErrLength      = errors.New("datagram length does not match its payload size")
	ErrNonFinite   = errors.New("packet contains a non-finite number")
	ErrImplausible = errors.New("packet contains an implausible value")
)

// Flags of the v1.0 block.
const (
	FlagPaused    = 1 << 0
	FlagInVehicle = 1 << 1
)

// Flags2 bits of the v1.1 block.
const (
	Flag2AIDriving       = 1 << 1
	Flag2Overheated      = 1 << 2
	Flag2TrailerAttached = 1 << 13
)

// Fuel types of the v1.1 block.
const (
	FuelNone     = 0
	FuelElectric = 3
	FuelUnknown  = 255
)

// Packet is one decoded datagram in the game's own units.
type Packet struct {
	Major, Minor uint8

	TimestampUs    int64 // platform clock, not UTC
	FrameNumber    uint32
	VehicleID      int64 // not unique
	ClassHash      uint32
	PositionCm     [3]float32
	RotationXYZW   [4]float32
	EngineRPM      float32
	EngineMaxRPM   float32
	Gear           int32
	SpeedKmh       float32
	Throttle       float32
	Brake          float32
	Steering       float32
	Handbrake      bool
	Flags          uint32
	FuelRatio      float32
	MaxForwardGear int32

	V11 *BlockV11 // nil when the packet does not carry the block
	V12 *BlockV12
}

// BlockV11 holds the v1.1 fields this project uses.
type BlockV11 struct {
	Flags2               uint32
	FuelType             uint8
	CoolantTempC         float32
	EngineDamage         float32
	FuelAmount           float32 // litres, or kWh for electric vehicles
	FuelCapacity         float32
	OdometerKm           float64
	RoadSpeedLimitKmh    float32 // 0 = none
	DestinationDistanceM float32 // -1 = none
	GrossWeightKg        float32
	CargoWeightKg        float32
	Money                int64
	VehicleName          string
	VehicleKey           string
}

// BlockV12 holds the connected-trailer fields.
type BlockV12 struct {
	CombinationGrossWeightKg float32
	TrailersCargoWeightKg    float32
	TrailerCount             uint8
}

// Version returns the protocol version as text.
func (p *Packet) Version() string { return fmt.Sprintf("%d.%d", p.Major, p.Minor) }

// Paused reports whether the game world is paused.
func (p *Packet) Paused() bool { return p.Flags&FlagPaused != 0 }

// InVehicle reports whether a driven vehicle is present.
func (p *Packet) InVehicle() bool { return p.Flags&FlagInVehicle != 0 }

// reader reads little-endian values at absolute datagram offsets. Callers must have
// checked the block length first. It remembers whether any float was not finite.
type reader struct {
	b   []byte
	bad bool
}

func (r *reader) u32(o int) uint32 { return binary.LittleEndian.Uint32(r.b[o:]) }
func (r *reader) i32(o int) int32  { return int32(r.u32(o)) }
func (r *reader) i64(o int) int64  { return int64(binary.LittleEndian.Uint64(r.b[o:])) }
func (r *reader) f32(o int) float32 {
	v := math.Float32frombits(r.u32(o))
	if f := float64(v); math.IsNaN(f) || math.IsInf(f, 0) {
		r.bad = true
	}
	return v
}
func (r *reader) f64(o int) float64 {
	v := math.Float64frombits(binary.LittleEndian.Uint64(r.b[o:]))
	if math.IsNaN(v) || math.IsInf(v, 0) {
		r.bad = true
	}
	return v
}
func (r *reader) text(o, n int) string {
	raw := r.b[o : o+n]
	if i := bytes.IndexByte(raw, 0); i >= 0 {
		raw = raw[:i]
	}
	if !utf8.Valid(raw) {
		return string(bytes.ToValidUTF8(raw, []byte("\uFFFD")))
	}
	return string(raw)
}

// Decode validates and decodes one datagram. It never keeps a reference to data.
func Decode(data []byte) (*Packet, error) {
	if len(data) < HeaderSize {
		return nil, ErrTooShort
	}
	if len(data) > MaxDatagram {
		return nil, ErrTooLong
	}
	if string(data[:4]) != "MTTM" {
		if len(data) == forzaDashLen {
			return nil, ErrForza
		}
		return nil, ErrMagic
	}
	if data[4] != 1 {
		return nil, fmt.Errorf("%w: %d", ErrMajor, data[4])
	}
	payload := int(binary.LittleEndian.Uint16(data[6:]))
	if payload < PayloadV10 || len(data) != HeaderSize+payload {
		return nil, ErrLength
	}

	r := &reader{b: data}
	p := &Packet{
		Major: data[4], Minor: data[5],
		TimestampUs: r.i64(8), FrameNumber: r.u32(16), VehicleID: r.i64(20), ClassHash: r.u32(28),
		EngineRPM: r.f32(108), EngineMaxRPM: r.f32(112), Gear: r.i32(116), MaxForwardGear: r.i32(120),
		SpeedKmh: r.f32(124), Throttle: r.f32(128), Brake: r.f32(132), Steering: r.f32(140),
		Handbrake: data[144] != 0, Flags: r.u32(145), FuelRatio: r.f32(149),
	}
	for i := range p.PositionCm {
		p.PositionCm[i] = r.f32(32 + 4*i)
	}
	for i := range p.RotationXYZW {
		p.RotationXYZW[i] = r.f32(44 + 4*i)
	}
	// Fields that are validated although they are not used: velocities, angular
	// velocity, acceleration (60..107) and clutch (136).
	for o := 60; o < 108; o += 4 {
		r.f32(o)
	}
	r.f32(136)

	if payload >= PayloadV11 {
		p.V11 = &BlockV11{
			Flags2: r.u32(153), FuelType: data[160], CoolantTempC: r.f32(166), EngineDamage: r.f32(182),
			FuelAmount: r.f32(202), FuelCapacity: r.f32(206), OdometerKm: r.f64(222),
			RoadSpeedLimitKmh: r.f32(230), DestinationDistanceM: r.f32(234),
			GrossWeightKg: r.f32(238), CargoWeightKg: r.f32(242), Money: r.i64(284),
			VehicleName: r.text(753, 64), VehicleKey: r.text(817, 32),
		}
	}
	if payload >= PayloadV12 {
		p.V12 = &BlockV12{
			CombinationGrossWeightKg: r.f32(849), TrailersCargoWeightKg: r.f32(853), TrailerCount: data[857],
		}
	}
	if r.bad {
		return nil, ErrNonFinite
	}
	if err := p.plausible(); err != nil {
		return nil, err
	}
	return p, nil
}

// plausible applies wide limits. They catch corrupted packets, not unusual driving.
func (p *Packet) plausible() error {
	for _, v := range p.PositionCm {
		if v < -1e9 || v > 1e9 {
			return fmt.Errorf("%w: position", ErrImplausible)
		}
	}
	if p.SpeedKmh < 0 || p.SpeedKmh > 2000 {
		return fmt.Errorf("%w: speed", ErrImplausible)
	}
	if p.Gear < -32 || p.Gear > 64 {
		return fmt.Errorf("%w: gear", ErrImplausible)
	}
	if p.FuelRatio < -0.01 || p.FuelRatio > 1.01 {
		return fmt.Errorf("%w: fuel ratio", ErrImplausible)
	}
	if b := p.V11; b != nil && (b.FuelAmount < 0 || b.OdometerKm < 0 || b.GrossWeightKg < 0 || b.CargoWeightKg < 0) {
		return fmt.Errorf("%w: negative quantity", ErrImplausible)
	}
	if b := p.V12; b != nil && (b.CombinationGrossWeightKg < 0 || b.TrailersCargoWeightKg < 0) {
		return fmt.Errorf("%w: negative trailer weight", ErrImplausible)
	}
	return nil
}
