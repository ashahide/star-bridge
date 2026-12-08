package game

import (
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ashahide/star-bridge/internal/sim"
)

func find(t *testing.T, r Role, verb string) *OrderDef {
	t.Helper()
	for _, d := range OrdersFor(r) {
		if d.Verb == verb {
			return d
		}
	}
	t.Fatalf("no %s order %q", r, verb)
	return nil
}

func issue(t *testing.T, g *Game, r Role, verb string, args ...string) string {
	t.Helper()
	d := find(t, r, verb)
	v, err := ParseArgs(d.Args, args)
	if err != nil {
		t.Fatal(err)
	}
	msg, err := g.Issue(d, v)
	if err != nil {
		t.Fatalf("%s %v: %v", verb, args, err)
	}
	return msg
}

func TestEveryStationHasOrdersAndPanels(t *testing.T) {
	for r := Role(0); r < NumRoles; r++ {
		if len(OrdersFor(r)) == 0 {
			t.Errorf("%s has no orders", r)
		}
		if len(PanelsFor(r)) == 0 {
			t.Errorf("%s has no panels", r)
		}
	}
}

func TestParseArgs(t *testing.T) {
	d := find(t, Engineering, "radiators")
	v, err := ParseArgs(d.Args, []string{"dep"})
	if err != nil || v[0].S != "deploy" {
		t.Fatalf("prefix enum: %v %v", v, err)
	}
	f := find(t, Tactical, "fire")
	if v, _ := ParseArgs(f.Args, nil); v[0].N != 1 {
		t.Errorf("default slugs = %v", v[0].N)
	}
	if _, err := ParseArgs(f.Args, []string{"2.5"}); err == nil {
		t.Error("fractional slugs accepted")
	}
	if _, err := ParseArgs(f.Args, []string{"1", "2"}); err == nil {
		t.Error("extra args accepted")
	}
	h := find(t, Helm, "heading")
	if v, err := ParseArgs(h.Args, []string{"270deg"}); err != nil || v[0].N != 270 {
		t.Errorf("unit suffix: %v %v", v, err)
	}
}

func TestAlertScalesCrewDurations(t *testing.T) {
	g := New(Captain, 1)
	repair := find(t, Engineering, "repair")
	for a, want := range map[Alert]int{Green: 5, Yellow: 4, Red: 3} {
		g.Alert = a
		if got := g.duration(repair, nil); got != want {
			t.Errorf("repair at %s = %d ticks, want %d", a, got, want)
		}
	}
	// Physics durations ignore alert: 90° at 3°/s = 3 ticks.
	h := find(t, Helm, "heading")
	g.Ship.Heading = sim.FromCompassDeg(0)
	for _, a := range []Alert{Green, Red} {
		g.Alert = a
		if got := g.duration(h, []Value{{N: 90}}); got != 3 {
			t.Errorf("90° turn at %s = %d ticks", a, got)
		}
	}
}

func TestQueueLimitAndOrder(t *testing.T) {
	g := New(Engineering, 1)
	issue(t, g, Engineering, "reactor", "50")
	for range MaxQueue {
		issue(t, g, Engineering, "flush")
	}
	d := find(t, Engineering, "priority")
	v, _ := ParseArgs(d.Args, []string{"weapons"})
	if _, err := g.Issue(d, v); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
	// Queued orders re-check on start: only 3 flushes exist, all succeed.
	g.Advance(5)
	if g.Ship.Flushes != 0 {
		t.Errorf("flushes left %d", g.Ship.Flushes)
	}
}

func TestTurnCompletesOnPhysics(t *testing.T) {
	g := New(Helm, 1)
	msg := issue(t, g, Helm, "heading", "270") // from 000: 90° left, 3 ticks
	if !strings.Contains(msg, "3 ticks") {
		t.Fatalf("ack = %q", msg)
	}
	g.Advance(3)
	if g.Status(Helm).Current != nil {
		t.Fatal("helm still busy after the turn")
	}
	if d := math.Abs(sim.WrapAngle(g.Ship.Heading - sim.FromCompassDeg(270))); d > 1e-9 {
		t.Errorf("heading off by %v rad", d)
	}
}

