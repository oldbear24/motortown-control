package drive

import (
	"slices"

	"github.com/oldbear24/motortown-control/internal/shared/protocol"
)

// Condition is the state of the vehicle over a trip. Unlike tracks it is kept as long as
// the trip, so wear can be followed over months. Damage goes from 0 (new) to 1.
type Condition struct {
	Wheels      []WheelWear `json:"wheels,omitempty"`
	EngineStart *float64    `json:"engineStart"`
	EngineEnd   *float64    `json:"engineEnd"`
	MaxCoolantC *float64    `json:"maxCoolantC"`
	MaxTireC    *float64    `json:"maxTireC"`
	MaxBrakeC   *float64    `json:"maxBrakeC"`
	MaxPowerKw  *float64    `json:"maxPowerKw"`
	OverheatedS float64     `json:"overheatedS"`
}

// WheelWear is the wear of one tyre. ForwardM and RightM tell its axle and side.
type WheelWear struct {
	ForwardM float64 `json:"f"`
	RightM   float64 `json:"r"`
	Start    float64 `json:"start"`
	End      float64 `json:"end"`
}

func highest(dst **float64, v *float64) {
	if v != nil && (*dst == nil || *v > **dst) {
		*dst = protocol.Ptr(*v)
	}
}

// condition returns nil when nothing is known.
func condition(pts []Point) *Condition {
	var c Condition
	known := false
	for i := range pts {
		p := &pts[i]
		known = known || p.Damage != nil || len(p.Wheels) > 0 || p.CoolantC != nil
		if p.Damage != nil {
			if c.EngineStart == nil {
				c.EngineStart = p.Damage
			}
			c.EngineEnd = p.Damage
		}
		highest(&c.MaxCoolantC, p.CoolantC)
		highest(&c.MaxPowerKw, p.PowerKw)
		if p.Overheated && i > 0 {
			if dt := p.At.Sub(pts[i-1].At); dt > 0 && dt <= gapNotice {
				c.OverheatedS += dt.Seconds()
			}
		}
		if len(p.Wheels) > 0 && c.Wheels == nil {
			for _, w := range p.Wheels {
				c.Wheels = append(c.Wheels, WheelWear{ForwardM: w.ForwardM, RightM: w.RightM, Start: w.Damage, End: w.Damage})
			}
		}
		for n, w := range p.Wheels {
			highest(&c.MaxTireC, &w.TireTempC)
			highest(&c.MaxBrakeC, &w.BrakeTempC)
			if n < len(c.Wheels) {
				c.Wheels[n].End = w.Damage
			}
		}
	}
	if !known {
		return nil
	}
	return &c
}

// WorstTire returns the highest tyre wear at the start and at the end.
func (c *Condition) WorstTire() (start, end *float64) {
	if c == nil || len(c.Wheels) == 0 {
		return nil, nil
	}
	by := func(get func(WheelWear) float64) *float64 {
		worst := slices.MaxFunc(c.Wheels, func(a, b WheelWear) int {
			if get(a) < get(b) {
				return -1
			}
			return 1
		})
		return protocol.Ptr(get(worst))
	}
	return by(func(w WheelWear) float64 { return w.Start }), by(func(w WheelWear) float64 { return w.End })
}
