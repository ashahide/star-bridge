package sim

import "math"

// Track is a station's belief about a contact: a constant-velocity Kalman
// filter run independently on each axis. Tracks are owned by a station
// (Sensors, Fire Control, ...) and can diverge from the truth and from each
// other — that divergence is a core gameplay element.
type Track struct {
	Valid      bool
	Pos, Vel   Vec2
	Time       float64 // sim time of the current estimate
	LastUpdate float64 // sim time of the last measurement
	Updates    int
	AccelSigma float64 // process noise: assumed unmodelled target accel (m/s^2)

	cx, cy cov2
}

type cov2 struct{ pp, pv, vv float64 }

// NewTrack initiates a track from a single position measurement.
func NewTrack(z Vec2, sigma, t, accelSigma float64) *Track {
	c := cov2{pp: sigma * sigma, vv: 2000 * 2000} // velocity essentially unknown
	return &Track{Valid: true, Pos: z, Time: t, LastUpdate: t, Updates: 1, AccelSigma: accelSigma, cx: c, cy: c}
}

// Clone returns an independent copy (used for hand-offs between stations).
func (tr *Track) Clone() *Track {
	if tr == nil {
		return nil
	}
	c := *tr
	return &c
}

// PredictTo coasts the estimate forward to time t, growing uncertainty.
func (tr *Track) PredictTo(t float64) {
	dt := t - tr.Time
	if dt <= 0 {
		return
	}
	tr.Pos = tr.Pos.Add(tr.Vel.Scale(dt))
	q := tr.AccelSigma * tr.AccelSigma
	tr.cx = tr.cx.predict(dt, q)
	tr.cy = tr.cy.predict(dt, q)
	tr.Time = t
}

func (c cov2) predict(dt, q float64) cov2 {
	return cov2{
		pp: c.pp + 2*dt*c.pv + dt*dt*c.vv + q*dt*dt*dt*dt/4,
		pv: c.pv + dt*c.vv + q*dt*dt*dt/2,
		vv: c.vv + q*dt*dt,
	}
}

func update1(p, v float64, c cov2, z, r float64) (float64, float64, cov2) {
	s := c.pp + r
	kp, kv := c.pp/s, c.pv/s
	y := z - p
	return p + kp*y, v + kv*y, cov2{pp: (1 - kp) * c.pp, pv: (1 - kp) * c.pv, vv: c.vv - kv*c.pv}
}

// Update fuses a position measurement z with per-axis standard deviation sigma.
func (tr *Track) Update(z Vec2, sigma, t float64) {
	tr.PredictTo(t)
	r := sigma * sigma
	tr.Pos.X, tr.Vel.X, tr.cx = update1(tr.Pos.X, tr.Vel.X, tr.cx, z.X, r)
	tr.Pos.Y, tr.Vel.Y, tr.cy = update1(tr.Pos.Y, tr.Vel.Y, tr.cy, z.Y, r)
	tr.LastUpdate = t
	tr.Updates++
	tr.Valid = true
}

// PosSigma is the per-axis 1-sigma position uncertainty in meters.
func (tr *Track) PosSigma() float64 { return math.Sqrt((tr.cx.pp + tr.cy.pp) / 2) }

// VelSigma is the per-axis 1-sigma velocity uncertainty in m/s.
func (tr *Track) VelSigma() float64 { return math.Sqrt((tr.cx.vv + tr.cy.vv) / 2) }

// Age is the time since the last measurement.
func (tr *Track) Age(now float64) float64 { return now - tr.LastUpdate }

// Quality is a 0..1 summary of the track: 1 is a weapons-grade lock.
func (tr *Track) Quality() float64 {
	if tr == nil || !tr.Valid {
		return 0
	}
	// 10 m -> ~1, 100 km -> ~0 on a log scale.
	q := 1 - (math.Log10(math.Max(tr.PosSigma(), 10))-1)/4
	return Clamp(q, 0, 1)
}

// WithSigma returns a copy with the given per-axis position and velocity
// uncertainty (for "what if we had a better track" estimates).
func (tr *Track) WithSigma(pos, vel float64) *Track {
	c := tr.Clone()
	cv := cov2{pp: pos * pos, vv: vel * vel}
	c.cx, c.cy = cv, cv
	return c
}
