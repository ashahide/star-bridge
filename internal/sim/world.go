package sim

import (
	"fmt"
	"math"
	"math/rand/v2"
)

// EventKind classifies something that happened during a tick.
type EventKind int

const (
	EvRailHit EventKind = iota
	EvRailMiss
	EvMissileLaunch
	EvMissileHit
	EvMissileKilled // by point defense
	EvMissileSeduced
	EvMissileExpired
	EvDecoyLaunch
	EvDecoyExpired
	EvSubsystemDamage
	EvScram
	EvNewTrack
	EvTrackLost
	EvFCTrackLost
	EvShipDestroyed
)

// Event is a fact about the tick. Ship is the ship it happened to or the
// actor; Other is the counterpart (-1 if none). The game layer decides who
// learns about it and how it is phrased.
type Event struct {
	Tick  int
	Kind  EventKind
	Ship  int
	Other int
	Sub   Subsystem
	Value float64
	Text  string // neutral description, for logs and debugging
}

// World is the whole simulation state.
type World struct {
	Tick     int
	Bodies   []*Body
	Ships    []*Ship
	Missiles []*Missile
	Decoys   []*Decoy
	Rng      *rand.Rand

	events []Event
	nextID int
}

// NewWorld creates an empty world with a deterministic RNG.
func NewWorld(seed uint64) *World {
	return &World{Rng: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

// Time is the simulation time in seconds (always a whole number of ticks).
func (w *World) Time() float64 { return float64(w.Tick) * Dt }

// AddShip adds s to the world and assigns its ID.
func (w *World) AddShip(s *Ship) *Ship {
	s.ID = len(w.Ships)
	w.Ships = append(w.Ships, s)
	return s
}

// Ship returns the ship with the given ID, or nil.
func (w *World) Ship(id int) *Ship {
	if id < 0 || id >= len(w.Ships) {
		return nil
	}
	return w.Ships[id]
}

// DrainEvents returns and clears the events since the last call.
func (w *World) DrainEvents() []Event {
	ev := w.events
	w.events = nil
	return ev
}

func (w *World) emit(kind EventKind, ship, other int, format string, a ...any) *Event {
	w.events = append(w.events, Event{Tick: w.Tick, Kind: kind, Ship: ship, Other: other, Text: fmt.Sprintf(format, a...)})
	return &w.events[len(w.events)-1]
}

func (w *World) newID() int {
	w.nextID++
	return w.nextID
}

func (w *World) occluded(a, b Vec2) bool { return Occluded(w.Bodies, a, b, w.Time()) }

// Step advances the world by exactly one tick. Order:
//  1. evasive ships roll this tick's jink;
//  2. ships apply their per-tick update (§5.1) with gravity at r[k];
//  3. collisions with bodies;
//  4. decoys, then missiles (point defense, hits) using ship start and end positions;
//  5. the clock advances;
//  6. thermal consequences (damage, SCRAM, containment);
//  7. every ship's sensors take this tick's measurements.
func (w *World) Step() {
	t := w.Time()
	start := make([]Vec2, len(w.Ships))
	for i, s := range w.Ships {
		start[i] = s.Pos
		if s.Alive() && s.Evasive {
			s.Jink = (0.5 + 0.5*w.Rng.Float64()) * float64(1-2*w.Rng.IntN(2))
		}
	}
	for _, s := range w.Ships {
		if s.Alive() {
			s.step(GravityAt(w.Bodies, s.Pos, t))
		}
	}
	for _, s := range w.Ships {
		for _, b := range w.Bodies {
			if s.Alive() && s.Pos.Dist(b.PosAt(t+Dt)) < b.Radius {
				w.destroy(s, "collision with "+b.Name)
			}
		}
	}
	w.stepDecoys(t)
	w.stepMissiles(t, start)
	w.Tick++
	for _, s := range w.Ships {
		if s.Alive() {
			w.thermalEffects(s)
		}
	}
	for _, s := range w.Ships {
		if s.Alive() {
			w.sense(s)
		}
	}
}

func (w *World) destroy(s *Ship, cause string) {
	if s.Destroyed {
		return
	}
	s.Destroyed, s.Cause = true, cause
	w.emit(EvShipDestroyed, s.ID, -1, "%s destroyed: %s", s.Name, cause)
}

// damage applies a hit and emits the subsystem event.
func (w *World) damage(s *Ship, hull float64, attacker int, cause string) {
	sys, loss := s.takeDamage(w.Rng, hull)
	if loss > 0 {
		e := w.emit(EvSubsystemDamage, s.ID, attacker, "%s: %s damaged (-%.0f%%)", s.Name, sys, loss*100)
		e.Sub, e.Value = sys, loss
	}
	if s.Hull <= 0 {
		w.destroy(s, cause)
	}
}

// thermalEffects applies the consequences of coolant temperature (§5.1).
func (w *World) thermalEffects(s *Ship) {
	T := s.CoolantT
	if T >= TempContainment {
		w.destroy(s, "reactor containment failure")
		return
	}
	if T >= TempScram && !s.Override && !s.Scrammed {
		s.Scrammed = true
		w.emit(EvScram, s.ID, -1, "%s: reactor SCRAM at %.0f K", s.Name, T)
	}
	if T >= TempDamage && w.Rng.Float64() < 0.3 {
		sys := Subsystem(w.Rng.IntN(int(NumSubsystems)))
		loss := math.Min(s.Integrity[sys], 0.05+0.05*w.Rng.Float64())
		s.Integrity[sys] -= loss
		e := w.emit(EvSubsystemDamage, s.ID, -1, "%s: %s heat-damaged (-%.0f%%)", s.Name, sys, loss*100)
		e.Sub, e.Value = sys, loss
	}
}

// measurementSource picks what a sensor actually measured when it detected
// target o: o itself or one of its decoys, weighted by signature.
func (w *World) measurementSource(o *Ship) Vec2 {
	return w.gatedSource(o, Vec2{}, math.Inf(1))
}

// gatedSource is measurementSource for a range-gated sensor (fire-control
// radar): only decoys within gate of the predicted position can steal the
// measurement.
func (w *World) gatedSource(o *Ship, predicted Vec2, gate float64) Vec2 {
	sig := func(ir, em float64) float64 { return ir*IRGain + em*EMGain }
	total := sig(o.IRSignature(), o.EMSignature())
	var ds []*Decoy
	for _, d := range w.Decoys {
		if d.Owner == o.ID && (math.IsInf(gate, 1) || d.Pos.Dist(predicted) < gate) {
			ds = append(ds, d)
			total += sig(d.IR, d.EM)
		}
	}
	pick := w.Rng.Float64() * total
	for _, d := range ds {
		if pick -= sig(d.IR, d.EM); pick < 0 {
			return d.Pos
		}
	}
	return o.Pos
}

func (w *World) noisy(p Vec2, sigma float64) Vec2 {
	return p.Add(V(w.Rng.NormFloat64()*sigma, w.Rng.NormFloat64()*sigma))
}

// fuse adds a measurement to s's sensor track on target id.
func (w *World) fuse(s *Ship, id int, z Vec2, sigma float64) {
	if tr := s.Tracks[id]; tr != nil && tr.Valid {
		tr.Update(z, sigma, w.Time())
		return
	}
	s.Tracks[id] = NewTrack(z, sigma, w.Time(), TrackAccel)
	w.emit(EvNewTrack, s.ID, id, "%s: new track on contact %d (±%.0f m)", s.Name, id, sigma)
}

// sense runs one tick of s's sensors: passive on every other ship, active
// radar if on, and the fire-control radar if locked (§5.3).
func (w *World) sense(s *Ship) {
	now := w.Time()
	eff := s.Integrity[SysSensors] * s.Satisfaction[LoadSensors]
	passiveEff := eff * math.Max(1, s.SensorFusion)
	active := (s.SensorsActive || s.ActivePulse) && !s.EMCON
	for _, o := range w.Ships {
		if o == s || !o.Alive() {
			continue
		}
		if tr := s.Tracks[o.ID]; tr != nil {
			tr.PredictTo(now)
		}
		if w.occluded(s.Pos, o.Pos) {
			continue
		}
		r := s.Pos.Dist(o.Pos)
		if snr := PassiveSNR(o.IRSignature(), o.EMSignature(), r, passiveEff); w.Rng.Float64() < DetectProb(snr) {
			sig := PassiveSigma(r, snr)
			w.fuse(s, o.ID, w.noisy(w.measurementSource(o), sig), sig)
		}
		if active {
			jam := JamNoise(o, r)
			if s.ECCM {
				jam *= 1 - (1-ECCMFactor)*s.ewEff()
			}
			if snr := ActiveSNR(r, eff, jam); w.Rng.Float64() < DetectProb(snr) {
				sig := ActiveSigma(r, snr)
				w.fuse(s, o.ID, w.noisy(w.measurementSource(o), sig), sig)
			}
		}
	}
	s.ActivePulse = false

	// Fire-control radar: a narrow beam that needs a cue to find the target.
	if fc := s.FCTrack; fc != nil {
		fc.PredictTo(now)
		o := w.Ship(s.FCTarget)
		if s.FCLock && !s.EMCON && o != nil && o.Alive() && fc.Valid && fc.PosSigma() < s.Spec.FCCueSigma && !w.occluded(s.Pos, o.Pos) {
			r := s.Pos.Dist(o.Pos)
			effW := s.Integrity[SysWeapons] * s.Satisfaction[LoadWeapons]
			jam := JamNoise(o, r)
			if s.ECCM {
				jam *= 1 - (1-ECCMFactor)*s.ewEff()
			}
			if snr := FCRadarGain * ActiveSNR(r, effW, jam); w.Rng.Float64() < DetectProb(snr) {
				sig := ActiveSigma(r, snr)
				gate := math.Max(3*fc.PosSigma(), FCGate)
				fc.Update(w.noisy(w.gatedSource(o, fc.Pos, gate), sig), sig, now)
			}
		}
	}

	// Drop tracks that have decayed to nothing (in ID order, so event order
	// is deterministic).
	for _, o := range w.Ships {
		if tr := s.Tracks[o.ID]; tr != nil && tr.PosSigma() > TrackDropSigma {
			delete(s.Tracks, o.ID)
			w.emit(EvTrackLost, s.ID, o.ID, "%s: lost track on contact %d", s.Name, o.ID)
		}
	}
	if s.FCTrack != nil && s.FCTrack.PosSigma() > TrackDropSigma {
		s.FCTrack = nil
		w.emit(EvFCTrackLost, s.ID, s.FCTarget, "%s: fire-control track lost", s.Name)
	}
}
