package game

import (
	"math"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Enemy doctrine (design §6): a simple state machine — search, engage,
// withdraw — running the same ship model as ours. It knows only what its own
// sensors give it: its track on us and our emissions it can hear. Like our
// crew it can do one combat action at a time, each taking ticks.

type enemyState int

const (
	stateSearch enemyState = iota
	stateEngage
	stateWithdraw
)

func (s enemyState) String() string { return [...]string{"search", "engage", "withdraw"}[s] }

type enemyAI struct {
	ship       *sim.Ship
	state      enemyState
	busyUntil  int // tick its combat crew is free again
	lastLaunch int
	lostAt     int // tick the track on us was last valid
}

func newEnemyAI(s *sim.Ship) *enemyAI {
	return &enemyAI{ship: s, lastLaunch: -100}
}

// Thresholds of the raider's doctrine.
const (
	enemyEngageRange   = 300e3 // starts its attack inside this, with a good track
	enemyLockRange     = 220e3
	enemyMissileRange  = 250e3
	enemyFirePk        = 0.4
	enemyStandoff      = 70e3 // keeps at least this far from us
	enemyWithdrawHull  = 50   // breaks off below this hull
	enemyMissilePeriod = 12   // ticks between launches
)

// runEnemies lets each enemy act before the world steps.
func (g *Game) runEnemies() {
	for _, e := range g.enemies {
		if e.ship.Alive() {
			e.act(g)
		}
	}
}

func (e *enemyAI) act(g *Game) {
	s, me := e.ship, g.Ship
	tick := g.Tick
	tr := s.Tracks[me.ID]
	haveTrack := tr != nil && tr.Valid
	if haveTrack {
		e.lostAt = tick
	}
	rng := math.Inf(1)
	if haveTrack {
		rng = tr.Pos.Dist(s.Pos)
	}

	// --- State transitions.
	switch {
	case e.state != stateWithdraw && (s.Hull < enemyWithdrawHull || s.Integrity[sim.SysWeapons] < 0.25):
		e.state = stateWithdraw
	case e.state == stateSearch && haveTrack && tr.PosSigma() < 20e3 && rng < enemyEngageRange:
		e.state = stateEngage
	case e.state == stateEngage && !haveTrack && tick-e.lostAt > 10:
		e.state = stateSearch
	}

	// --- Engineering (automatic, like our watch officers).
	switch {
	case s.Scrammed && s.CoolantT < sim.TempWarning:
		s.Scrammed, s.ReactorSet = false, 0.2
	case !s.RadiatorsDeployed && s.CoolantT > 1100:
		s.RadiatorsDeployed = true
	case s.RadiatorsDeployed && e.state == stateSearch && s.CoolantT < 850:
		s.RadiatorsDeployed = false
	}
	s.ReactorSet = map[enemyState]float64{stateSearch: 0.3, stateEngage: 0.7, stateWithdraw: 0.6}[e.state]
	if s.Scrammed {
		s.ReactorSet = 0
	}

	// --- Helm.
	switch e.state {
	case stateSearch:
		// Coast dark; nudge toward the beacon (or us, if seen) if drifting.
		goal := g.BeaconPos()
		if haveTrack {
			goal = tr.Pos
		}
		e.steer(goal.Sub(s.Pos).Angle(), 0)
	case stateEngage:
		to := tr.Pos.Sub(s.Pos)
		closing := -to.Dot(tr.Vel.Sub(s.Vel)) / math.Max(to.Len(), 1)
		// Distance needed to kill the closing speed at full burn (plus time
		// to turn): brake into a standoff instead of coasting through us.
		stop := closing*closing/(2*s.MaxAccel()) + closing*6*sim.Dt
		switch {
		case closing > 150 && rng < enemyStandoff+stop:
			relV := s.Vel.Sub(tr.Vel)
			e.steer(relV.Angle()+math.Pi, 1)
		case rng < enemyStandoff:
			e.steer(to.Angle()+math.Pi, 0.5)
		case rng > 150e3 && closing < 300:
			e.steer(to.Angle(), 0.4)
		default:
			e.steer(to.Angle(), 0) // nose on us, coasting
		}
		s.Evasive = me.FCLock && !me.EMCON && me.FCTarget == s.ID
	case stateWithdraw:
		away := s.Pos.Sub(g.BeaconPos())
		if haveTrack {
			away = s.Pos.Sub(tr.Pos)
		}
		e.steer(away.Angle(), 1)
		s.Evasive = false
		s.RadiatorsDeployed = true
	}

	// --- Weapons and EW.
	s.PDArmed = e.state != stateSearch || len(g.World.MissilesInbound(s.ID)) > 0
	s.Charging = e.state == stateEngage
	s.Jamming = e.state != stateSearch && e.hearsUs(g)
	if s.FCLock && (!haveTrack || e.state != stateEngage) {
		s.FCLock = false
	}
	if tick < e.busyUntil {
		return
	}
	busy := func(n int) { e.busyUntil = tick + n }
	near := math.Inf(1)
	for _, m := range g.World.MissilesInbound(s.ID) {
		near = math.Min(near, m.Pos.Dist(s.Pos))
	}
	switch {
	case near < 60e3 && s.Decoys > 0 && !e.decoyOut(g):
		g.World.LaunchDecoy(s)
		busy(1)
	case e.state != stateEngage:
	case s.FCTrack == nil || !s.FCTrack.Valid || s.FCTarget != me.ID ||
		(!s.FCLock && s.FCTrack.PosSigma() > 2*tr.PosSigma()+500):
		s.FCTrack, s.FCTarget = tr.Clone(), me.ID // sensors hand off
		busy(1)
	case !s.FCLock && rng < enemyLockRange && s.FCTrack.PosSigma() < s.Spec.FCCueSigma:
		s.FCLock = true
		busy(2)
	case s.Missiles > 0 && rng < enemyMissileRange && tick-e.lastLaunch >= enemyMissilePeriod:
		g.World.LaunchMissile(s)
		g.World.LaunchMissile(s) // salvo of two to saturate point defense
		e.lastLaunch = tick
		busy(1)
	default:
		if pk, _ := sim.EstimatePk(s, s.FCTrack, me.Spec.Radius, 0.5); pk >= enemyFirePk && s.CapE >= 2*s.Spec.ShotEnergy {
			g.World.FireRailgun(s)
			g.World.FireRailgun(s)
			busy(1)
		}
	}
}

// steer sets heading and throttle; the drive only burns once the bow is
// within 20° of the wanted heading.
func (e *enemyAI) steer(theta, throttle float64) {
	s := e.ship
	s.TargetHeading = sim.WrapAngle(theta)
	if math.Abs(sim.WrapAngle(theta-s.Heading)) > 20*math.Pi/180 {
		throttle = 0
	}
	s.Throttle = throttle
}

// hearsUs: our radar, FC radar or jammer is loud enough for its receivers.
func (e *enemyAI) hearsUs(g *Game) bool {
	me := g.Ship
	if me.EMCON || !(me.SensorsActive || me.FCLock || me.Jamming || me.ActivePulse) {
		return false
	}
	if sim.Occluded(g.World.Bodies, me.Pos, e.ship.Pos, g.World.Time()) {
		return false
	}
	return sim.PassiveSNR(0, me.EMSignature(), me.Pos.Dist(e.ship.Pos), e.ship.Integrity[sim.SysEW]) >= 3
}

func (e *enemyAI) decoyOut(g *Game) bool {
	for _, d := range g.World.Decoys {
		if d.Owner == e.ship.ID {
			return true
		}
	}
	return false
}
