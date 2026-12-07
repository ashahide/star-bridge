package sim

import "math"

// Body is a gravitating object on rails (design §5.7): either fixed, or on a
// precomputed circular orbit. Bodies are never stepped; their position is a
// closed-form function of time.
type Body struct {
	Name   string
	GM     float64 // gravitational parameter, m^3/s^2
	Radius float64 // m; also the occlusion and collision radius

	Center      Vec2    // fixed position, or the center of its orbit
	OrbitRadius float64 // 0 = fixed at Center
	Phase0      float64 // orbital angle at t = 0, rad
	Rate        float64 // orbital angular rate, rad/s (positive = counter-clockwise)
}

// PosAt returns the body's position at time t (s).
func (b *Body) PosAt(t float64) Vec2 {
	if b.OrbitRadius == 0 {
		return b.Center
	}
	return b.Center.Add(FromAngle(b.Phase0 + b.Rate*t).Scale(b.OrbitRadius))
}

// VelAt returns the body's velocity at time t (s).
func (b *Body) VelAt(t float64) Vec2 {
	if b.OrbitRadius == 0 {
		return Vec2{}
	}
	return FromAngle(b.Phase0 + b.Rate*t).Perp().Scale(b.OrbitRadius * b.Rate)
}

// CircularRate is the angular rate of a circular orbit of radius r about a
// parent with gravitational parameter gm.
func CircularRate(gm, r float64) float64 { return math.Sqrt(gm / (r * r * r)) }

// CircularSpeed is the speed of a circular orbit of radius r.
func CircularSpeed(gm, r float64) float64 { return math.Sqrt(gm / r) }

// GravityAt is the summed point-mass acceleration from all bodies at p, time t.
func GravityAt(bodies []*Body, p Vec2, t float64) Vec2 {
	var g Vec2
	for _, b := range bodies {
		d := p.Sub(b.PosAt(t))
		r := d.Len()
		if r < 1 {
			continue
		}
		g = g.Add(d.Scale(-b.GM / (r * r * r)))
	}
	return g
}

// segmentPointDist is the distance from point c to the segment a–b.
func segmentPointDist(a, b, c Vec2) float64 {
	ab := b.Sub(a)
	l2 := ab.Dot(ab)
	if l2 == 0 {
		return c.Dist(a)
	}
	u := Clamp(c.Sub(a).Dot(ab)/l2, 0, 1)
	return a.Add(ab.Scale(u)).Dist(c)
}

// Occluded reports whether any body blocks the line of sight between a and b
// at time t. Sensors, radar and jamming all need line of sight.
func Occluded(bodies []*Body, a, b Vec2, t float64) bool {
	for _, body := range bodies {
		if segmentPointDist(a, b, body.PosAt(t)) < body.Radius {
			return true
		}
	}
	return false
}

// DominantBody is the body with the strongest pull at p (nil if none).
func DominantBody(bodies []*Body, p Vec2, t float64) *Body {
	var best *Body
	bestG := 0.0
	for _, b := range bodies {
		r := p.Dist(b.PosAt(t))
		if g := b.GM / (r * r); g > bestG {
			best, bestG = b, g
		}
	}
	return best
}

// Orbit is a two-body summary of a trajectory relative to one body.
type Orbit struct {
	Body      *Body
	SemiMajor float64 // m (negative or Inf when escaping)
	Ecc       float64
	Periapsis float64 // radius from the body's center, m
	Apoapsis  float64 // radius, m (+Inf when escaping)
	Period    float64 // s (+Inf when escaping)
	Escape    bool
}

// PeriapsisAltitude is the periapsis height above the body's surface; a
// negative value means the trajectory intersects the body.
func (o Orbit) PeriapsisAltitude() float64 { return o.Periapsis - o.Body.Radius }

// OrbitAbout computes orbital elements of an object at p with velocity v about
// body b at time t, using specific energy and angular momentum.
func OrbitAbout(b *Body, p, v Vec2, t float64) Orbit {
	mu := b.GM
	r := p.Sub(b.PosAt(t))
	u := v.Sub(b.VelAt(t))
	rl := r.Len()
	eps := u.Dot(u)/2 - mu/rl
	h := r.X*u.Y - r.Y*u.X
	e := math.Sqrt(math.Max(0, 1+2*eps*h*h/(mu*mu)))
	o := Orbit{Body: b, Ecc: e}
	if eps < 0 {
		a := -mu / (2 * eps)
		o.SemiMajor = a
		o.Periapsis = a * (1 - e)
		o.Apoapsis = a * (1 + e)
		o.Period = 2 * math.Pi * math.Sqrt(a*a*a/mu)
		return o
	}
	o.Escape = true
	o.SemiMajor = math.Inf(1)
	o.Periapsis = h * h / (mu * (1 + e))
	o.Apoapsis = math.Inf(1)
	o.Period = math.Inf(1)
	return o
}

// ballisticStep applies one tick of unpowered motion (design §5.1 steps 5–6):
// velocity first, then position (semi-implicit Euler).
func ballisticStep(bodies []*Body, p, v Vec2, t float64) (Vec2, Vec2) {
	v = v.Add(GravityAt(bodies, p, t).Scale(Dt))
	return p.Add(v.Scale(Dt)), v
}

// ProjectBallistic returns the next n positions of an unpowered object starting
// at p, v at time t, using exactly the per-tick update the world uses.
func ProjectBallistic(bodies []*Body, p, v Vec2, t float64, n int) []Vec2 {
	out := make([]Vec2, n)
	for i := range out {
		p, v = ballisticStep(bodies, p, v, t)
		t += Dt
		out[i] = p
	}
	return out
}
