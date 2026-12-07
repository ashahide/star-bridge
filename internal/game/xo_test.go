package game

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func forecastText(g *Game) string { return strings.Join(g.ForecastLines(), "\n") }

func TestForecastTagsSources(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	f := forecastText(g)
	if !strings.Contains(f, "XO") || !strings.Contains(f, "No contact held") {
		t.Errorf("start forecast:\n%s", f)
	}
	if !strings.Contains(f, "[AUTO]  TAC  will charge on") {
		t.Errorf("posture actions are AUTO:\n%s", f)
	}
	relay(t, g, Engineering, "reactor", "60") // completes the relay tick
	issue(t, g, Captain, "task", "find", "sens|ew")
	f = forecastText(g)
	if !strings.Contains(f, "[YOU]   CAPT") {
		t.Errorf("the captain's own order is YOU:\n%s", f)
	}
	found := false
	for i := 0; i < 12 && !found; i++ {
		g.Advance(1)
		for _, l := range g.Forecast() {
			if strings.HasPrefix(l.Tag, "JOB") {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("stations working a job should be tagged JOB n:\n%s", forecastText(g))
	}
}

// The forecast reads our track, never the enemy's true state.
func TestForecastUsesOnlyOurKnowledge(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	g.Advance(3)
	id, tr := g.primaryContact()
	if tr == nil {
		t.Skip("no contact this seed")
	}
	// Corrupt our own track: the forecast must follow it, not the truth.
	tr.Pos = g.Ship.Pos.Add(tr.Pos.Sub(g.Ship.Pos).Norm().Scale(1000e3))
	f := forecastText(g)
	m := regexp.MustCompile(Designation(id) + `\s+~([\d,]+) km next tick`).FindStringSubmatch(f)
	km := 0
	if m != nil {
		km, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	}
	if km < 900 { // ~1,000 km from the bad track
		t.Errorf("forecast should project our (wrong) track:\n%s", f)
	}
	delete(g.Ship.Tracks, id)
	if f := forecastText(g); !strings.Contains(f, "No contact held") {
		t.Errorf("without a track there is no contact line:\n%s", f)
	}
}

func TestXODecisionPoints(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	if g.Phase() != PhaseSearch || len(g.XOOptions()) == 0 {
		t.Fatalf("start: phase %s, %d options", g.Phase(), len(g.XOOptions()))
	}
	// A phase change stops execute with the XO's call.
	_, why := g.AdvanceUntilEvent(30)
	if !strings.Contains(why, "warning") {
		t.Fatalf("execute stopped for %q", why)
	}
	seen := map[Phase]bool{g.Phase(): true}
	for i := 0; i < 60 && !g.Over(); i++ {
		g.Advance(1)
		seen[g.Phase()] = true
	}
	if !seen[PhaseContact] || !seen[PhaseEngaged] {
		t.Errorf("phases seen: %v", seen)
	}
	// Each option is real commands with an expectation.
	g2, _ := NewScenario("picket", Captain, 3)
	g2.Advance(5)
	for _, o := range g2.XOOptions() {
		if o.Commands == "" || o.Expect == "" || o.Title == "" {
			t.Errorf("incomplete option %+v", o)
		}
	}
	cmds, err := g2.ChooseOption(1)
	if err != nil || cmds == "" {
		t.Fatalf("choose: %q %v", cmds, err)
	}
	if _, err := g2.ChooseOption(9); err == nil {
		t.Error("out of range option")
	}
	// Engage's expectation names when the guns come into play.
	if o := g2.engageOption(); !strings.Contains(o.Expect, "guns at Pk") {
		t.Errorf("engage expectation: %s", o.Expect)
	}
}

// Station players get the forecast but not the captain's options.
func TestXOStationPlayer(t *testing.T) {
	g, _ := NewScenario("picket", Tactical, 3)
	g.Advance(20)
	for _, e := range g.Log() {
		if strings.Contains(e.Text, "Your call") {
			t.Fatal("station players should not get the captain's decision prompts")
		}
	}
	if !strings.Contains(forecastText(g), "TAC") {
		t.Error("forecast should show the player's own station")
	}
}
