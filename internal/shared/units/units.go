// Package units holds the unit conversions shared by the agent and the server.
package units

import "math"

// CmToM converts Unreal world centimetres to metres.
func CmToM(cm float64) float64 { return cm / 100 }

// Round rounds v to the given number of decimals. It keeps payloads compact.
func Round(v float64, decimals int) float64 {
	p := math.Pow10(decimals)
	return math.Round(v*p) / p
}

// KmhToMs converts km/h to m/s.
func KmhToMs(kmh float64) float64 { return kmh / 3.6 }

// YawDeg returns the heading of a local-to-world quaternion about the world Z axis,
// in degrees [0,360), measured from world +X towards world +Y. ok is false when the
// quaternion is not close to unit length and therefore carries no usable heading.
func YawDeg(x, y, z, w float64) (deg float64, ok bool) {
	n := x*x + y*y + z*z + w*w
	if math.IsNaN(n) || n < 0.9 || n > 1.1 {
		return 0, false
	}
	deg = math.Atan2(2*(w*z+x*y), 1-2*(y*y+z*z)) * 180 / math.Pi
	if deg < 0 {
		deg += 360
	}
	if deg >= 360 {
		deg -= 360
	}
	return deg, true
}

// LeanDeg returns how a vehicle leans, in degrees: a positive pitch is a raised nose, a
// positive roll a lower right side. The local axes point forward, to the right and up.
func LeanDeg(x, y, z, w float64) (pitch, roll float64, ok bool) {
	n := x*x + y*y + z*z + w*w
	if math.IsNaN(n) || n < 0.9 || n > 1.1 {
		return 0, 0, false
	}
	pitch = math.Asin(math.Max(-1, math.Min(1, 2*(x*z-w*y)))) * 180 / math.Pi
	roll = math.Atan2(-2*(y*z+w*x), 1-2*(x*x+y*y)) * 180 / math.Pi
	return pitch, roll, true
}