func TestWeaponsNeedROEAndTrack(t *testing.T) {
	g := New(Captain, 1)
	fire := find(t, Tactical, "fire")
	v, _ := ParseArgs(fire.Args, nil)
	if err := g.Check(fire, v); !errors.Is(err, errWeaponsHold) {
		t.Fatalf("want weapons hold, got %v", err)
	}
	g.WeaponsFree = true
	if err := g.Check(fire, v); !errors.Is(err, sim.ErrNoFCTrack) {
		t.Fatalf("want no FC track, got %v", err)
	}
}

func TestDetectHandoffLockFire(t *testing.T) {
	g := New(Tactical, 3) // non-captain: weapons free by standing orders
	g.Ship.Charging = true
	// Wait for Sensors to pick up the contact passively.
	for g.Tick < 60 && len(g.contactIDs()) == 0 {
		g.Advance(1)
	}
	if len(g.contactIDs()) == 0 {
		t.Fatal("never detected the contact")
	}
	issue(t, g, Sensors, "active", "on")
	g.Advance(4)
	issue(t, g, Sensors, "handoff")
	g.Advance(1)
	if g.Ship.FCTrack == nil {
		t.Fatal("hand-off did not reach Tactical")
	}
	issue(t, g, Tactical, "lock")
	g.Advance(3)
	pk, _ := g.tacticalPk()
	if pk <= 0 {
		t.Fatalf("no firing solution after lock (Pk %v)", pk)
	}
	issue(t, g, Tactical, "fire", "2")
	found := false
	for _, e := range g.Log() {
		if strings.Contains(e.Text, "slug") {
			found = true
		}
	}
	if !found {
		t.Fatal("no slug result logged")
	}
}

func TestCaptainSeesReportsNotTruth(t *testing.T) {
	g := New(Captain, 1)
	before := g.Report(Engineering)
	g.Ship.ReactorSet = 1
	g.Advance(1) // tick 1: no scheduled report
	if r := g.Report(Engineering); r.Tick != before.Tick || r.Headline != before.Headline {
		t.Fatal("report changed before the reporting interval")
	}
	g.Advance(ReportInterval - 1)
	if g.Report(Engineering).Tick != ReportInterval {
		t.Fatalf("report not refreshed on interval: T+%d", g.Report(Engineering).Tick)
	}
}

func TestAdvanceUntilEventStopsWhenFree(t *testing.T) {
	g := New(Engineering, 1)
	g.Advance(5) // past the initial contact detection, which also stops `next`
	issue(t, g, Engineering, "radiators", "stow")
	n, why := g.AdvanceUntilEvent(10)
	if n != 2 || !strings.Contains(why, "Engineering") {
		t.Fatalf("stopped after %d: %s", n, why)
	}
}

func TestScramAndRestart(t *testing.T) {
	g := New(Engineering, 1)
	g.Ship.CoolantT = sim.TempScram + 10
	g.Ship.RadiatorsDeployed = false
	g.Advance(1)
	g.Ship.RadiatorsDeployed = true // then let it cool
	if !g.Ship.Scrammed {
		t.Fatal("no SCRAM")
	}
	restart := find(t, Engineering, "restart")
	if err := g.Check(restart, nil); err == nil {
		t.Fatal("restart allowed while hot")
	}
	for g.Ship.CoolantT >= sim.TempWarning && g.Tick < 80 {
		g.Advance(1)
	}
	issue(t, g, Engineering, "restart")
	g.Advance(4)
	if g.Ship.Scrammed || g.Ship.ReactorSet != 0.2 {
		t.Fatalf("restart failed: scrammed=%v set=%v", g.Ship.Scrammed, g.Ship.ReactorSet)
	}
}

func TestMissionEnds(t *testing.T) {
	g := New(Captain, 1)
	g.Advance(1000)
	if !g.Over() || g.Tick != g.TickLimit {
		t.Fatalf("over=%v tick=%d", g.Over(), g.Tick)
	}
	if d := find(t, Engineering, "flush"); g.Check(d, nil) == nil {
		t.Fatal("orders accepted after the mission ended")
	}
}

func TestDeterministicReplay(t *testing.T) {
	run := func() string {
		g := New(Sensors, 77)
		issue(t, g, Sensors, "active", "on")
		g.Advance(20)
		var b strings.Builder
		for _, e := range g.Log() {
			b.WriteString(e.Text)
		}
		return b.String()
	}
	first, second := run(), run()
	if first != second {
		t.Fatal("same seed and orders gave different logs")
	}
}
