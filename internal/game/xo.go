package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// The executive officer (XO) frames the captain's decisions (design §4.9).
// The encounter moves through phases, judged only from our knowledge. When
// the phase changes, execute stops and the XO offers a few options: each is
// a set of real commands plus what to expect from them, so choosing one
// teaches the command language. Typing the number runs the commands.

// Phase is where the encounter stands, as far as we can tell.
type Phase int

const (
	PhaseSearch Phase = iota
	PhaseContact
	PhaseClosing
	PhaseEngaged
	PhaseDamaged
	PhaseWithdrawing
)

var phaseNames = [...]string{"SEARCH", "CONTACT", "CLOSING", "ENGAGED", "DAMAGED", "WITHDRAWING"}

func (p Phase) String() string { return phaseNames[p] }

// XOOption is one choice the XO offers.
type XOOption struct {
	Title    string
	Commands string // what typing the number runs
	Expect   string // predicted effect, from our knowledge
}

// xoState tracks the phase and the options on offer.
type xoState struct {
	phase     Phase
	candidate Phase
	since     int // ticks the candidate has held
	situation string
	options   []XOOption
	asked     int // tick the current options were offered
}

// Phase is the current phase.
func (g *Game) Phase() Phase { return g.xo.phase }

// XOOptions are the options on offer (captain only).
func (g *Game) XOOptions() []XOOption { return g.xo.options }

// XOSituation is the XO's one-line summary.
func (g *Game) XOSituation() string { return g.xo.situation }

// judgePhase reads the situation from station knowledge only.
func (g *Game) judgePhase() Phase {
	s := g.Ship
	id, tr := g.primaryContact()
	inbound, _ := g.inboundMissiles()
	lock := id >= 0 && g.intel.emissions[id].FCLockOnUs
	if s.Hull <= 50 && (tr != nil || inbound > 0) {
		return PhaseDamaged
	}
	if tr == nil {
		if inbound > 0 {
			return PhaseEngaged
		}
		return PhaseSearch
	}
	rng := tr.Pos.Dist(s.Pos)
	closing := closingSpeed(g)
	engagedBefore := g.xo.phase >= PhaseEngaged
	switch {
	case inbound > 0 || lock || rng < 150e3:
		return PhaseEngaged
	case engagedBefore && closing < -100 && rng > 150e3:
		return PhaseWithdrawing
	case engagedBefore && rng < 300e3:
		return PhaseEngaged
	case rng < 320e3 || closing > 0 && (rng-assumedMissileRange)/closing/sim.Dt < 6:
		return PhaseClosing
	}
	return PhaseContact
}

// updateXO runs every tick: phase changes produce a decision point. A move
// to a more serious phase is immediate; a move back must hold 3 ticks.
func (g *Game) updateXO() {
	if g.Over() {
		return
	}
	cand := g.judgePhase()
	if cand == g.xo.phase {
		g.xo.since = 0
		g.xo.situation = g.situationLine()
		return
	}
	if cand != g.xo.candidate {
		g.xo.candidate, g.xo.since = cand, 0
	}
	g.xo.since++
	if cand < g.xo.phase && cand != PhaseWithdrawing && g.xo.since < 3 {
		return
	}
	g.xo.phase = cand
	g.offerOptions(true)
}

// offerOptions builds the options for the current phase; announce logs a
// decision point (a warning, so execute stops there).
func (g *Game) offerOptions(announce bool) {
	g.xo.situation = g.situationLine()
	g.xo.options = g.optionsFor(g.xo.phase)
	g.xo.asked = g.Tick
	if !announce || g.Role != Captain {
		return
	}
	g.logf(Captain, Warning, "XO: %s %s. Your call:", g.xo.phase, g.xo.situation)
	for i, o := range g.xo.options {
		g.logf(Captain, Info, "  %d  %-9s %s", i+1, o.Title, o.Commands)
		g.logf(Captain, Info, "     %-9s → %s", "", o.Expect)
	}
	g.logf(Captain, Info, "  Type a number, your own orders, or x to carry on (forecast shows what happens).")
}

// situationLine is the XO's one-line read of the contact.
func (g *Game) situationLine() string {
	id, tr := g.primaryContact()
	inbound, nearest := g.inboundMissiles()
	var parts []string
	if tr == nil {
		parts = append(parts, "no contact held")
	} else {
		c := closingSpeed(g)
		dir := "closing"
		if c < 0 {
			dir = "opening"
		}
		parts = append(parts, fmt.Sprintf("%s at %s, %s %.0f m/s", Designation(id), fmtDist(tr.Pos.Dist(g.Ship.Pos)), dir, math.Abs(c)))
		if g.intel.emissions[id].FCLockOnUs {
			parts = append(parts, "its fire control is on us")
		}
	}
	if inbound > 0 {
		parts = append(parts, fmt.Sprintf("%d missile(s) inbound at %s", inbound, fmtDist(nearest)))
	}
	parts = append(parts, fmt.Sprintf("hull %.0f%%", g.Ship.Hull))
	return strings.Join(parts, "; ")
}

