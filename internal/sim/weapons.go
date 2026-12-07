package sim

import (
	"errors"
	"math"
)

// Weapon errors. The game layer turns these into in-world messages.
var (
	ErrNoFCTrack  = errors.New("no fire-control track")
	ErrNoCharge   = errors.New("capacitors not charged")
	ErrNoMissiles = errors.New("magazine empty")
	ErrNoDecoys   = errors.New("no decoys left")
	ErrNoTarget   = errors.New("target not available")
)

// --- Railgun ---------------------------------------------------------------

// ShotResult is the outcome of one railgun slug. Slugs arrive within the
// tick they are fired (time of flight is a few seconds), so they are resolved
// immediately in closed form.
type ShotResult struct {
	Hit     bool
	Blocked bool    // line of fire crossed a body
	Miss    float64 // m, distance from the target's center at closest approach
	TOF     float64 // s
	Range   float64 // m, estimated range at firing
}

// interceptTOF solves the time of flight to a target with relative position
// rel and relative velocity relVel by fixed-point iteration (closed form for
// one shot, no time stepping).
func interceptTOF(rel, relVel Vec2, speed float64) float64 {
	tof := rel.Len() / speed
	for range 4 {
		tof = rel.Add(relVel.Scale(tof)).Len() / speed
	}
	return tof
}

func (s *Ship) dispersionSigma(r float64) float64 {
	return s.Spec.Dispersion * r * (2 - s.Integrity[SysWeapons]) * (1 + s.PlatformAccel()/ShakeAccel)
}

// ShakeAccel is the platform acceleration (m/s²) that doubles railgun
// dispersion: firing from a burning or jinking ship is less accurate.
const ShakeAccel = 0.5

// PlatformAccel is the thrust acceleration the ship is commanded to make
// this tick (main drive plus the average evasive jink).
func (s *Ship) PlatformAccel() float64 {
	if s.Fuel <= 0 {
		return 0
	}
	f := Clamp(s.Throttle, 0, 1)
	if s.Evasive {
		f = math.Hypot(f, 0.75*s.Spec.LateralFrac)
	}
	return f * s.Spec.MaxThrust / s.Mass()
}

// EstimatePk is what Tactical believes the hit probability is, computed from
// its own track covariance and a guess of target acceleration (design §5.5).
// It can be wrong: the track may be stale or biased.
func EstimatePk(s *Ship, tr *Track, targetRadius, accelGuess float64) (pk, tof float64) {
	if tr == nil || !tr.Valid {
		return 0, 0
	}
	rel, relVel := tr.Pos.Sub(s.Pos), tr.Vel.Sub(s.Vel)
	tof = interceptTOF(rel, relVel, s.Spec.SlugSpeed)
	sv, sa, sd := tr.VelSigma()*tof, 0.5*accelGuess*tof*tof, s.dispersionSigma(rel.Len())
	sig2 := tr.PosSigma()*tr.PosSigma() + sv*sv + sa*sa + sd*sd
	return 1 - math.Exp(-targetRadius*targetRadius/(2*sig2)), tof
}

// upcomingAccel is the target's actual thrust acceleration during the next
// tick, including a fresh evasive jink the shooter cannot know.
func (w *World) upcomingAccel(o *Ship) Vec2 {
	if o.Fuel <= 0 {
		return Vec2{}
	}
	eff := o.Integrity[SysDrive] * o.Satisfaction[LoadDrive] / o.Mass()
	fwd := FromAngle(o.Heading)
	a := fwd.Scale(o.Spec.MaxThrust * o.Throttle * eff)
	if o.Evasive {
		jink := (0.5 + 0.5*w.Rng.Float64()) * float64(1-2*w.Rng.IntN(2))
		a = a.Add(fwd.Perp().Scale(o.Spec.LateralFrac * o.Spec.MaxThrust * eff * jink))
	}
	return a
}

