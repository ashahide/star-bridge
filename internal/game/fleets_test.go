package game

import (
	"regexp"
	"strings"
	"testing"
)

func TestFleetCatalog(t *testing.T) {
	for _, f := range []Faction{UEN, Hive} {
		seen := map[string]bool{}
		inService := 0
		for _, c := range f.Classes {
			if c.Name == "" || c.Type == "" || c.Meaning == "" || c.Role == "" {
				t.Errorf("%s: incomplete class %+v", f.Name, c)
			}
			if seen[c.Name] {
				t.Errorf("%s: class %s twice", f.Name, c.Name)
			}
			seen[c.Name] = true
			if c.InService {
				inService++
				if c.Type != "frigate" {
					t.Errorf("%s: the class in service must be the frigate the game flies, not %s", f.Name, c.Type)
				}
			}
		}
		if inService != 1 {
			t.Errorf("%s: %d classes in service, want 1", f.Name, inService)
		}
		for _, n := range f.Names {
			if seen[n] {
				t.Errorf("%s: name %s twice (or also a class)", f.Name, n)
			}
			seen[n] = true
		}
	}
	for _, c := range UEN.Classes {
		if !strings.HasPrefix(c.Meaning, "Latin") {
			t.Errorf("UEN class %s: names are Latin, meaning should say so: %q", c.Name, c.Meaning)
		}
	}
	if len(UEN.Names) < 12 || len(Hive.Names) != 0 {
		t.Error("the UEN names its ships; the Hive goes by hull number")
	}
}

func TestShipNames(t *testing.T) {
	player := regexp.MustCompile(`^UEN [A-Z][a-z]+$`)
	enemy := regexp.MustCompile(`^Hornet \d\d$`)
	names := map[string]bool{}
	for seed := range uint64(200) {
		p, e := PlayerShipName(seed), EnemyShipName(seed)
		if !player.MatchString(p) || !enemy.MatchString(e) {
			t.Fatalf("seed %d: %q, %q", seed, p, e)
		}
		if p != PlayerShipName(seed) {
			t.Fatal("names must follow the seed")
		}
		names[p] = true
	}
	if len(names) < len(UEN.Names)*3/4 {
		t.Errorf("200 seeds used only %d of %d names", len(names), len(UEN.Names))
	}
	g, err := NewScenario("picket", Captain, 7)
	if err != nil {
		t.Fatal(err)
	}
	if g.ShipName != PlayerShipName(7) {
		t.Errorf("ship is %q, want %q", g.ShipName, PlayerShipName(7))
	}
}
