package game

import (
	"strings"
	"testing"

	"github.com/ashahide/star-bridge/internal/sim"
)

func picket(t *testing.T, seed uint64) *Game {
	t.Helper()
	g, err := NewScenario("picket", Captain, seed)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestScenariosBuild(t *testing.T) {
	for _, sc := range Scenarios() {
		g, err := NewScenario(sc.Slug, Captain, 1)
		if err != nil || g.Ship == nil || len(g.World.Ships) < 2 {
			t.Fatalf("%s: %v", sc.Slug, err)
		}
		if !strings.Contains(strings.Join(g.Briefing(), " "), sc.Title) {
			t.Errorf("%s briefing should name the scenario", sc.Slug)
		}
	}
	if _, err := NewScenario("nope", Captain, 1); err == nil {
		t.Error("unknown scenario should fail")
	}
}

// The raider fights: over a few seeds of a passive captain it hits us.
func TestRaiderAttacks(t *testing.T) {
	taken, launched := 0, 0
	for seed := uint64(1); seed <= 5; seed++ {
		g := picket(t, seed)
		g.Advance(90)
		taken += g.stats.HitsTaken
		for _, e := range g.Log() {
			if strings.Contains(e.Text, "missile launch detected") {
				launched++
			}
		}
		if g.enemies[0].state == stateSearch && g.Tick > 60 {
			t.Errorf("seed %d: raider never engaged", seed)
		}
	}
	if taken == 0 || launched == 0 {
		t.Errorf("raider should shoot and land hits: hits %d, launches %d", taken, launched)
	}
}

func TestLeavingTheZoneLoses(t *testing.T) {
	g := picket(t, 1)
	g.Ship.Pos = g.BeaconPos().Add(sim.V(600e3, 0))
	g.Ship.Vel = g.BeaconVel()
	g.Advance(ZoneGraceTicks + 2)
	if g.Outcome != Defeat || !strings.Contains(g.OutcomeText, "patrol zone") {
		t.Fatalf("outcome %v %q", g.Outcome, g.OutcomeText)
	}
}

func TestRaiderWithdrawalWins(t *testing.T) {
	g := picket(t, 1)
	// Battered and already heading out past the zone edge.
	r := g.enemies[0].ship
	r.Hull = 30
	r.Pos = g.BeaconPos().Add(g.BeaconPos().Norm().Scale(450e3))
	r.Vel = g.BeaconVel().Add(g.BeaconPos().Norm().Scale(400))
	g.Advance(90)
	if g.Outcome != Victory || !strings.Contains(g.OutcomeText, "withdrawn") {
		t.Fatalf("outcome %v %q", g.Outcome, g.OutcomeText)
	}
	if !strings.Contains(strings.Join(g.Debrief(), "\n"), "VICTORY") {
		t.Error("debrief should report the outcome")
	}
}

func TestHelmKeepsStation(t *testing.T) {
	g := picket(t, 2)
	g.enemies = nil // no distractions
	g.Ship.Pos = g.BeaconPos().Add(g.BeaconPos().Norm().Scale(380e3))
	g.Ship.Vel = g.BeaconVel()
	g.World.Ships[1].Pos = sim.V(1e9, 0) // far out of the picture
	worst := 0.0
	for range 60 {
		g.step()
		worst = max(worst, g.Ship.Pos.Dist(g.BeaconPos()))
	}
	if worst > ZoneRadius || g.Ship.Pos.Dist(g.BeaconPos()) > 380e3 {
		t.Fatalf("hold posture should bring us back: now %.0f km, worst %.0f km",
			g.Ship.Pos.Dist(g.BeaconPos())/1e3, worst/1e3)
	}
}

func TestPicketDeterministic(t *testing.T) {
	run := func() string {
		g := picket(t, 99)
		g.WeaponsFree = true
		g.Advance(90)
		return g.OutcomeText + strings.Join(g.Debrief(), "|")
	}
	if a, b := run(), run(); a != b {
		t.Fatalf("same seed diverged:\n%s\n%s", a, b)
	}
}
