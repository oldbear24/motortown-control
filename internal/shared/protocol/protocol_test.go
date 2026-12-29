package protocol

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"
)

func validSample() Sample {
	return Sample{Sequence: 1, CapturedAt: time.Now(), Source: SourceNativeUDP}
}

func TestUnknownMetricsSerializeAsNull(t *testing.T) {
	raw, err := json.Marshal(validSample())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"position", "speedKmh", "fuelL", "fuelPercent", "gear", "trailerCount", "moneyBalance"} {
		if !strings.Contains(string(raw), `"`+key+`":null`) {
			t.Errorf("%s must be null when unknown: %s", key, raw)
		}
	}
}

func TestSampleValidate(t *testing.T) {
	cases := map[string]struct {
		mutate func(*Sample)
		ok     bool
	}{
		"minimal":              {func(*Sample) {}, true},
		"real zero speed":      {func(s *Sample) { s.SpeedKmh = Ptr(0.0) }, true},
		"zero sequence":        {func(s *Sample) { s.Sequence = 0 }, false},
		"no timestamp":         {func(s *Sample) { s.CapturedAt = time.Time{} }, false},
		"unknown source":       {func(s *Sample) { s.Source = "guess" }, false},
		"NaN speed":            {func(s *Sample) { s.SpeedKmh = Ptr(math.NaN()) }, false},
		"infinite position":    {func(s *Sample) { s.Position = &Position{X: math.Inf(1)} }, false},
		"negative fuel":        {func(s *Sample) { s.FuelL = Ptr(-1.0) }, false},
		"fuel percent too big": {func(s *Sample) { s.FuelPercent = Ptr(250.0) }, false},
		"absurd gear":          {func(s *Sample) { s.Gear = Ptr(900) }, false},
		"wheel":                {func(s *Sample) { s.Wheels = []Wheel{{TireTempC: 80, Surface: "asphalt"}} }, true},
		"burning wheel":        {func(s *Sample) { s.Wheels = []Wheel{{TireTempC: math.Inf(1)}} }, false},
		"too many wheels":      {func(s *Sample) { s.Wheels = make([]Wheel, MaxWheels+1) }, false},
		"text as a word":       {func(s *Sample) { s.Weather = "<b>rain</b>" }, false},
		"race":                 {func(s *Sample) { s.Race = &Race{Kind: "event", LapS: 12} }, true},
		"race without kind":    {func(s *Sample) { s.Race = &Race{} }, false},
		"negative lap time":    {func(s *Sample) { s.Race = &Race{Kind: "event", LastLapS: Ptr(-1.0)} }, false},
		"huge vehicle key":     {func(s *Sample) { s.VehicleRef = &VehicleRef{Key: strings.Repeat("x", 65)} }, false},
	}
	for name, c := range cases {
		s := validSample()
		c.mutate(&s)
		if err := s.Validate(); (err == nil) != c.ok {
			t.Errorf("%s: err=%v, want ok=%v", name, err, c.ok)
		}
	}
}

func TestEnvelope(t *testing.T) {
	good := func() Batch {
		return Batch{SchemaVersion: 1, BatchID: "batch-0001", AgentSessionID: "session-01", SessionOrdinal: 1,
			SentAt: time.Now(), Samples: []Sample{validSample()}}
	}
	b := good()
	if err := b.ValidateEnvelope(); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Batch){
		"schema":        func(b *Batch) { b.SchemaVersion = SchemaVersion + 1 },
		"no schema":     func(b *Batch) { b.SchemaVersion = 0 },
		"batch id":      func(b *Batch) { b.BatchID = "../../etc" },
		"session id":    func(b *Batch) { b.AgentSessionID = "" },
		"ordinal":       func(b *Batch) { b.SessionOrdinal = 0 },
		"sentAt":        func(b *Batch) { b.SentAt = time.Time{} },
		"empty":         func(b *Batch) { b.Samples = nil },
		"too many rows": func(b *Batch) { b.Samples = make([]Sample, MaxSamplesPerBatch+1) },
	} {
		b := good()
		mutate(&b)
		if b.ValidateEnvelope() == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	end := good()
	end.Samples, end.SessionEnded = nil, true
	if err := end.ValidateEnvelope(); err != nil {
		t.Errorf("an empty batch may close a session: %v", err)
	}
}