// FireRailgun fires one slug from s at its fire-control target, aiming with
// the FC track. The real outcome uses the target's true motion.
func (w *World) FireRailgun(s *Ship) (ShotResult, error) {
	tr := s.FCTrack
	if tr == nil || !tr.Valid {
		return ShotResult{}, ErrNoFCTrack
	}
	o := w.Ship(s.FCTarget)
	if o == nil || !o.Alive() {
		return ShotResult{}, ErrNoTarget
	}
	if s.CapE < s.Spec.ShotEnergy {
		return ShotResult{}, ErrNoCharge
	}
	s.CapE -= s.Spec.ShotEnergy
	s.AddHeat(s.Spec.ShotHeat * s.Spec.ShotEnergy)

	rel, relVel := tr.Pos.Sub(s.Pos), tr.Vel.Sub(s.Vel)
	tof := interceptTOF(rel, relVel, s.Spec.SlugSpeed)
	aim := rel.Add(relVel.Scale(tof))
	trueRel, trueRelVel := o.Pos.Sub(s.Pos), o.Vel.Sub(s.Vel)
	actual := trueRel.Add(trueRelVel.Scale(tof)).Add(w.upcomingAccel(o).Scale(0.5 * tof * tof))
	errVec := actual.Sub(w.noisy(aim, s.dispersionSigma(rel.Len())))

	res := ShotResult{TOF: tof, Range: rel.Len(), Miss: errVec.Len()}
	switch {
	case w.occluded(s.Pos, s.Pos.Add(aim)):
		res.Blocked = true
		w.emit(EvRailMiss, s.ID, o.ID, "%s: railgun slug blocked by a body", s.Name)
	case res.Miss < o.EffectiveRadius():
		res.Hit = true
		w.emit(EvRailHit, s.ID, o.ID, "%s: railgun hit on %s (%.1f s flight)", s.Name, o.Name, tof).Value = res.Miss
		w.damage(o, s.Spec.SlugDamage, s.ID, "railgun fire from "+s.Name)
	default:
		w.emit(EvRailMiss, s.ID, o.ID, "%s: railgun miss, %.0f m wide", s.Name, res.Miss).Value = res.Miss
	}
	return res, nil
}

// --- Decoys ----------------------------------------------------------------

// Decoy is an expendable emitter that competes for sensor measurements and
// missile seekers.
type Decoy struct {
	ID, Owner     int
	Pos, Vel      Vec2
	Prev          Vec2 // position at the start of the current tick
	IR, EM        float64
	ExpiresAtTick int
}

// LaunchDecoy ejects a decoy from s in a random direction.
func (w *World) LaunchDecoy(s *Ship) (*Decoy, error) {
	if s.Decoys <= 0 {
		return nil, ErrNoDecoys
	}
	s.Decoys--
	sp := s.Spec.Decoy
	d := &Decoy{
		ID: w.newID(), Owner: s.ID, Pos: s.Pos, Prev: s.Pos,
		Vel: s.Vel.Add(FromAngle(w.Rng.Float64() * 2 * math.Pi).Scale(sp.EjectSpeed)),
		IR:  sp.IR, EM: sp.EM, ExpiresAtTick: w.Tick + int(math.Ceil(sp.Life/Dt)),
	}
	w.Decoys = append(w.Decoys, d)
	w.emit(EvDecoyLaunch, s.ID, -1, "%s: decoy launched", s.Name)
	return d, nil
}