func (g *Game) running(objective string) *Job {
	for _, j := range g.jobs {
		if j.Objective.Name == objective {
			return j
		}
	}
	return nil
}

// optionsFor lists the XO's options for a phase, each with an expectation
// computed from what we know. Options already in effect are left out.
func (g *Game) optionsFor(p Phase) []XOOption {
	var out []XOOption
	add := func(o XOOption, skip bool) {
		if !skip && len(out) < 4 {
			out = append(out, o)
		}
	}
	engage := g.engageOption()
	find := XOOption{"Find", "sens | ew find", g.findExpect()}
	hide := XOOption{"Go dark", "eng | ew | helm hide", g.hideExpect()}
	evade := XOOption{"Evade", "ew | helm evade", g.evadeExpect()}
	attacking := g.running("attack") != nil
	wire := XOOption{"Wire links", "link ew > sens; link sens > tac",
		"standing for the mission, no job needed: Sensors hears with EW's bearings (passive ×2), fire control always has Sensors' track"}
	wired := g.linked(EW, Sensors) && g.linked(Sensors, Tactical) || g.linked(EW, Helm)
	switch p {
	case PhaseSearch:
		add(find, g.running("find") != nil)
		add(wire, wired)
		add(XOOption{"Radar", "@sens active on", fmt.Sprintf("radar sees a ship to ~240 km, but we can be seen to ~%s while it is on", fmtDist(g.detectAs(func(c *sim.Ship) { c.SensorsActive = true })))}, g.Ship.SensorsActive)
		add(hide, g.running("hide") != nil)
	case PhaseContact:
		add(engage, attacking)
		add(find, g.running("find") != nil)
		add(wire, wired)
		add(hide, g.running("hide") != nil)
		add(XOOption{"Defend", "posture ship defense", "officers jink when threatened, keep PD armed and jam when targeted; nobody attacks"}, false)
	case PhaseClosing:
		add(engage, attacking)
		add(evade, g.running("evade") != nil)
		add(hide, g.running("hide") != nil)
	case PhaseEngaged:
		add(engage, attacking)
		add(evade, g.running("evade") != nil)
		if !g.WeaponsFree && attacking {
			add(XOOption{"Free guns", "@tac roe free", "the attack job starts firing at Pk ≥ 40%"}, false)
		}
		add(XOOption{"Defend", "posture ship defense", "PD always armed, jam when targeted, jink when threatened"}, false)
	case PhaseDamaged:
		add(evade, g.running("evade") != nil)
		add(XOOption{"Repair", "posture eng damage-control", fmt.Sprintf("Engineering repairs first (worst: %s); 4 ticks, +35%% each", orNone(worstDamage(g)))}, worstDamage(g) == "")
		add(hide, g.running("hide") != nil)
		add(engage, attacking)
	case PhaseWithdrawing:
		add(XOOption{"Let it go", "break attack; posture ship routine", "it is leaving: if it passes 500 km from the beacon, the mission is ours"}, !attacking)
		add(XOOption{"Pursue", "sens | tac | helm attack", "keep shooting while it runs; Helm turns back at 450 km from the beacon"}, attacking)
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// jobFirePk is the Pk at which the attack job fires.
const jobFirePk = 0.4

// lockedSigma is the track quality Tactical can expect from a fire-control
// lock at range r (from the radar equation, with filter lag), used for
// "when could we shoot" estimates.
func lockedSigma(r float64) (pos, vel float64) {
	snr := sim.ActiveSNR(r, 1, 0) * sim.FCRadarGain
	return math.Max(3, 1.5*sim.ActiveSigma(r, snr)), 3 + r/30e3
}

// engageOption: free the guns if needed and attack with the full pipe. The
// expectation says when each weapon comes into play, judged from our track.
func (g *Game) engageOption() XOOption {
	cmds := "sens | tac | helm attack"
	if !g.WeaponsFree {
		cmds = "@tac roe free; " + cmds
	}
	_, tr := g.primaryContact()
	if tr == nil {
		return XOOption{"Engage", cmds, "Sensors feeds Tactical; Helm closes and steadies for shots"}
	}
	rng := tr.Pos.Dist(g.Ship.Pos)
	closing := math.Max(300, closingSpeed(g))
	when := func(r float64) string {
		if rng <= r {
			return "now"
		}
		return "in ~" + fmtTicks(int(math.Ceil((rng-r)/closing/sim.Dt)))
	}
	var parts []string
	if g.Ship.Missiles > 0 {
		parts = append(parts, fmt.Sprintf("missiles inside %s (%s)", fmtDist(assumedMissileRange), when(assumedMissileRange)))
	}
	if gr := g.gunRange(tr); gr > 0 {
		parts = append(parts, fmt.Sprintf("guns at Pk ≥ %s inside ~%s with a lock, steady (%s)", fmtPct(jobFirePk), fmtDist(gr), when(gr)))
	}
	if len(parts) == 0 {
		parts = append(parts, "Helm closes; Tactical fires when it has a solution")
	}
	return XOOption{"Engage", cmds, strings.Join(parts, "; ") + ". It will likely shoot back"}
}

// gunRange is the longest range at which Tactical, with a locked track and
// a steady ship, would expect Pk ≥ jobFirePk (0 if none under 250 km).
func (g *Game) gunRange(tr *sim.Track) float64 {
	for r := 250e3; r >= 10e3; r -= 5e3 {
		if g.pkFrom(tr.WithSigma(lockedSigma(r)), r, true) >= jobFirePk {
			return r
		}
	}
	return 0
}

// pkFrom is Tactical's Pk estimate on track tr moved to range rng, from a
// steady or (as now) moving ship.
func (g *Game) pkFrom(tr *sim.Track, rng float64, steady bool) float64 {
	hyp := tr.Clone()
	dir := tr.Pos.Sub(g.Ship.Pos).Norm()
	hyp.Pos = g.Ship.Pos.Add(dir.Scale(rng))
	c := *g.Ship
	if steady {
		c.Throttle, c.Evasive = 0, false
	}
	pk, _ := sim.EstimatePk(&c, hyp, c.Spec.Radius, 0.5)
	return pk
}

// detectAs is EW's detectability estimate for a changed copy of our ship.
func (g *Game) detectAs(change func(c *sim.Ship)) float64 {
	c := *g.Ship
	change(&c)
	return detectionRange(&c)
}

func (g *Game) findExpect() string {
	now := math.Sqrt(2) // fusion doubles SNR: range ×√2
	return fmt.Sprintf("passive reach ×%.1f; Sensors analyzes once the track is under ±10 km; we stay silent", now)
}

func (g *Game) hideExpect() string {
	s := g.Ship
	now := detectionRange(s)
	dark := g.detectAs(func(c *sim.Ship) {
		c.RadiatorsDeployed, c.EMCON, c.SensorsActive, c.Jamming, c.Throttle = false, true, false, false, 0
		c.ThrustFrac = 0
	})
	clock := ""
	if n := ticksTo(s.ProjectThermal(0.25, false, 120), sim.TempDamage); n > 0 {
		clock = fmt.Sprintf("; heat clock ~%s before we must vent", fmtTicks(n))
	}
	exp := fmt.Sprintf("seen to ~%s now, ~%s dark (radiators take 2 ticks)%s", fmtDist(now), fmtDist(dark), clock)
	if _, tr := g.primaryContact(); tr != nil {
		exp += fmt.Sprintf("; contact is at %s", fmtDist(tr.Pos.Dist(s.Pos)))
	}
	return exp
}

func (g *Game) evadeExpect() string {
	s := g.Ship
	flow := s.Spec.MaxThrust / (s.Spec.Isp * sim.G0) * sim.Dt * s.Spec.LateralFrac * 0.75
	return fmt.Sprintf("jinks on EW's warnings: their slugs mostly miss beyond ~100 km; ~%.1f t fuel per tick jinking (%.0f%% left)", flow/1e3, 100*s.Fuel/s.Spec.FuelMax)
}

// ChooseOption returns the commands for option n (1-based) and logs the
// choice with its expectation, so the outcome can be compared.
func (g *Game) ChooseOption(n int) (string, error) {
	if n < 1 || n > len(g.xo.options) {
		if len(g.xo.options) == 0 {
			return "", fmt.Errorf("no options on offer; type xo for the XO's read")
		}
		return "", fmt.Errorf("pick 1-%d (xo lists them)", len(g.xo.options))
	}
	o := g.xo.options[n-1]
	g.logf(Captain, Info, "XO: %s. Expect: %s.", o.Title, strings.TrimSuffix(o.Expect, "."))
	return o.Commands, nil
}

// XOLines is the XO's full read for the xo command and panes.
func (g *Game) XOLines() []string {
	if g.xo.situation == "" {
		g.xo.situation = g.situationLine()
	}
	out := []string{fmt.Sprintf("PHASE %s: %s", g.xo.phase, g.xo.situation)}
	if g.Role != Captain {
		return append(out, "The captain decides; your console and the forecast show your part.")
	}
	if len(g.xo.options) == 0 {
		return append(out, "No decision pending.")
	}
	for i, o := range g.xo.options {
		out = append(out, fmt.Sprintf("%d %-9s %s", i+1, o.Title, o.Commands), fmt.Sprintf("  → %s", o.Expect))
	}
	return out
}
