package game

import (
	"strings"
	"testing"
)

func TestParseLink(t *testing.T) {
	for in, want := range map[string]string{"sens>tac": "sens>tac", "sensors > tactical": "sens>tac", "ew-helm": "ew>helm"} {
		k, err := parseLink(in)
		if err != nil || k.Name() != want {
			t.Errorf("%q → %v %v", in, k, err)
		}
	}
	for _, bad := range []string{"tac>sens", "capt>tac", "sens"} {
		if _, err := parseLink(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestLinkReplacesClash(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	issue(t, g, Captain, "link", "ew>sens")
	g.Advance(1)
	issue(t, g, Captain, "link", "ew>helm") // EW feeds one station
	g.Advance(1)
	if g.linked(EW, Sensors) || !g.linked(EW, Helm) {
		t.Fatalf("links: %v", g.LinkLines())
	}
	issue(t, g, Captain, "link", "tac>helm") // Helm listens to one
	g.Advance(1)
	if g.linked(EW, Helm) || !g.linked(Tactical, Helm) {
		t.Fatalf("links: %v", g.LinkLines())
	}
	d := find(t, Captain, "link")
	if v, err := ParseArgs(d.Args, []string{"tac>helm"}); err != nil || g.Check(d, v) == nil {
		t.Error("linking twice should be refused")
	}
	issue(t, g, Captain, "unlink", "all")
	g.Advance(1)
	if len(g.Links()) != 0 {
		t.Error("unlink all")
	}
}

// A standing link works with no job: sens>tac feeds fire control, and
// ew>sens fuses the sensors.
func TestStandingDataLinks(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	issue(t, g, Captain, "link", "sens>tac")
	g.Advance(1)
	issue(t, g, Captain, "link", "ew>sens")
	g.Advance(2) // wired at the end of the first tick, fused from the next
	if g.Ship.SensorFusion != 2 {
		t.Error("ew>sens should fuse sensors")
	}
	for i := 0; i < 15 && g.Ship.FCTrack == nil; i++ {
		g.Advance(1)
	}
	if len(g.jobs) != 0 || g.Ship.FCTrack == nil {
		t.Fatalf("sens>tac should feed fire control without a job (jobs %d)", len(g.jobs))
	}
}

// ew>helm makes Helm jink on threats with no job, tagged LINK.
func TestStandingCueLink(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	issue(t, g, Captain, "link", "ew>helm")
	g.Advance(1)
	sawLink := false
	for i := 0; i < 60 && !g.Over() && !sawLink; i++ {
		for _, l := range g.Forecast() {
			if l.Tag == TagLink {
				sawLink = true
			}
		}
		g.Advance(1)
	}
	if !sawLink {
		t.Error("ew>helm never cued Helm (no LINK tag in the forecast)")
	}
	if !strings.Contains(g.outlook(), "links ew>helm") {
		t.Errorf("outlook: %s", g.outlook())
	}
}

// A player at a linked station is told what the link asks.
func TestLinkCuesPlayer(t *testing.T) {
	g, _ := NewScenario("picket", Helm, 3)
	g.links = []*LinkKind{linkKinds[2]} // ew>helm
	for i := 0; i < 60 && !g.Over(); i++ {
		g.Advance(1)
		for _, e := range g.Log() {
			if strings.Contains(e.Text, "EW → you") {
				return
			}
		}
	}
	t.Error("the Helm player never got EW's cue")
}

// Every link rule names real metrics and a real order.
func TestLinkRulesValid(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	check := func(to Role, rules []Rule) {
		for _, r := range rules {
			for _, c := range strings.Fields(r.If) {
				if _, err := parseCond(c); err != nil {
					t.Errorf("%q: %v", r.If, err)
				}
			}
			line := strings.ReplaceAll(r.Do, "{reactor-needed}", "60")
			if _, _, err := resolve(g, to, line); err != nil {
				t.Errorf("%q: %v", r.Do, err)
			}
		}
	}
	for _, k := range linkKinds {
		check(k.To, k.Rules)
	}
	check(Engineering, engTacRules)
}

// tac>helm steadies only when Tactical means to fire.
func TestTacHelmOnlyWhenFiring(t *testing.T) {
	g, _ := NewScenario("picket", Captain, 3)
	g.WeaponsFree = true
	g.links = []*LinkKind{linkKinds[0], linkKinds[3]} // sens>tac, tac>helm
	for i := 0; i < 80 && !g.Over(); i++ {
		if pl := g.plan(Helm); pl.LinkName != "" {
			t.Fatalf("T+%d Helm acts on tac>helm with no fire order: %s", g.Tick, pl.Rule.Why)
		}
		g.Advance(1)
	}
	if metrics["tac-wants"].Fn(&Game{Role: Tactical, stations: g.stations}) != 1 {
		t.Error("a player at Tactical always means to fire")
	}
}
