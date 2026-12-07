package game

import (
	"strings"
	"testing"
)

func TestObjectivesAreWellFormed(t *testing.T) {
	g := New(Captain, 1)
	for _, o := range Objectives() {
		for r, rules := range o.Rules {
			for _, rule := range rules {
				_ = rule.String()
				line := strings.ReplaceAll(rule.Do, "{worst-damage}", "drive")
				line = strings.ReplaceAll(line, "{reactor-needed}", "50")
				if _, _, err := resolve(g, r, line); err != nil {
					t.Errorf("%s/%s: %q: %v", o.Name, r.Short(), rule.Do, err)
				}
				if rule.Tell != "" {
					if to, _, ok := strings.Cut(rule.Tell, ":"); !ok {
						t.Errorf("%s: Tell %q needs station:message", o.Name, rule.Tell)
					} else if _, err := ParseStation(to); err != nil {
						t.Errorf("%s: Tell %q: %v", o.Name, rule.Tell, err)
					}
				}
			}
		}
	}
}

func TestPipelineValidation(t *testing.T) {
	g := New(Captain, 1)
	for _, c := range []struct{ obj, pipe, want string }{
		{"find", "sens|ew", ""},
		{"attack", "sens | tac | helm", ""},
		{"att", "tac", ""},
		{"find", "helm", "no part"},
		{"attack", "sens|ew", "needs tac"},
		{"evade", "helm|helm", "twice"},
		{"warp", "helm", "no objective"},
		{"hide", "bridge", "not a station"},
	} {
		_, _, err := g.checkJob(c.obj, c.pipe)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%s %s: %v", c.pipe, c.obj, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%s %s: got %v, want %q", c.pipe, c.obj, err, c.want)
		}
	}
}

func TestJobsLinkAndEnd(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 7)
	issue(t, g, Captain, "task", "find", "sens|ew")
	g.Advance(1)
	if len(g.Jobs()) != 1 || g.JobOf(EW) == nil {
		t.Fatal("job should start after the captain's tick")
	}
	g.Advance(1)
	if g.Ship.SensorFusion != 2 {
		t.Error("sens + ew find should fuse sensors")
	}
	// A new job takes Sensors; find keeps EW, which can still carry it.
	issue(t, g, Captain, "task", "attack", "sens|tac|helm")
	g.Advance(3) // 2 ticks for a 3-station task, then links update
	if j := g.JobOf(Sensors); j == nil || j.Objective.Name != "attack" {
		t.Fatal("Sensors should move to the attack job")
	}
	if g.Ship.SensorFusion != 1 {
		t.Error("fusion needs both Sensors and EW on find")
	}
	// sens → tac link keeps fire control fed without hand-offs.
	for i := 0; i < 15 && g.Ship.FCTrack == nil; i++ {
		g.Advance(1)
	}
	if g.Ship.FCTrack == nil {
		t.Fatal("the link should feed fire control once Sensors has a track")
	}
	issue(t, g, Captain, "break", "all")
	g.Advance(1)
	if len(g.Jobs()) != 0 {
		t.Fatal("break all")
	}
}

// The point of the change: a captain who sets objectives beats one who
// doesn't, and helm + tac together beat tac alone.
func TestAttackObjectiveFights(t *testing.T) {
	wins := map[string]int{}
	for seed := uint64(1); seed <= 12; seed++ {
		for _, plan := range []string{"none", "tac", "sens|tac|helm"} {
			g, _ := NewScenario("picket", Captain, seed)
			g.WeaponsFree = true
			if plan != "none" {
				issue(t, g, Captain, "task", "attack", plan)
			}
			g.Advance(90)
			if g.Outcome == Victory {
				wins[plan]++
			}
		}
	}
	t.Logf("wins of 12: %v", wins)
	if wins["sens|tac|helm"] <= wins["none"] {
		t.Errorf("an attack job should win more than doing nothing: %v", wins)
	}
}

func TestMannedStationGetsCues(t *testing.T) {
	g, _ := NewScenario("picket", Tactical, 7)
	g.WeaponsFree = true
	g.startJob(objectives[1], []Role{Sensors, Tactical, Helm})
	g.Advance(30)
	cues := 0
	for _, e := range g.Log() {
		if strings.Contains(e.Text, "→ you:") {
			cues++
		}
	}
	if cues == 0 {
		t.Error("the player at Tactical should get cues from the attack job")
	}
}