func (w *World) decoy(id int) *Decoy {
	for _, d := range w.Decoys {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func (w *World) stepDecoys(t float64) {
	kept := w.Decoys[:0]
	for _, d := range w.Decoys {
		if w.Tick+1 >= d.ExpiresAtTick {
			w.emit(EvDecoyExpired, d.Owner, -1, "decoy %d burned out", d.ID)
			continue
		}
		d.Prev = d.Pos
		d.Pos, d.Vel = ballisticStep(w.Bodies, d.Pos, d.Vel, t)
		kept = append(kept, d)
	}
	w.Decoys = kept
}

// --- Missiles --------------------------------------------------------------

// Missile is a guided point mass. Midcourse it flies on a copy of the
// launcher's fire-control track; inside seeker range it homes on what its
// seeker sees (the target, or a decoy that seduced it).
type Missile struct {
	ID, Owner, Target int
	Decoy             int // decoy ID it is homing on, or -1
	Pos, Vel          Vec2
	Burn              float64 // s of full thrust left
	AgeTicks          int
	Seeking           bool
	Guidance          *Track
	Spec              MissileSpec
}

// LaunchMissile fires a missile from s at its fire-control target.
func (w *World) LaunchMissile(s *Ship) (*Missile, error) {
	if s.Missiles <= 0 {
		return nil, ErrNoMissiles
	}
	if s.FCTrack == nil || !s.FCTrack.Valid {
		return nil, ErrNoFCTrack
	}
	o := w.Ship(s.FCTarget)
	if o == nil || !o.Alive() {
		return nil, ErrNoTarget
	}
	s.Missiles--
	m := &Missile{
		ID: w.newID(), Owner: s.ID, Target: o.ID, Decoy: -1,
		Pos: s.Pos, Vel: s.Vel.Add(FromAngle(s.Heading).Scale(s.Spec.Missile.LaunchSpeed)),
		Burn: s.Spec.Missile.Burn, Guidance: s.FCTrack.Clone(), Spec: s.Spec.Missile,
	}
	w.Missiles = append(w.Missiles, m)
	w.emit(EvMissileLaunch, s.ID, o.ID, "%s: missile away at %s", s.Name, o.Name)
	return m, nil
}

// MissilesInbound lists live missiles targeting ship id.
func (w *World) MissilesInbound(id int) []*Missile {
	var out []*Missile
	for _, m := range w.Missiles {
		if m.Target == id {
			out = append(out, m)
		}
	}
	return out
}

// segmentCPA returns the fraction u in [0,1] of closest approach to the origin
// along the relative path p0→p1, and the distance there.
func segmentCPA(p0, p1 Vec2) (u, d float64) {
	dd := p1.Sub(p0)
	if l2 := dd.Dot(dd); l2 > 0 {
		u = Clamp(-p0.Dot(dd)/l2, 0, 1)
	}
	return u, p0.Add(dd.Scale(u)).Len()
}

// timeInside is the fraction of the path p0→p1 (up to fraction uMax) that lies
// within radius R of the origin: a closed-form circle–segment intersection.
func timeInside(p0, p1 Vec2, R, uMax float64) float64 {
	d := p1.Sub(p0)
	a, b, c := d.Dot(d), 2*p0.Dot(d), p0.Dot(p0)-R*R
	if a == 0 {
		if c <= 0 {
			return uMax
		}
		return 0
	}
	disc := b*b - 4*a*c
	if disc <= 0 {
		return 0
	}
	sq := math.Sqrt(disc)
	lo, hi := math.Max(0, (-b-sq)/(2*a)), math.Min(uMax, (-b+sq)/(2*a))
	return math.Max(0, hi-lo)
}

func (w *World) stepMissiles(t float64, start []Vec2) {
	kept := w.Missiles[:0]
	for _, m := range w.Missiles {
		if w.stepMissile(m, t, start) {
			kept = append(kept, m)
		}
	}
	w.Missiles = kept
}

// stepMissile advances one missile by one tick; it reports whether the missile
// is still flying.
func (w *World) stepMissile(m *Missile, t float64, start []Vec2) bool {
	tgt := w.Ship(m.Target)
	if tgt == nil || !tgt.Alive() {
		w.emit(EvMissileExpired, m.Owner, m.Target, "missile %d lost its target", m.ID)
		return false
	}
	var dec *Decoy
	if m.Decoy >= 0 {
		if dec = w.decoy(m.Decoy); dec == nil {
			m.Decoy, m.Seeking = -1, false // decoy burned out: seeker must reacquire
		}
	}
	tgtStart := start[tgt.ID]

	// Seeker acquisition at the start of the tick, with a chance of seduction
	// by each of the target's decoys nearby.
	if !m.Seeking && m.Pos.Dist(tgtStart) < m.Spec.Seeker && !w.occluded(m.Pos, tgtStart) {
		m.Seeking = true
		for _, d := range w.Decoys {
			if d.Owner == tgt.ID && d.Pos.Dist(tgtStart) < 50e3 && w.Rng.Float64() < 0.45 {
				m.Decoy, dec = d.ID, d
				w.emit(EvMissileSeduced, m.Owner, tgt.ID, "missile %d seduced by a decoy", m.ID)
				break
			}
		}
	}

	// What the missile aims at, and what it can actually hit this tick.
	var aimPos, aimVel, hitStart, hitEnd Vec2
	switch {
	case dec != nil:
		aimPos, aimVel, hitStart, hitEnd = dec.Prev, dec.Vel, dec.Prev, dec.Pos
	case m.Seeking:
		aimPos, aimVel, hitStart, hitEnd = tgtStart, tgt.Pos.Sub(tgtStart).Scale(1/Dt), tgtStart, tgt.Pos
	default:
		m.Guidance.PredictTo(t)
		aimPos, aimVel, hitStart, hitEnd = m.Guidance.Pos, m.Guidance.Vel, tgtStart, tgt.Pos
	}

	// Guidance, evaluated once for the tick: zero-effort-miss correction
	// across the line of sight, plus a boost along it until the terminal
	// reserve of burn time is reached.
	rel, relV := aimPos.Sub(m.Pos), aimVel.Sub(m.Vel)
	dist := math.Max(rel.Len(), 1)
	tgo := dist / math.Max(-rel.Dot(relV)/dist, 100)
	zem := rel.Add(relV.Scale(tgo))
	acmd := zem.Scale(3 / (tgo * tgo))
	burnBefore := m.Burn
	if a := acmd.Len(); a > m.Spec.Accel {
		acmd = acmd.Scale(m.Spec.Accel / a)
	}
	if m.Burn > m.Spec.Burn*m.Spec.Reserve {
		axial := math.Sqrt(math.Max(0, m.Spec.Accel*m.Spec.Accel-acmd.Dot(acmd)))
		acmd = acmd.Add(rel.Scale(axial / dist))
	}
	var dv Vec2
	if m.Burn > 0 {
		bt := math.Min(m.Burn, Dt)
		dv = acmd.Scale(bt)
		m.Burn -= bt * acmd.Len() / m.Spec.Accel
	}
	newVel := m.Vel.Add(dv).Add(GravityAt(w.Bodies, m.Pos, t).Scale(Dt))
	newPos := m.Pos.Add(newVel.Scale(Dt))

	// Relative straight-line path over the tick, against what it can hit.
	p0, p1 := m.Pos.Sub(hitStart), newPos.Sub(hitEnd)
	u, miss := segmentCPA(p0, p1)
	tCPA := u * Dt

	// Point defense of the real target, while the missile closes on it.
	if dec == nil && tgt.PDArmed {
		inside := timeInside(p0, p1, tgt.Spec.PDRange, u) * Dt
		rate := tgt.Spec.PDKillRate * tgt.Integrity[SysWeapons] * tgt.Satisfaction[LoadWeapons]
		if inside > 0 && w.Rng.Float64() < 1-math.Exp(-rate*inside) {
			w.emit(EvMissileKilled, tgt.ID, m.Owner, "%s: point defense killed missile %d", tgt.Name, m.ID)
			return false
		}
	}

	// Terminal homing: a locked seeker can still null ½·a·t² of miss before
	// CPA. A seeker that acquires partway through the tick (fast missiles cross
	// the whole seeker range in under a tick) homes only for the time it spends
	// inside seeker range before CPA, and may be seduced on acquisition.
	homing := 0.0
	switch {
	case m.Seeking:
		homing = tCPA
	case !w.occluded(m.Pos, tgtStart):
		homing = timeInside(p0, p1, m.Spec.Seeker, u) * Dt
		if homing > 0 {
			m.Seeking = true
			for _, d := range w.Decoys {
				if d.Owner == tgt.ID && d.Pos.Dist(tgt.Pos) < 50e3 && w.Rng.Float64() < 0.45 {
					m.Decoy = d.ID
					w.emit(EvMissileSeduced, m.Owner, tgt.ID, "missile %d seduced by a decoy", m.ID)
					homing, miss = 0, math.Inf(1) // pulled off the ship this tick
					break
				}
			}
		}
	}
	corr := 0.0
	if burnBefore > 0 {
		tc := math.Min(homing, burnBefore)
		corr = 0.5 * m.Spec.Accel * tc * tc
	}
	radius := tgt.EffectiveRadius()
	if dec != nil {
		radius = 50
	}
	if miss < radius+corr {
		if dec != nil {
			w.removeDecoy(dec.ID)
			w.emit(EvMissileSeduced, m.Owner, tgt.ID, "missile %d detonated on a decoy", m.ID)
		} else {
			w.emit(EvMissileHit, m.Owner, tgt.ID, "missile %d hit %s", m.ID, tgt.Name)
			w.damage(tgt, m.Spec.Damage, m.Owner, "missile strike")
		}
		return false
	}

	m.Pos, m.Vel = newPos, newVel
	m.AgeTicks++
	if float64(m.AgeTicks)*Dt > m.Spec.Life {
		w.emit(EvMissileExpired, m.Owner, m.Target, "missile %d self-destructed", m.ID)
		return false
	}
	return true
}

func (w *World) removeDecoy(id int) {
	for i, d := range w.Decoys {
		if d.ID == id {
			w.Decoys = append(w.Decoys[:i], w.Decoys[i+1:]...)
			return
		}
	}
}
