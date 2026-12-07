package game

import (
	"fmt"
	"strings"
	"testing"
)

func TestPosturesAreWellFormed(t *testing.T) {
	g := New(Captain, 1)
	for r := Helm; r < NumRoles; r++ {
		if len(PosturesFor(r)) < 2 {
			t.Errorf("%s needs a default and at least one optimized posture", r)
		}
		for _, p := range PosturesFor(r) {
			for _, rule := range p.Rules {
				func() {
					defer func() {
						if e := recover(); e != nil {
							t.Errorf("%s/%s: %v", r, p.Name, e)
						}
					}()
					_ = rule.String()
				}()
				line := strings.ReplaceAll(rule.Do, "{worst-damage}", "drive")
				line = strings.ReplaceAll(line, "{reactor-needed}", "50")
				if _, _, err := resolve(g, r, line); err != nil {
					t.Errorf("%s/%s: order %q: %v", r, p.Name, rule.Do, err)
				}
			}
		}
	}
	for _, sp := range ShipPostures() {
		for r := Helm; r < NumRoles; r++ {
			if _, err := FindPosture(r, sp.Set[r]); err != nil {
				t.Errorf("ship posture %s: %v", sp.Name, err)
			}
		}
	}
}

// Every ship posture runs the sandbox unattended without officers thrashing:
// doctrine orders stay well below one per station per tick.
func TestDoctrineDoesNotThrash(t *testing.T) {
	for _, sp := range ShipPostures() {
		g := New(Captain, 4417)
		g.WeaponsFree = true
		for r, n := range sp.Set {
			g.setPosture(r, n)
		}
		g.Advance(90)
		count := map[string]int{}
		for _, e := range g.Log() {
			if i := strings.Index(e.Text, "): "); i > 0 && strings.Contains(e.Text[:i], " (") {
				count[e.Source.Short()]++
			}
		}
		for st, n := range count {
			if n > 30 {
				t.Errorf("%s: %s issued %d doctrine orders in 90 ticks", sp.Name, st, n)
			}
		}
	}
}

func TestDoctrineRespectsAuthority(t *testing.T) {
	g := New(Captain, 4417) // weapons HOLD
	issue(t, g, Captain, "task", "attack", "sens|tac")
	g.Advance(60)
	fired, blocked := 0, 0
	for _, e := range g.Log() {
		if strings.Contains(e.Text, "TAC (attack): fire") || strings.Contains(e.Text, "TAC (attack): launch") {
			fired++
		}
		if strings.Contains(e.Text, "TAC (attack) wants to") {
			blocked++
		}
	}
	if fired != 0 || blocked == 0 {
		t.Errorf("under HOLD the attack job fired %d times and reported the block %d times", fired, blocked)
	}
	if !strings.Contains(strings.Join(g.Report(Tactical).Lines(true), "\n"), "HOLD") {
		t.Error("Tactical's report should mention what doctrine is held back from")
	}
}

func TestDirectOrdersAreHeldAndPreempt(t *testing.T) {
	g := New(Captain, 1)
	// Engineering is balanced; stow the radiators directly and run hot.
	relay(t, g, Engineering, "radiators", "stow")
	g.Advance(40)
	if g.Ship.RadiatorsDeployed {
		t.Fatal("doctrine redeployed radiators the captain stowed")
	}
	if held := g.Held(Engineering); len(held) != 1 || held[0] != "radiators" {
		t.Fatalf("held = %v", held)
	}
	// Setting the posture again releases the hold; balanced deploys.
	issue(t, g, Captain, "posture", "eng", "balanced")
	g.Advance(5)
	if !g.Ship.RadiatorsDeployed {
		t.Fatal("after re-posturing, balanced doctrine should deploy radiators")
	}

	// A direct order preempts doctrine work in progress.
	g = New(Captain, 4417)
	issue(t, g, Captain, "task", "find", "sens|ew")
	for i := 0; i < 20; i++ {
		if c := g.Status(Sensors).Current; c != nil && c.Auto {
			break
		}
		g.Advance(1)
	}
	cur := g.Status(Sensors).Current
	if cur == nil || !cur.Auto {
		t.Fatalf("expected Sensors on a doctrine order, got %v", cur)
	}
	relay(t, g, Sensors, "scan")
	if cur := g.Status(Sensors).Current; cur == nil || cur.Def.Verb != "scan" || cur.Auto {
		t.Fatalf("direct order should preempt doctrine, got %v", cur)
	}
}

func relay(t *testing.T, g *Game, r Role, verb string, args ...string) {
	t.Helper()
	d := find(t, r, verb)
	v, err := ParseArgs(d.Args, args)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Relay(d, v); err != nil {
		t.Fatal(err)
	}
	for g.Status(Captain).Current != nil {
		g.Advance(1)
	}
}

func TestShipPostureAndManualStation(t *testing.T) {
	g := New(Captain, 1)
	issue(t, g, Captain, "posture", "ship", "run-silent")
	g.Advance(1)
	if g.PostureOf(EW) != "standard" {
		t.Fatal("ship posture should take 2 ticks")
	}
	g.Advance(1)
	for r, want := range map[Role]string{Helm: "economy", Engineering: "cold-running", EW: "stealth"} {
		if got := g.PostureOf(r); got != want {
			t.Errorf("%s posture %q, want %q", r, got, want)
		}
	}
	g.Advance(5)
	if !g.Ship.EMCON || g.Ship.RadiatorsDeployed {
		t.Error("run-silent should set EMCON and stow radiators")
	}

	// The player's own station never runs doctrine.
	e := New(Engineering, 1)
	e.Ship.CoolantT = 1080
	e.Advance(5)
	for _, l := range e.Log() {
		if strings.HasPrefix(l.Text, "ENG (") {
			t.Errorf("player's station acted on its own: %s", l.Text)
		}
	}
	if e.PostureOf(Engineering) != "" || !strings.Contains(fmt.Sprint(e.DoctrineLines(Engineering)), "manned by you") {
		t.Error("player's station should show as manned")
	}
}
