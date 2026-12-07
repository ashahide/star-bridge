// Package sim contains the physical simulation behind Star Bridge.
//
// Everything in this package is UI-agnostic and deterministic given a seeded
// RNG. Time is fully discrete: state exists only at tick boundaries and each
// tick (Dt seconds) applies one explicit update rule per quantity. There is no
// ODE solver and there are no substeps (design §5, decision D12). Closed forms
// are used only where one exists for a single tick: the rocket equation, the
// first-order lag, straight-line closest approach.
//
// Models are simple but physically motivated: Newtonian motion with point-mass
// gravity from bodies on rails, a lumped coolant loop with Stefan–Boltzmann
// radiators, a lagged reactor, a prioritized power bus, inverse-square and
// radar-equation detection with jamming, and constant-velocity Kalman tracks.
//
// Coordinate convention: +X is "east", +Y is "north", angles are mathematical
// (radians, counter-clockwise from +X). The UI converts to compass bearings.
package sim

import "math"

// Vec2 is a 2D vector in meters, m/s, etc.
type Vec2 struct{ X, Y float64 }

// V constructs a Vec2.
func V(x, y float64) Vec2 { return Vec2{x, y} }

func (a Vec2) Add(b Vec2) Vec2      { return Vec2{a.X + b.X, a.Y + b.Y} }
func (a Vec2) Sub(b Vec2) Vec2      { return Vec2{a.X - b.X, a.Y - b.Y} }
func (a Vec2) Scale(s float64) Vec2 { return Vec2{a.X * s, a.Y * s} }
func (a Vec2) Dot(b Vec2) float64   { return a.X*b.X + a.Y*b.Y }
func (a Vec2) Len() float64         { return math.Hypot(a.X, a.Y) }
func (a Vec2) Angle() float64       { return math.Atan2(a.Y, a.X) }
func (a Vec2) Perp() Vec2           { return Vec2{-a.Y, a.X} }
func (a Vec2) Dist(b Vec2) float64  { return a.Sub(b).Len() }

// Rotate turns a counter-clockwise by theta radians.
func (a Vec2) Rotate(theta float64) Vec2 {
	c, s := math.Cos(theta), math.Sin(theta)
	return Vec2{a.X*c - a.Y*s, a.X*s + a.Y*c}
}

// Norm returns the unit vector in the direction of a (zero for zero input).
func (a Vec2) Norm() Vec2 {
	l := a.Len()
	if l == 0 {
		return Vec2{}
	}
	return a.Scale(1 / l)
}

// FromAngle returns the unit vector at angle theta (radians).
func FromAngle(theta float64) Vec2 { return Vec2{math.Cos(theta), math.Sin(theta)} }

// WrapAngle maps an angle into (-pi, pi].
func WrapAngle(a float64) float64 {
	a = math.Mod(a+math.Pi, 2*math.Pi)
	if a <= 0 {
		a += 2 * math.Pi
	}
	return a - math.Pi
}

// Clamp limits v to [lo, hi].
func Clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// CompassDeg converts a mathematical angle to a compass bearing in degrees
// (0 = north/+Y, clockwise), in [0, 360).
func CompassDeg(theta float64) float64 {
	d := math.Mod(90-theta*180/math.Pi, 360)
	if d < 0 {
		d += 360
	}
	return d
}

// FromCompassDeg converts a compass bearing in degrees to a mathematical angle.
func FromCompassDeg(deg float64) float64 { return WrapAngle((90 - deg) * math.Pi / 180) }

// ClosestApproach returns the time (>=0) and distance of closest approach for
// two bodies moving linearly with relative position rel and relative velocity
// relVel.
func ClosestApproach(rel, relVel Vec2) (t, d float64) {
	v2 := relVel.Dot(relVel)
	if v2 > 0 {
		t = math.Max(0, -rel.Dot(relVel)/v2)
	}
	return t, rel.Add(relVel.Scale(t)).Len()
}
