package providers

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/oldbear24/motortown-control/internal/agent/decoder/fixture"
	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

var golden = filepath.Join("..", "..", "..", "web", "src", "testdata", "samples.json")

// complete returns synthetic samples that use every value at least once.
func complete(t *testing.T) []protocol.Sample {
	truck := base()
	truck.RotationXYZW, truck.VelocityCmS, truck.AngularRadS = [4]float32{0.02, -0.03, 0.38, 0.924}, [3]float32{1400, 20, -10}, [3]float32{0.01, 0.02, 0.2}
	truck.AccelCmS2 = [3]float32{120, 60, 30}
	truck.Throttle, truck.Brake, truck.Clutch, truck.Steering, truck.Handbrake = 0.7, 0.1, 0.2, -0.3, 1
	truck.Flags, truck.Flags2 = 1<<7-1, 1<<19-1
	truck.ForwardGears, truck.ReverseGears, truck.GearRatio, truck.EngineDamage, truck.SpeedLimitKmh, truck.DestinationM = 12, 2, 2.47, 0.04, 60, 5200
	truck.Autopilot, truck.AutopilotMaxKmh, truck.CruiseKmh, truck.LimiterKmh = 2, 85, 80, 90
	truck.Turn, truck.Transmission, truck.Mission, truck.Weather, truck.Destination = 1, 1, 3, 1, 2
	truck.TorqueNm, truck.PowerKw, truck.BoostBar, truck.FuelRateLph, truck.EconomyKpl, truck.Hour, truck.AirC, truck.Rain = 800, 125, 1.2, 40, 1.8, 13.5, 21, 0.6
	truck.RaceSource, truck.Race, truck.Lap, truck.Laps, truck.Position, truck.Racers, truck.Passed, truck.Checkpoints = 1, [4]float32{125, 40, 42.5, 41.25}, 2, 5, 3, 8, 4, 12
	for _, f := range []float32{4, -1} {
		for _, r := range []float32{-1, 1} {
			truck.Wheels = append(truck.Wheels, fixture.Wheel{Angular: 28, SlipRatio: 0.02, SlipAngle: 1.5, SuspensionM: 0.03, SuspensionRatio: 0.55, TireC: 81, BrakeC: 210,
				LoadN: 24000, Damage: 0.12, ForwardM: f, RightM: r, Surface: 5, Contact: 1})
		}
	}
	electric := base()
	electric.FuelType, electric.EVPower = 3, -0.4
	out := []protocol.Sample{Normalize(packet(t, truck), protocol.SourceNativeUDP, true), Normalize(packet(t, electric), protocol.SourceNativeUDP, true)}
	for i := range out {
		out[i].Sequence, out[i].CapturedAt = int64(i+1), time.Date(2026, 12, 28, 15, 0, i, 0, time.UTC)
		if err := out[i].Validate(); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

// unset collects the fields of a struct that are empty in all samples.
func unset(path string, vs []reflect.Value) (missing []string) {
	var next []reflect.Value
	for _, v := range vs {
		if v.Kind() == reflect.Pointer {
			if v.IsNil() {
				continue
			}
			v = v.Elem()
		}
		if v.Kind() == reflect.Slice {
			for i := range v.Len() {
				next = append(next, v.Index(i))
			}
			continue
		}
		next = append(next, v)
	}
	if len(next) == 0 {
		return []string{path}
	}
	if k := next[0]; k.Kind() == reflect.Struct && k.Type() != reflect.TypeFor[time.Time]() {
		for i := range k.NumField() {
			var fields []reflect.Value
			for _, v := range next {
				fields = append(fields, v.Field(i))
			}
			missing = append(missing, unset(path+"."+k.Type().Field(i).Name, fields)...)
		}
		return missing
	}
	for _, v := range next {
		if v.Kind() == reflect.Bool || !v.IsZero() {
			return nil
		}
	}
	return []string{path}
}

// The pages are tested against these samples: a value that is added here and not shown
// anywhere makes the test of the website fail. Set UPDATE_GOLDEN=1 to write the file.
func TestCompleteSamples(t *testing.T) {
	samples := complete(t)
	if missing := unset("Sample", []reflect.Value{reflect.ValueOf(samples)}); len(missing) > 0 {
		t.Fatalf("the samples do not use %v", missing)
	}
	got, err := json.MarshalIndent(samples, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil || !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), got) {
		t.Fatalf("web/src/testdata/samples.json is not up to date (%v); run with UPDATE_GOLDEN=1", err)
	}
}

// A full batch of the largest samples must fit into one request.
func TestLargestBatchFits(t *testing.T) {
	s := complete(t)[0]
	for len(s.Wheels) < protocol.MaxWheels {
		s.Wheels = append(s.Wheels, s.Wheels...)
	}
	s.Wheels = s.Wheels[:protocol.MaxWheels]
	raw, err := json.Marshal(s)
	if err != nil || len(raw)*protocol.MaxSamplesPerBatch > protocol.MaxBatchBytes*9/10 {
		t.Fatalf("%d bytes per sample, %v", len(raw), err)
	}
	t.Logf("%d bytes for a vehicle with 10 wheels", len(raw))
}
