package decoder_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/oldbear24/motortown-control/internal/agent/decoder"
	"github.com/oldbear24/motortown-control/internal/agent/decoder/fixture"
)

func truck(minor uint8) fixture.Fields {
	return fixture.Fields{
		Minor: minor, TimestampUs: 5_000_000, Frame: 77, VehicleID: -1, ClassHash: 0xCAFEBABE,
		PositionCm: [3]float32{12345.5, -6789.25, 150}, RotationXYZW: [4]float32{0, 0, 0, 1},
		RPM: 1850, MaxRPM: 2600, Gear: 7, ForwardGears: 12, SpeedKmh: 72.5, Throttle: 0.5, Brake: 0.25,
		Steering: -0.125, Handbrake: 1, Flags: decoder.FlagInVehicle, FuelRatio: 0.75,
		Flags2: decoder.Flag2TrailerAttached, FuelType: 2, CoolantTempC: 91.5, EngineDamage: 0.0625,
		FuelAmount: 300, FuelCapacity: 400, OdometerKm: 98765.4321, SpeedLimitKmh: 80, DestinationM: 1500.5,
		GrossKg: 18000, CargoKg: 9000, Money: 9_007_199_254_740_993, Name: "Testovací tahač", Key: "FixtureTruck",
		CombinationKg: 40500.5, TrailersCargoKg: 12000.25, TrailerCount: 2, AccelCmS2: [3]float32{120, -30, 9},
		Autopilot: 1, Turn: 3, Transmission: 2, Mission: 4, Weather: 1, Destination: 2, RaceSource: 1, TorqueNm: 812.25, PowerKw: 240.5,
		BoostBar: 1.25, GearRatio: 3.75, CruiseKmh: 88, LimiterKmh: 90, AutopilotMaxKmh: 110, FuelRateLph: 35.5, EconomyKpl: 2.75,
		EVPower: -0.25, Race: [4]float32{754.625, 102.375, 101.5, 99.25}, Lap: 3, Laps: 5, Position: 2, Racers: 12, Hour: 13.5, AirC: 21.5, Rain: 0.375,
		Wheels: []fixture.Wheel{{Angular: 40.5, SlipRatio: 0.0625, SlipAngle: -1.5, SuspensionM: 0.03125, SuspensionRatio: 0.625, TireC: 78.5, BrakeC: 210.25, LoadN: 41250, Damage: 0.125, ForwardM: 4.75, RightM: -1, Surface: 5, Contact: 1}, {Angular: 39.5, SlipRatio: 0.5, SlipAngle: 0.75, SuspensionM: -0.25, SuspensionRatio: 0.5, TireC: 81.25, BrakeC: 176.5, LoadN: 61000, Damage: 0, ForwardM: -1.5, RightM: 0.875, Surface: 2, Contact: 0}},
	}
}

