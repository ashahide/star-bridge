package game

import (
	"fmt"

	"github.com/ashahide/star-bridge/internal/sim"
)

// TickSeconds is the simulated time per tick (the sim's Dt).
const TickSeconds = int(sim.Dt)

// ReportInterval is how often stations report on their own (ticks).
const ReportInterval = 3

// Alert is the ship's alert condition (design §4.1).
type Alert int

const (
	Green Alert = iota
	Yellow
	Red
)

func (a Alert) String() string { return [...]string{"GREEN", "YELLOW", "RED"}[a] }

// durationScale multiplies crew-bound order durations.
func (a Alert) durationScale() float64 { return [...]float64{1.25, 1, 0.75}[a] }

// readinessLoad is the extra power drawn by systems held hot.
func (a Alert) readinessLoad() float64 { return [...]float64{0, 10e6, 25e6}[a] }

// fatigueRate is fatigue gained (or lost) per tick.
func (a Alert) fatigueRate() float64 { return [...]float64{-0.8, 0.3, 1.0}[a] }

// Level grades log entries and reports.
type Level int

const (
	Info Level = iota
	Caution
	Warning
	Critical
)

func (l Level) String() string { return [...]string{"info", "caution", "warning", "critical"}[l] }

// Symbol is a one-character status marker for boards.
func (l Level) Symbol() string { return [...]string{"●", "▲", "▲", "■"}[l] }

// LogEntry is one line of the ship's log.
type LogEntry struct {
	Tick   int
	Source Role
	Level  Level
	Text   string
	// Routine marks officers' doctrine actions: the bridge log hides them
	// unless chatter is on (they stay in the log and the crew panel).
	Routine bool
}

// Outcome is how the mission ended.
type Outcome int

const (
	Ongoing Outcome = iota
	Victory
	Defeat
)

// Game is the decision layer around one sim.World. It owns who knows what:
// station views, reports and answers are built only from each station's
// knowledge, never handed raw truth.
type Game struct {
	// OnTick, if set, runs at the end of every tick (the shell uses it to
	// snapshot panes for pane history).
	OnTick func()

	Role      Role
	Seed      uint64
	ShipName  string
	Scenario  string
	Tick      int
	TickLimit int

	World *sim.World
	Ship  *sim.Ship // the player's ship

	Alert       Alert
	WeaponsFree bool
	Fatigue     float64 // 0..100

	Outcome     Outcome
	OutcomeText string

	stations [NumRoles]*station
	reports  [NumRoles]Report
	intel    intel

	log     []LogEntry
	unread  int // entries not yet drained by the UI
	history History

	jobs    []*Job // running objectives
	nextJob int
	ruleJob *Job // job whose rules are being evaluated (membership metrics)
	xo      xoState
	links   []*LinkKind // standing links

	lastContact int // last tick Sensors held a contact
	lastScan    int // last tick Sensors pulsed

	viewCols, viewRows int // size hint for map panels (0: default)

	scenario     *Scenario
	enemies      []*enemyAI
	Beacon       *sim.Body // patrol beacon (nil if the scenario has none)
	beaconDist   float64
	outsideTicks int // consecutive ticks outside the patrol zone
	stats        stats
}

// New creates a sandbox game (the training scenario) for role and seed.
func New(role Role, seed uint64) *Game {
	g, _ := NewScenario(sandbox.Slug, role, seed)
	return g
}

// NewScenario creates a game of the named scenario for role and seed.
func NewScenario(slug string, role Role, seed uint64) (*Game, error) {
	sc, err := FindScenario(slug)
	if err != nil {
		return nil, err
	}
	g := &Game{
		Role: role, Seed: seed, Scenario: sc.Title, scenario: sc,
		TickLimit: sc.TickLimit, World: sim.NewWorld(seed), Alert: Yellow,
		lastContact: -1000, lastScan: -1000,
	}
	sc.Setup(g)
	g.ShipName = g.Ship.Name
	for r := range g.stations {
		g.stations[r] = &station{held: map[string]bool{}}
		if ps := postures[Role(r)]; len(ps) > 0 {
			g.stations[r].posture = ps[0].Name
		}
	}
	g.intel.init()
	g.Ship.ReadinessLoad = g.Alert.readinessLoad()
	if g.Beacon != nil {
		g.beaconDist = g.Ship.Pos.Dist(g.BeaconPos())
	}
	g.logf(Captain, Info, "%s on station. All stations report ready.", g.Ship.Name)
	if role != Captain {
		// No captain to free weapons yet (AI captain is M7): standing orders.
		g.WeaponsFree = true
		g.logf(Captain, Info, "Standing orders: weapons free, use your judgment.")
	}
	g.refreshReports()
	g.history.record(g)
	g.xo.phase = g.judgePhase()
	g.offerOptions(false)
	return g, nil
}

// Over reports whether the mission has ended.
func (g *Game) Over() bool { return g.Outcome != Ongoing }

// StationRole picks the role of a station by name for commands like
// "ask eng ...". The captain is not a station you can address.
func ParseStation(s string) (Role, error) {
	r, err := ParseRole(s)
	if err != nil {
		return 0, err
	}
	if r == Captain {
		return 0, fmt.Errorf("the captain is not a station")
	}
	return r, nil
}

