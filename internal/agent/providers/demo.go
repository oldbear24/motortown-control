package providers

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/oldbear24/motortown-control/data/demo"
	"github.com/oldbear24/motortown-control/internal/agent/decoder/fixture"
)

// Simulator drives a fictional vehicle through the demo world. Its packets use the real
// binary format, so the demo exercises the same decoder as the game.
type Simulator struct {
	path     [][2]float64 // closed polyline in metres
	along    []float64    // distance from the start for each point
	stops    []float64    // where the vehicle halts
	pos      float64
	speed    float64 // m/s
	wait     float64
	fuel     float64
	odometer float64
	clock    int64
	frame    uint32
	coolant  float64
	tires    float64
	brakes   float64
	driven   float64 // metres since the start, which wear the tyres down
	next     int
	variant  int
}

const (
	demoTank   = 320.0 // litres
	demoMaxRPM = 2600
)

// NewSimulator creates a vehicle on one of the demo loops.
func NewSimulator(variant int) (*Simulator, error) {
	var g struct {
		Nodes []struct {
			ID   string
			X, Y float64
		}
	}
	if err := json.Unmarshal(demo.Roads, &g); err != nil {
		return nil, err
	}
	at := map[string][2]float64{}
	for _, n := range g.Nodes {
		at[n.ID] = [2]float64{n.X, n.Y}
	}
	variant = ((variant % len(demo.Loops)) + len(demo.Loops)) % len(demo.Loops)
	loop := demo.Loops[variant]
	s := &Simulator{variant: variant, fuel: 210 - 40*float64(variant), odometer: 48_210.5 + 1000*float64(variant), coolant: 35, tires: 22, brakes: 25, clock: 1_000_000}
	for i, name := range loop {
		if i > 0 {
			// Intermediate nodes are named after their road, in the direction it was drawn.
			for k := 1; ; k++ {
				p, ok := at[loop[i-1]+"-"+name+"-"+string(rune('0'+k))]
				if !ok {
					break
				}
				s.add(p)
			}
			if _, forward := at[loop[i-1]+"-"+name+"-1"]; !forward {
				for k := 9; k > 0; k-- {
					if p, ok := at[name+"-"+loop[i-1]+"-"+string(rune('0'+k))]; ok {
						s.add(p)
					}
				}
			}
		}
		s.add(at[name])
		s.stops = append(s.stops, s.along[len(s.along)-1])
	}
	s.stops = s.stops[1:]
	return s, nil
}

func (s *Simulator) add(p [2]float64) {
	d := 0.0
	if n := len(s.path); n > 0 {
		d = s.along[n-1] + math.Hypot(p[0]-s.path[n-1][0], p[1]-s.path[n-1][1])
	}
	s.path, s.along = append(s.path, p), append(s.along, d)
}

