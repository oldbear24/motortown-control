package routing

import (
	"errors"
	"math"
)

// ControlPoint ties an image pixel (origin top left, Y down) to game metres.
type ControlPoint struct {
	PX float64 `json:"px"`
	PY float64 `json:"py"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// Transform maps pixels to game metres: x = A·px + B·py + C, y = D·px + E·py + F.
type Transform struct {
	A float64 `json:"a"`
	B float64 `json:"b"`
	C float64 `json:"c"`
	D float64 `json:"d"`
	E float64 `json:"e"`
	F float64 `json:"f"`
}

// Apply converts a pixel to game metres.
func (t Transform) Apply(px, py float64) (x, y float64) {
	return t.A*px + t.B*py + t.C, t.D*px + t.E*py + t.F
}

// Calibration states.
const (
	CalibrationNone        = "none"
	CalibrationApproximate = "approximate" // no redundancy, the error is unknown
	CalibrationValidated   = "validated"   // four or more points confirm each other
)

// Calibrate fits a transform. Two points give scale, rotation and offset; three or more
// give a least-squares affine fit. The residual is meaningful only from four points on,
// because three points always fit exactly.
func Calibrate(pts []ControlPoint) (t Transform, residualM *float64, state string, err error) {
	for _, p := range pts {
		for _, v := range []float64{p.PX, p.PY, p.X, p.Y} {
			if math.IsNaN(v) || math.Abs(v) > 1e7 {
				return t, nil, CalibrationNone, errors.New("a calibration point is out of range")
			}
		}
	}
	switch {
	case len(pts) < 2:
		return t, nil, CalibrationNone, errors.New("at least two calibration points are needed")
	case len(pts) > 50:
		return t, nil, CalibrationNone, errors.New("too many calibration points")
	case len(pts) == 2:
		dpx, dpy := pts[1].PX-pts[0].PX, pts[1].PY-pts[0].PY
		dx, dy := pts[1].X-pts[0].X, pts[1].Y-pts[0].Y
		d := dpx*dpx + dpy*dpy
		if d < 1 || dx*dx+dy*dy < 1 {
			return t, nil, CalibrationNone, errors.New("the calibration points are too close together")
		}
		a, b := (dx*dpx+dy*dpy)/d, (dy*dpx-dx*dpy)/d
		t = Transform{A: a, B: -b, D: b, E: a}
		t.C, t.F = pts[0].X-t.A*pts[0].PX-t.B*pts[0].PY, pts[0].Y-t.D*pts[0].PX-t.E*pts[0].PY
		return t, nil, CalibrationApproximate, nil
	}

	// Centering keeps the 2×2 normal equations well conditioned.
	n := float64(len(pts))
	var mpx, mpy, mx, my float64
	for _, p := range pts {
		mpx, mpy, mx, my = mpx+p.PX/n, mpy+p.PY/n, mx+p.X/n, my+p.Y/n
	}
	var sxx, sxy, syy, ux, uy, vx, vy float64
	for _, p := range pts {
		dx, dy := p.PX-mpx, p.PY-mpy
		sxx, sxy, syy = sxx+dx*dx, sxy+dx*dy, syy+dy*dy
		ux, uy = ux+dx*(p.X-mx), uy+dy*(p.X-mx)
		vx, vy = vx+dx*(p.Y-my), vy+dy*(p.Y-my)
	}
	det := sxx*syy - sxy*sxy
	if det < 1e-4*(sxx+syy)*(sxx+syy) {
		return t, nil, CalibrationNone, errors.New("the calibration points are almost on one line")
	}
	t.A, t.B = (ux*syy-uy*sxy)/det, (uy*sxx-ux*sxy)/det
	t.D, t.E = (vx*syy-vy*sxy)/det, (vy*sxx-vx*sxy)/det
	t.C, t.F = mx-t.A*mpx-t.B*mpy, my-t.D*mpx-t.E*mpy
	if math.Abs(t.A*t.E-t.B*t.D) < 1e-9 {
		return t, nil, CalibrationNone, errors.New("the calibration points do not define a usable map")
	}
	if len(pts) == 3 {
		return t, nil, CalibrationApproximate, nil
	}
	sum := 0.0
	for _, p := range pts {
		x, y := t.Apply(p.PX, p.PY)
		sum += (x-p.X)*(x-p.X) + (y-p.Y)*(y-p.Y)
	}
	rms := math.Sqrt(sum / n)
	return t, &rms, CalibrationValidated, nil
}