// --- Log -------------------------------------------------------------------

// logRoutine logs an officer's routine doctrine action.
func (g *Game) logRoutine(src Role, format string, a ...any) {
	g.logf(src, Info, format, a...)
	g.log[len(g.log)-1].Routine = true
}

func (g *Game) logf(src Role, lvl Level, format string, a ...any) {
	g.log = append(g.log, LogEntry{Tick: g.Tick, Source: src, Level: lvl, Text: fmt.Sprintf(format, a...)})
	g.unread++
}

// Log returns the whole log.
func (g *Game) Log() []LogEntry { return g.log }

// DrainLog returns entries added since the last call.
func (g *Game) DrainLog() []LogEntry {
	if g.unread == 0 {
		return nil
	}
	out := g.log[len(g.log)-g.unread:]
	g.unread = 0
	return out
}

// --- Time ------------------------------------------------------------------

// Advance moves the clock forward up to n ticks and returns how many
// elapsed. It stops early if the mission ends.
func (g *Game) Advance(n int) int {
	done := 0
	for ; done < n && !g.Over(); done++ {
		g.step()
	}
	return done
}

// AdvanceUntilEvent advances at least one tick and stops when a station
// becomes idle, a warning (or worse) is logged, the mission ends, or max
// ticks pass (design §2 "until event"). It returns the ticks elapsed and why
// it stopped.
func (g *Game) AdvanceUntilEvent(maxTicks int) (int, string) {
	for done := 1; ; done++ {
		before := len(g.log)
		freed := g.step()
		switch {
		case g.Over():
			return done, "mission ended"
		case len(freed) > 0:
			return done, freed[0].String() + " is free"
		}
		for _, e := range g.log[before:] {
			if e.Level >= Warning {
				return done, "warning from " + e.Source.Short()
			}
		}
		if done >= maxTicks {
			return done, fmt.Sprintf("%d ticks passed", maxTicks)
		}
	}
}

// step runs one tick: world physics, events, orders, crew, reports.
func (g *Game) step() []Role {
	g.Ship.ReadinessLoad = g.Alert.readinessLoad()
	g.runEnemies()
	g.World.Step()
	g.Tick = g.World.Tick
	g.translateEvents(g.World.DrainEvents())
	g.intel.update(g)
	if id, _ := g.primaryContact(); id >= 0 {
		g.lastContact = g.Tick
	}
	g.runLinks()
	freed := g.processOrders()
	g.runDoctrine()
	g.updateCrew()
	g.watchdogs()
	g.zoneWatch()
	if g.Tick%ReportInterval == 0 {
		g.refreshReports()
	}
	g.history.record(g)
	g.checkOutcome()
	g.updateXO()
	if g.OnTick != nil {
		g.OnTick()
	}
	return freed
}

func (g *Game) updateCrew() {
	rate := g.Alert.fatigueRate()
	if g.Ship.Satisfaction[sim.LoadLifeSupport] < 0.8 {
		rate += 1
	}
	g.Fatigue = sim.Clamp(g.Fatigue+rate, 0, 100)
}

// watchdogs log threshold crossings that stations would call out.
func (g *Game) watchdogs() {
	s := g.Ship
	prev := g.history.last()
	if prev == nil {
		return
	}
	cross := func(before, now, limit float64) bool { return before < limit && now >= limit }
	switch {
	case cross(prev.CoolantT, s.CoolantT, sim.TempDamage):
		g.logf(Engineering, Critical, "ENG: coolant %.0f K, components are taking heat damage!", s.CoolantT)
	case cross(prev.CoolantT, s.CoolantT, sim.TempWarning):
		g.logf(Engineering, Warning, "ENG: coolant %.0f K and climbing.", s.CoolantT)
	}
	if prev.Fuel > 0.2*s.Spec.FuelMax && s.Fuel <= 0.2*s.Spec.FuelMax {
		g.logf(Helm, Warning, "HELM: fuel below 20%%.")
	}
}

func (g *Game) checkOutcome() {
	if g.Over() {
		return
	}
	if g.Ship.Destroyed {
		g.Outcome, g.OutcomeText = Defeat, fmt.Sprintf("%s lost: %s.", g.Ship.Name, g.Ship.Cause)
	} else if o, text := g.scenario.Check(g); o != Ongoing {
		g.Outcome, g.OutcomeText = o, text
	} else if g.Tick >= g.TickLimit {
		g.Outcome, g.OutcomeText = Victory, g.scenario.TimeUp
	} else {
		return
	}
	lvl := Info
	if g.Outcome == Defeat {
		lvl = Critical
	}
	g.logf(Captain, lvl, "MISSION END: %s", g.OutcomeText)
	for _, l := range g.Debrief() {
		g.logf(Captain, Info, "%s", l)
	}
}

// Briefing is the scenario briefing (design §6).
func (g *Game) Briefing() []string {
	out := []string{fmt.Sprintf("%s, %s. You are %s.", g.Scenario, g.ShipName, g.Role)}
	out = append(out, g.scenario.Briefing...)
	return append(out, fmt.Sprintf("Mission clock: %s (%d s each).", fmtTicks(g.TickLimit), TickSeconds))
}