// Step advances the simulation by dt seconds and returns the packet of that moment.
func (s *Simulator) Step(dt float64) []byte {
	total := s.along[len(s.along)-1]
	cruise := []float64{13.5, 18, 23}[s.variant]
	target := cruise
	ahead := s.stops[s.next] - s.pos
	if brake := math.Sqrt(2 * 1.6 * math.Max(ahead, 0)); brake < target { // brake for the stop
		target = brake
	}
	throttle, brakeInput := 0.0, 0.0
	switch {
	case s.wait > 0:
		s.wait -= dt
		s.speed = 0
	case s.speed < target:
		s.speed = math.Min(target, s.speed+1.4*dt)
		throttle = 0.3 + 0.6*(target-s.speed)/cruise
	default:
		if s.speed-target > 0.2 {
			brakeInput = 0.4
		}
		s.speed = math.Max(target, s.speed-2.5*dt)
		throttle = 0.25
	}
	if s.wait <= 0 && ahead < 0.6 {
		s.wait, s.speed = 8, 0
		s.next++
		if s.next == len(s.stops) {
			s.next, s.pos = 0, 0
		}
	}
	s.speed = math.Max(s.speed, 0)
	if s.wait <= 0 && s.speed < 0.3 {
		s.speed = 0.3 // leave the braking curve's asymptote
	}
	move := s.speed * dt
	s.pos = math.Mod(s.pos+move, total)
	s.odometer += move / 1000
	s.driven += move
	s.fuel -= (0.0008 + 0.0022*throttle) * dt
	if s.fuel < 20 {
		s.fuel = demoTank * 0.9 // a refuel, which must not count as consumption
	}
	warm := 88 + 6*throttle
	s.coolant += (warm - s.coolant) * math.Min(1, dt/90)
	s.clock += int64(dt * 1e6)
	s.frame++

	x, y, yaw := s.locate()
	kmh := s.speed * 3.6
	gear := int32(0)
	rpm := 650.0
	if s.speed > 0 {
		gear = int32(1 + math.Min(11, math.Floor(kmh/8)))
		rpm = 950 + math.Mod(kmh, 8)/8*900
	}
	names := []string{"DEMO City Bus", "DEMO Tipper", "DEMO Semi Truck"}
	cargo, trailers, trailerCargo := 0.0, uint8(0), 0.0
	switch s.variant {
	case 1:
		cargo = 9200
	case 2:
		trailers, trailerCargo = 1, 14500
	}
	const own = 11800
	trailer := 0.0
	if trailers > 0 {
		trailer = 6200 + trailerCargo
	}
	f := fixture.Fields{
		Minor: 2, TimestampUs: s.clock, Frame: s.frame, VehicleID: int64(9001 + s.variant), ClassHash: uint32(0xDE300000 + s.variant),
		PositionCm: [3]float32{float32(x * 100), float32(y * 100), 1200}, RotationXYZW: [4]float32{0, 0, float32(math.Sin(yaw / 2)), float32(math.Cos(yaw / 2))},
		RPM: float32(rpm), MaxRPM: demoMaxRPM, Gear: gear, ForwardGears: 12, SpeedKmh: float32(kmh),
		Throttle: float32(throttle), Brake: float32(brakeInput), Flags: 2, FuelRatio: float32(s.fuel / demoTank),
		FuelType: 2, CoolantTempC: float32(s.coolant), FuelAmount: float32(s.fuel), FuelCapacity: demoTank, OdometerKm: s.odometer,
		SpeedLimitKmh: []float32{50, 70, 90}[s.variant], DestinationM: float32(math.Max(0, s.stops[s.next]-s.pos)),
		GrossKg: float32(own + cargo), CargoKg: float32(cargo), Name: names[s.variant], Key: strings.ReplaceAll(names[s.variant], " ", "_"),
		TorqueNm: float32(900 * throttle), PowerKw: float32(900 * throttle * rpm / 9549), BoostBar: float32(1.6 * throttle), GearRatio: float32(12 / math.Max(1, float64(gear))),
		FuelRateLph: float32((0.0008 + 0.0022*throttle) * 3600), Weather: 0, Hour: float32(math.Mod(9+s.odometer/40, 24)), AirC: 18, Mission: 3, Destination: []uint8{5, 2, 2}[s.variant],
		Flags2: 1 << 3, Wheels: s.wheels(brakeInput, own, cargo+0.3*trailer), // a part of the trailer rests on the truck
		CombinationKg: float32(own + cargo + trailer), TrailersCargoKg: float32(trailerCargo), TrailerCount: trailers,
	}
	return fixture.Encode(f)
}

// wheels warm up with speed; the brakes with braking. The load rests on the rear axles.
func (s *Simulator) wheels(brake, own, load float64) []fixture.Wheel {
	s.tires += (30 + 2.2*s.speed - s.tires) * 0.0005
	s.brakes += (25+900*brake*math.Min(1, s.speed/10))*0.002 - s.brakes*0.002
	sway := 0.03 * math.Sin(float64(s.clock)/3e6) * math.Min(1, s.speed/10)
	places := [][]float32{{5.2, 0}, {3.1, -1.2, -2.5}, {3.4, -0.6, -1.9}}[s.variant]
	var out []fixture.Wheel
	for i, forward := range places {
		kg := 0.4 * own
		if i > 0 {
			kg = (0.6*own + load) / float64(len(places)-1)
		}
		for _, right := range []float32{-1, 1} {
			out = append(out, fixture.Wheel{TireC: float32(s.tires) + 3*float32(i) + right, BrakeC: float32(s.brakes) + 6*float32(i), LoadN: float32(kg / 2 * (1 + sway*float64(right)) * 9.80665),
				Damage: 0.02*float32(i+1) + float32(math.Min(0.8, s.driven*4e-6*float64(i+1))), ForwardM: forward, RightM: right, Surface: 5, Contact: 1})
		}
	}
	return out
}

func (s *Simulator) locate() (x, y, yaw float64) {
	i := 1
	for i < len(s.along)-1 && s.along[i] < s.pos {
		i++
	}
	a, b := s.path[i-1], s.path[i]
	length := s.along[i] - s.along[i-1]
	t := 0.0
	if length > 0 {
		t = math.Min(1, math.Max(0, (s.pos-s.along[i-1])/length))
	}
	return a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, math.Atan2(b[1]-a[1], b[0]-a[0])
}
