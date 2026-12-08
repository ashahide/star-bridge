package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Scenario is a one-off mission (design §6): briefing, clock, initial
// world, enemy doctrine and win/loss conditions. Each starts from a seed so
// it can be replayed and shared.
type Scenario struct {
	Slug, Title string
	Summary     string
	TickLimit   int
	Briefing    []string
	// Setup builds the world: our ship, enemies, bodies, the beacon.
	Setup func(g *Game)
	// Check ends the mission early (Ongoing to continue). The clock running
	// out and our ship being destroyed are handled for every scenario.
	Check func(g *Game) (Outcome, string)
	// TimeUp is the outcome text when the clock runs out.
	TimeUp string
}

var scenarios = []*Scenario{picketDuty, sandbox}

// Scenarios lists the available scenarios; the first is the default.
func Scenarios() []*Scenario { return scenarios }

// FindScenario resolves a scenario slug (or unique prefix).
func FindScenario(slug string) (*Scenario, error) {
	slug = strings.ToLower(slug)
	var match []*Scenario
	for _, s := range scenarios {
		if s.Slug == slug {
			return s, nil
		}
		if strings.HasPrefix(s.Slug, slug) {
			match = append(match, s)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	var names []string
	for _, s := range scenarios {
		names = append(names, s.Slug)
	}
	return nil, fmt.Errorf("scenarios: %s", strings.Join(names, ", "))
}

// --- Sandbox -----------------------------------------------------------------

var sandbox = &Scenario{
	Slug: "sandbox", Title: "SANDBOX", TickLimit: 90,
	Summary: "Training: a contact coasts past. It does not fight back.",
	Briefing: []string{
		"Training run. An unidentified ship is coasting past our patrol area. Find it,",
		"identify it, and practice the drill. It will not fight back.",
	},
	TimeUp: "Training run complete.",
	Setup: func(g *Game) {
		w := g.World
		g.Ship = w.AddShip(sim.NewShip(PlayerShipName(g.Seed), sim.DefaultSpec()))
		g.Ship.Heading, g.Ship.TargetHeading = math.Pi/2, math.Pi/2

		raider := w.AddShip(sim.NewShip(EnemyShipName(g.Seed), sim.DefaultSpec()))
		// Coasting dark on a pass that misses us by ~40 km, CPA around T+45.
		raider.Pos = sim.V(180e3, 240e3)
		raider.Vel = sim.V(40e3, 0).Sub(raider.Pos).Norm().Scale(650)
		raider.Heading = raider.Vel.Angle()
		raider.TargetHeading = raider.Heading
		raider.RadiatorsDeployed = false
		raider.CoolantT = 600
	},
	Check: func(g *Game) (Outcome, string) {
		if g.enemiesDestroyed() {
			return Victory, "Contact destroyed."
		}
		return Ongoing, ""
	},
}

// --- Picket Duty ---------------------------------------------------------------

// Patrol zone around the beacon, and how long we may stray outside it.
const (
	ZoneRadius     = 500e3
	ZoneGraceTicks = 5
)

var picketDuty = &Scenario{
	Slug: "picket", Title: "PICKET DUTY", TickLimit: 90,
	Summary: "Hold the beacon near the moon Kessel against an unknown contact.",
	Briefing: []string{
		"We are on picket at Beacon 7, in orbit 1,500 km above the moon Kessel.",
		"An unknown contact is coasting dark toward the beacon. Command believes it is a",
		"raider. Stay within 500 km of the beacon until relief arrives, or neutralize",
		"the contact. Kessel blocks sensors and fire: use it, but don't hit it.",
		"Win: contact destroyed, contact withdraws beyond 500 km, or relief arrives.",
		"Lose: ship destroyed, or more than 5 ticks outside the patrol zone.",
	},
	TimeUp: "Relief has arrived. Beacon 7 held.",
	Setup: func(g *Game) {
		w := g.World
		moon := &sim.Body{Name: "Kessel", GM: 4.9e12, Radius: 1000e3}
		w.Bodies = append(w.Bodies, moon)
		const orbitR = 2500e3
		phase := w.Rng.Float64() * 2 * math.Pi
		g.Beacon = &sim.Body{Name: "Beacon 7", OrbitRadius: orbitR, Phase0: phase, Rate: sim.CircularRate(moon.GM, orbitR)}

		me := w.AddShip(sim.NewShip(PlayerShipName(g.Seed), sim.DefaultSpec()))
		g.Ship = me
		me.Pos, me.Vel = g.Beacon.PosAt(0), g.Beacon.VelAt(0)
		me.Heading = me.Vel.Angle()
		me.TargetHeading = me.Heading

		// The raider comes in from outside the beacon's orbit, from a random
		// side, coasting dark toward where the beacon will be.
		out := g.Beacon.PosAt(0).Norm()
		dir := out.Rotate((w.Rng.Float64()*2 - 1) * 70 * math.Pi / 180)
		start := g.Beacon.PosAt(0).Add(dir.Scale(430e3))
		arrive := 55 * sim.Dt
		aim := g.Beacon.PosAt(arrive).Add(dir.Perp().Scale((w.Rng.Float64()*2 - 1) * 40e3))
		raider := w.AddShip(sim.NewShip(EnemyShipName(g.Seed), sim.DefaultSpec()))
		raider.Pos = start
		// Straight-line aim, corrected for the moon's pull over the approach.
		grav := sim.GravityAt(w.Bodies, start, 0)
		raider.Vel = aim.Sub(start).Sub(grav.Scale(0.5 * arrive * arrive)).Scale(1 / arrive)
		raider.Heading = aim.Sub(start).Angle()
		raider.TargetHeading = raider.Heading
		raider.RadiatorsDeployed = false
		raider.CoolantT = 600
		raider.ReactorSet = 0.3
		g.enemies = append(g.enemies, newEnemyAI(raider))
	},
	Check: func(g *Game) (Outcome, string) {
		if g.enemiesDestroyed() {
			return Victory, "Contact destroyed. Beacon 7 is secure."
		}
		for _, e := range g.enemies {
			if e.state == stateWithdraw && e.ship.Pos.Dist(g.BeaconPos()) > ZoneRadius {
				return Victory, "The contact has withdrawn. Beacon 7 held."
			}
		}
		if g.outsideTicks > ZoneGraceTicks {
			return Defeat, "We abandoned the patrol zone."
		}
		return Ongoing, ""
	},
}

func (g *Game) enemiesDestroyed() bool {
	n := 0
	for _, s := range g.World.Ships {
		if s != g.Ship {
			n++
			if s.Alive() {
				return false
			}
		}
	}
	return n > 0
}

// BeaconPos is the beacon's position now (zero if the scenario has none).
func (g *Game) BeaconPos() sim.Vec2 {
	if g.Beacon == nil {
		return sim.Vec2{}
	}
	return g.Beacon.PosAt(g.World.Time())
}

// BeaconVel is the beacon's velocity now.
func (g *Game) BeaconVel() sim.Vec2 {
	if g.Beacon == nil {
		return sim.Vec2{}
	}
	return g.Beacon.VelAt(g.World.Time())
}

// zoneWatch tracks time outside the patrol zone and warns on the way out.
func (g *Game) zoneWatch() {
	if g.Beacon == nil {
		return
	}
	d := g.Ship.Pos.Dist(g.BeaconPos())
	prev := g.beaconDist
	g.beaconDist = d
	switch {
	case d > ZoneRadius:
		g.outsideTicks++
		if g.outsideTicks == 1 {
			g.logf(Helm, Critical, "HELM: we are outside the patrol zone (%s from the beacon)! %d ticks to return.", fmtDist(d), ZoneGraceTicks)
		}
	case g.outsideTicks > 0:
		g.outsideTicks = 0
		g.logf(Helm, Info, "HELM: back inside the patrol zone.")
	case prev <= 400e3 && d > 400e3:
		g.logf(Helm, Warning, "HELM: %s from the beacon; the zone edge is 500 km.", fmtDist(d))
	}
}