func TestDecodeKnownValues(t *testing.T) {
	sizes := []int{153, 849, 858}
	for minor := uint8(0); minor <= 2; minor++ {
		data := fixture.Encode(truck(minor))
		if len(data) != sizes[minor] {
			t.Fatalf("v1.%d: length %d, want %d", minor, len(data), sizes[minor])
		}
		p, err := decoder.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if p.TimestampUs != 5_000_000 || p.FrameNumber != 77 || p.VehicleID != -1 || p.ClassHash != 0xCAFEBABE ||
			p.PositionCm != [3]float32{12345.5, -6789.25, 150} || p.RotationXYZW != [4]float32{0, 0, 0, 1} ||
			p.EngineRPM != 1850 || p.EngineMaxRPM != 2600 || p.Gear != 7 || p.MaxForwardGear != 12 ||
			p.SpeedKmh != 72.5 || p.AccelCmS2 != [3]float32{120, -30, 9} || p.Throttle != 0.5 || p.Brake != 0.25 || p.Steering != -0.125 ||
			!p.Handbrake || !p.InVehicle() || p.Paused() || p.FuelRatio != 0.75 {
			t.Fatalf("v1.%d: wrong v1.0 block: %+v", minor, p)
		}
		if (p.V11 != nil) != (minor >= 1) || (p.V12 != nil) != (minor >= 2) {
			t.Fatalf("v1.%d: wrong blocks present", minor)
		}
		if b := p.V11; b != nil {
			want := decoder.BlockV11{Flags2: decoder.Flag2TrailerAttached, FuelType: 2, CoolantTempC: 91.5,
				EngineDamage: 0.0625, FuelAmount: 300, FuelCapacity: 400, OdometerKm: 98765.4321,
				RoadSpeedLimitKmh: 80, DestinationDistanceM: 1500.5, GrossWeightKg: 18000, CargoWeightKg: 9000,
				Money: 9_007_199_254_740_993, VehicleName: "Testovací tahač", VehicleKey: "FixtureTruck",
				AutopilotMode: 1, TurnSignal: 3, TransmissionType: 2, MissionType: 4, Weather: 1, DestinationKind: 2, RaceSource: 1, ReverseGears: 1,
				EngineTorqueNm: 812.25, EnginePowerKw: 240.5, BoostBar: 1.25, GearRatio: 3.75, CruiseTargetKmh: 88, LimiterTargetKmh: 90,
				AutopilotMaxKmh: 110, FuelRateLph: 35.5, FuelEconomyKpl: 2.75, EVPowerRatio: -0.25, RaceElapsedS: 754.625, LapTimeS: 102.375,
				LastLapS: 101.5, BestLapS: 99.25, LapNumber: 3, TotalLaps: 5, RacePosition: 2, NumRacers: 12, SectionIndex: -1,
				TimeOfDayH: 13.5, AirTempC: 21.5, RainStrength: 0.375, WheelCount: 2,
				Wheels: []decoder.Wheel{{AngularRadS: 40.5, SlipRatio: 0.0625, SlipAngleDeg: -1.5, SuspensionM: 0.03125, SuspensionRatio: 0.625, TireTempC: 78.5, BrakeTempC: 210.25, LoadN: 41250, Damage: 0.125, ForwardM: 4.75, RightM: -1, Surface: 5, Contact: true}, {AngularRadS: 39.5, SlipRatio: 0.5, SlipAngleDeg: 0.75, SuspensionM: -0.25, SuspensionRatio: 0.5, TireTempC: 81.25, BrakeTempC: 176.5, LoadN: 61000, Damage: 0, ForwardM: -1.5, RightM: 0.875, Surface: 2, Contact: false}}}
			if !reflect.DeepEqual(*b, want) {
				t.Fatalf("v1.%d: got %+v, want %+v", minor, *b, want)
			}
		}
		if b := p.V12; b != nil && *b != (decoder.BlockV12{CombinationGrossWeightKg: 40500.5, TrailersCargoWeightKg: 12000.25, TrailerCount: 2}) {
			t.Fatalf("wrong v1.2 block: %+v", *b)
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	good := fixture.Encode(truck(2))
	mutate := func(f func([]byte) []byte) []byte { return f(append([]byte(nil), good...)) }
	nan := math.Float32bits(float32(math.NaN()))
	cases := map[string]struct {
		data []byte
		want error
	}{
		"empty":        {nil, decoder.ErrTooShort},
		"short header": {good[:7], decoder.ErrTooShort},
		"header only":  {good[:8], decoder.ErrLength},
		"truncated":    {good[:len(good)-1], decoder.ErrLength},
		"trailing":     {append(append([]byte(nil), good...), 0), decoder.ErrLength},
		"oversized":    {make([]byte, decoder.MaxDatagram+1), decoder.ErrTooLong},
		"magic":        {mutate(func(b []byte) []byte { b[0] = 'X'; return b }), decoder.ErrMagic},
		"forza":        {make([]byte, 311), decoder.ErrForza},
		"major 2":      {mutate(func(b []byte) []byte { b[4] = 2; return b }), decoder.ErrMajor},
		"payload lie":  {mutate(func(b []byte) []byte { b[6] = 10; b[7] = 0; return b[:18] }), decoder.ErrLength},
		"NaN speed": {mutate(func(b []byte) []byte {
			b[124], b[125], b[126], b[127] = byte(nan), byte(nan>>8), byte(nan>>16), byte(nan>>24)
			return b
		}), decoder.ErrNonFinite},
	}
	for name, c := range cases {
		if _, err := decoder.Decode(c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
	bad := truck(2)
	bad.SpeedKmh = -5
	if _, err := decoder.Decode(fixture.Encode(bad)); !errors.Is(err, decoder.ErrImplausible) {
		t.Errorf("negative speed: %v", err)
	}
}

// A newer minor version appends fields; known fields must still be read.
func TestDecodeFutureMinor(t *testing.T) {
	data := append(fixture.Encode(truck(2)), 1, 2, 3, 4)
	data[5] = 9
	size := len(data) - decoder.HeaderSize
	data[6], data[7] = byte(size), byte(size>>8)
	p, err := decoder.Decode(data)
	if err != nil || p.Version() != "1.9" || p.V12 == nil || p.V12.TrailerCount != 2 {
		t.Fatalf("got %+v, %v", p, err)
	}
}

func FuzzDecode(f *testing.F) {
	for minor := uint8(0); minor <= 2; minor++ {
		f.Add(fixture.Encode(truck(minor)))
	}
	f.Add([]byte("MTTM"))
	f.Add(make([]byte, 311))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := decoder.Decode(data)
		if (p == nil) == (err == nil) {
			t.Fatal("exactly one of packet and error must be set")
		}
		if p != nil && (math.IsNaN(float64(p.SpeedKmh)) || p.SpeedKmh < 0) {
			t.Fatal("invalid speed passed validation")
		}
	})
}

// TestRecording checks a private recording of a real drive, made by "agent capture". Such
// files contain positions and are never committed. Set MOTORTOWN_CAPTURE to use one, and
// MOTORTOWN_DECODED to also write the decoded values for a comparison with another decoder.
func TestRecording(t *testing.T) {
	path := os.Getenv("MOTORTOWN_CAPTURE")
	if path == "" {
		t.Skip("set MOTORTOWN_CAPTURE to a recording of a real drive")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out *json.Encoder
	if name := os.Getenv("MOTORTOWN_DECODED"); name != "" {
		f, err := os.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		out = json.NewEncoder(f)
	}
	var first, prev *decoder.Packet
	n, driven, reported := 0, 0.0, 0.0
	for line := range strings.Lines(string(raw)) {
		var row struct{ Hex string }
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		data, err := hex.DecodeString(row.Hex)
		if err != nil {
			t.Fatal(err)
		}
		p, err := decoder.Decode(data)
		if err != nil {
			t.Fatalf("packet %d: %v", n, err)
		}
		if out != nil {
			if err := out.Encode(p); err != nil {
				t.Fatal(err)
			}
		}
		if prev == nil {
			first = p
		} else if p.VehicleID == prev.VehicleID {
			dx, dy, dz := float64(p.PositionCm[0]-prev.PositionCm[0]), float64(p.PositionCm[1]-prev.PositionCm[1]), float64(p.PositionCm[2]-prev.PositionCm[2])
			driven += math.Sqrt(dx*dx+dy*dy+dz*dz) / 100
			reported += float64(p.SpeedKmh+prev.SpeedKmh) / 7.2 * float64(p.TimestampUs-prev.TimestampUs) / 1e6
		}
		prev = p
		n++
	}
	t.Logf("%d packets, position %.0f m, speed %.0f m", n, driven, reported)
	if first.V11 != nil && first.VehicleID == prev.VehicleID {
		odometer := (prev.V11.OdometerKm - first.V11.OdometerKm) * 1000
		if t.Logf("odometer %.0f m", odometer); math.Abs(odometer-reported) > 0.03*reported+5 {
			t.Error("the odometer contradicts the speed")
		}
	}
	if math.Abs(driven-reported) > 0.03*reported+5 {
		t.Error("the positions contradict the speed: a unit or offset is wrong")
	}
}

// TestOfficialSamples compares the decoder with the samples installed with the game.
// They are not redistributable, so the test is skipped when the game is not present.
// Set MOTORTOWN_DOCS to the Documentation/Telemetry directory to override the lookup.
func TestOfficialSamples(t *testing.T) {
	dir := os.Getenv("MOTORTOWN_DOCS")
	for _, candidate := range []string{
		`D:\SteamLibrary\steamapps\common\Motor Town\Documentation\Telemetry`,
		`C:\Program Files (x86)\Steam\steamapps\common\Motor Town\Documentation\Telemetry`,
	} {
		if _, err := os.Stat(candidate); dir == "" && err == nil {
			dir = candidate
		}
	}
	if dir == "" {
		t.Skip("Motor Town is not installed; official samples unavailable")
	}
	for _, name := range []string{"NativeV1", "NativeV11", "NativeV12"} {
		rawHex, err := os.ReadFile(filepath.Join(dir, "Examples", name+"Sample.hex"))
		if err != nil {
			t.Fatal(err)
		}
		data, err := hex.DecodeString(strings.Join(strings.Fields(string(rawHex)), ""))
		if err != nil {
			t.Fatal(err)
		}
		rawWant, err := os.ReadFile(filepath.Join(dir, "Examples", name+"Expected.json"))
		if err != nil {
			t.Fatal(err)
		}
		var want map[string]any
		if err := json.Unmarshal(rawWant, &want); err != nil {
			t.Fatal(err)
		}
		p, err := decoder.Decode(data)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		num := func(key string, got float64) {
			t.Helper()
			if w, ok := want[key].(float64); !ok || math.Abs(w-got) > 1e-6 {
				t.Errorf("%s %s: got %v, want %v", name, key, got, want[key])
			}
		}
		if p.Version() != want["protocol"] {
			t.Errorf("%s: version %s, want %v", name, p.Version(), want["protocol"])
		}
		for i, w := range want["position_cm"].([]any) {
			if float64(p.PositionCm[i]) != w.(float64) {
				t.Errorf("%s position %d: got %v, want %v", name, i, p.PositionCm[i], w)
			}
		}
		for i, w := range want["rotation_xyzw"].([]any) {
			if float64(p.RotationXYZW[i]) != w.(float64) {
				t.Errorf("%s rotation %d: got %v, want %v", name, i, p.RotationXYZW[i], w)
			}
		}
		num("frame_number", float64(p.FrameNumber))
		num("vehicle_class_hash", float64(p.ClassHash))
		num("engine_rpm", float64(p.EngineRPM))
		num("engine_max_rpm", float64(p.EngineMaxRPM))
		num("current_gear", float64(p.Gear))
		num("max_forward_gear", float64(p.MaxForwardGear))
		num("speed_kmh", float64(p.SpeedKmh))
		num("throttle", float64(p.Throttle))
		num("brake", float64(p.Brake))
		num("steering", float64(p.Steering))
		num("flags", float64(p.Flags))
		num("fuel_ratio", float64(p.FuelRatio))
		if b := p.V11; b != nil {
			num("flags2", float64(b.Flags2))
			num("fuel_type", float64(b.FuelType))
			num("coolant_temp_c", float64(b.CoolantTempC))
			num("engine_damage", float64(b.EngineDamage))
			num("fuel_amount", float64(b.FuelAmount))
			num("fuel_capacity", float64(b.FuelCapacity))
			num("odometer_km", b.OdometerKm)
			num("road_speed_limit_kmh", float64(b.RoadSpeedLimitKmh))
			num("destination_distance_m", float64(b.DestinationDistanceM))
			num("gross_weight_kg", float64(b.GrossWeightKg))
			num("cargo_weight_kg", float64(b.CargoWeightKg))
			for key, got := range map[string]float64{"autopilot_mode": float64(b.AutopilotMode), "turn_signal": float64(b.TurnSignal),
				"transmission_type": float64(b.TransmissionType), "mission_type": float64(b.MissionType), "weather": float64(b.Weather),
				"destination_kind": float64(b.DestinationKind), "race_source": float64(b.RaceSource), "num_reverse_gears": float64(b.ReverseGears),
				"engine_torque_nm": float64(b.EngineTorqueNm), "engine_power_kw": float64(b.EnginePowerKw), "boost_bar": float64(b.BoostBar),
				"current_gear_ratio": float64(b.GearRatio), "cruise_target_kmh": float64(b.CruiseTargetKmh), "speed_limiter_target_kmh": float64(b.LimiterTargetKmh),
				"autopilot_max_speed_kmh": float64(b.AutopilotMaxKmh), "fuel_rate_lph": float64(b.FuelRateLph), "fuel_economy_kpl": float64(b.FuelEconomyKpl),
				"ev_power_ratio": float64(b.EVPowerRatio), "race_elapsed_s": float64(b.RaceElapsedS), "lap_time_s": float64(b.LapTimeS),
				"last_lap_s": float64(b.LastLapS), "best_lap_s": float64(b.BestLapS), "lap_number": float64(b.LapNumber), "total_laps": float64(b.TotalLaps),
				"race_position": float64(b.RacePosition), "num_racers": float64(b.NumRacers), "section_index": float64(b.SectionIndex),
				"section_count": float64(b.SectionCount), "time_of_day_h": float64(b.TimeOfDayH), "air_temp_c": float64(b.AirTempC),
				"rain_strength": float64(b.RainStrength), "wheel_count": float64(b.WheelCount), "clutch": float64(p.Clutch)} {
				num(key, got)
			}
			for i, x := range want["wheels"].([]any) {
				x, w := x.(map[string]any), b.Wheels[i]
				contact := 0.0
				if w.Contact {
					contact = 1
				}
				for key, got := range map[string]float64{"angular_velocity_rad_s": float64(w.AngularRadS), "slip_ratio": float64(w.SlipRatio), "slip_angle_deg": float64(w.SlipAngleDeg),
					"suspension_travel_m": float64(w.SuspensionM), "suspension_ratio": float64(w.SuspensionRatio), "tire_temp_c": float64(w.TireTempC), "brake_temp_c": float64(w.BrakeTempC),
					"vertical_load_n": float64(w.LoadN), "tire_damage": float64(w.Damage), "local_forward_m": float64(w.ForwardM), "local_right_m": float64(w.RightM), "surface": float64(w.Surface), "contact": contact} {
					if x[key] != got {
						t.Errorf("%s wheel %d %s: got %v, want %v", name, i, key, got, x[key])
					}
				}
			}
			if b.VehicleName != want["vehicle_name_en"] || b.VehicleKey != want["vehicle_key"] {
				t.Errorf("%s: vehicle %q %q", name, b.VehicleName, b.VehicleKey)
			}
			if money, _ := json.Marshal(b.Money); string(money) != want["money"] {
				t.Errorf("%s money: got %s, want %v", name, money, want["money"])
			}
		}
		if b := p.V12; b != nil {
			num("combination_gross_weight_kg", float64(b.CombinationGrossWeightKg))
			num("trailers_cargo_weight_kg", float64(b.TrailersCargoWeightKg))
			num("trailer_count", float64(b.TrailerCount))
		}
	}
}
