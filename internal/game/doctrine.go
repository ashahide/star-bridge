package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Crew doctrine (design §4.7). Every station the player is not manning is
// run by an officer who, when idle, follows a posture: an ordered list of
// rules. A rule is data: a set of conditions over named metrics (all built
// from what that station knows) and an order line, e.g.
//
//	{If: "coolant>1050 !radiators", Do: "radiators deploy", Why: "coolant high"}
//
// The first rule whose conditions hold and whose order passes the normal
// checks is issued as a doctrine order, with the same costs as any other.

// Rule is one line of a posture.
type Rule struct {
	If  string // space-separated conditions, all must hold
	Do  string // order line; {name} is replaced by a parameter
	Why string // shown in the log
}

// Posture is a station's standing doctrine.
type Posture struct {
	Name    string
	Summary string
	Rules   []Rule
}

// metric is a named quantity doctrine can test. Bool metrics are 0 or 1.
type metric struct {
	Label, Not string // Not: label when false (bool metrics)
	Unit       string
	Bool       bool
	Fn         func(g *Game) float64
}

const never = 1e9

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

var metrics = map[string]metric{
	// Engineering: its own plant.
	"coolant":    {Label: "coolant", Unit: "K", Fn: func(g *Game) float64 { return g.Ship.CoolantT }},
	"heat-ticks": {Label: "ticks to heat damage", Fn: heatTicks},
	"radiators":  {Label: "radiators deployed", Not: "radiators stowed", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.RadiatorsDeployed) }},
	"reactor":    {Label: "reactor setting", Unit: "%", Fn: func(g *Game) float64 { return math.Round(g.Ship.ReactorSet * 100) }},
	"scrammed":   {Label: "reactor scrammed", Not: "reactor running", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.Scrammed) }},
	"override":   {Label: "override authorized", Not: "no override", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.Override) }},
	"reactor-short": {Label: "reactor set below demand", Not: "reactor setting covers demand", Bool: true, Fn: func(g *Game) float64 {
		n, _ := strconv.Atoi(params["reactor-needed"](g))
		return b2f(float64(n) > g.Ship.ReactorSet*100+0.5)
	}},
	"beacon-km":      {Label: "distance to beacon", Unit: "km", Fn: func(g *Game) float64 { return pick(g.Beacon != nil, g.Ship.Pos.Dist(g.BeaconPos())/1e3, 0) }},
	"beacon-closing": {Label: "closing on the beacon", Unit: "m/s", Fn: beaconClosing},
	"aim-beacon":     {Label: "bow off the beacon", Unit: "°", Fn: func(g *Game) float64 { return aimOff(g, "beacon") }},
	"closing":        {Label: "closing speed", Unit: "m/s", Fn: closingSpeed},
	"deficit":        {Label: "power deficit", Unit: "MW", Fn: func(g *Game) float64 { return math.Max(0, g.Ship.TotalDemand()-g.Ship.ReactorPe) / 1e6 }},
	"damaged":        {Label: "a subsystem damaged", Not: "no damage", Bool: true, Fn: func(g *Game) float64 { return b2f(worstDamage(g) != "") }},
	"flushes":        {Label: "coolant flushes left", Fn: func(g *Game) float64 { return float64(g.Ship.Flushes) }},

	// Tactical: its fire-control track and weapons.
	"fc-track":     {Label: "fire-control track", Not: "no fire-control track", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.FCTrack != nil && g.Ship.FCTrack.Valid) }},
	"fc-sigma":     {Label: "fire-control track error", Unit: "km", Fn: fcSigma},
	"fc-range":     {Label: "fire-control range", Unit: "km", Fn: fcRange},
	"fc-lock":      {Label: "FC radar locked", Not: "FC radar off", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.FCLock) }},
	"pk":           {Label: "estimated Pk", Unit: "%", Fn: func(g *Game) float64 { pk, _ := g.tacticalPk(); return math.Round(pk * 100) }},
	"slugs":        {Label: "slugs ready", Fn: func(g *Game) float64 { return math.Floor(g.Ship.CapE / g.Ship.Spec.ShotEnergy) }},
	"charging":     {Label: "capacitors charging", Not: "capacitors not charging", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.Charging) }},
	"pd":           {Label: "point defense armed", Not: "point defense safe", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.PDArmed) }},
	"magazine":     {Label: "missiles in magazine", Fn: func(g *Game) float64 { return float64(g.Ship.Missiles) }},
	"missiles-out": {Label: "our missiles in flight", Fn: missilesOut},

	// Sensors: its master track.
	"contact":     {Label: "contact tracked", Not: "no contact", Bool: true, Fn: func(g *Game) float64 { id, _ := g.primaryContact(); return b2f(id >= 0) }},
	"range":       {Label: "contact range", Unit: "km", Fn: contactRange},
	"sigma":       {Label: "track error", Unit: "km", Fn: trackSigma},
	"active":      {Label: "active radar on", Not: "radar passive", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.SensorsActive) }},
	"analyzed":    {Label: "contact analyzed", Not: "contact not analyzed", Bool: true, Fn: analyzed},
	"lost":        {Label: "contact recently lost", Not: "contact not lost", Bool: true, Fn: lostContact},
	"since-scan":  {Label: "ticks since our last scan", Fn: func(g *Game) float64 { return float64(g.Tick - g.lastScan) }},
	"handoff-due": {Label: "fire control needs a fresh track", Not: "fire control track is fresh", Bool: true, Fn: handoffDue},

	// EW: emissions and our countermeasures.
	"emcon":        {Label: "EMCON", Not: "no EMCON", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.EMCON) }},
	"jamming":      {Label: "we are jamming", Not: "not jamming", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.Jamming) }},
	"eccm":         {Label: "ECCM on", Not: "ECCM off", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.ECCM) }},
	"jammed":       {Label: "enemy jamming heard", Not: "no enemy jamming", Bool: true, Fn: func(g *Game) float64 { return b2f(g.heard(func(e emissions) bool { return e.Jamming })) }},
	"locked-on":    {Label: "enemy FC lock on us", Not: "no enemy FC lock", Bool: true, Fn: func(g *Game) float64 { return b2f(g.heard(func(e emissions) bool { return e.FCLockOnUs })) }},
	"targeted":     {Label: "enemy radar or lock on us", Not: "not targeted", Bool: true, Fn: func(g *Game) float64 { return b2f(g.heard(func(e emissions) bool { return e.FCLockOnUs || e.Radar })) }},
	"decoys":       {Label: "decoys left", Fn: func(g *Game) float64 { return float64(g.Ship.Decoys) }},
	"decoys-out":   {Label: "our decoys out", Fn: decoysOut},
	"signal-age":   {Label: "ticks since signal analysis", Fn: signalAge},
	"inbound":      {Label: "missiles inbound", Fn: func(g *Game) float64 { n, _ := g.inboundMissiles(); return float64(n) }},
	"inbound-km":   {Label: "nearest inbound missile", Unit: "km", Fn: func(g *Game) float64 { _, d := g.inboundMissiles(); return math.Min(d/1e3, never) }},
	"threat":       {Label: "under threat", Not: "no threat", Bool: true, Fn: threat},
	"cpa-km":       {Label: "closest approach", Unit: "km", Fn: func(g *Game) float64 { _, _, d, ok := g.cpa(); return pick(ok, d/1e3, never) }},
	"cpa-ticks":    {Label: "ticks to closest approach", Fn: func(g *Game) float64 { _, t, _, ok := g.cpa(); return pick(ok, t/sim.Dt, never) }},
	"throttle":     {Label: "throttle", Unit: "%", Fn: func(g *Game) float64 { return math.Round(g.Ship.Throttle * 100) }},
	"evasive":      {Label: "evasive", Not: "not evasive", Bool: true, Fn: func(g *Game) float64 { return b2f(g.Ship.Evasive) }},
	"fuel":         {Label: "fuel", Unit: "%", Fn: func(g *Game) float64 { return 100 * g.Ship.Fuel / g.Ship.Spec.FuelMax }},
	"aim-at":       {Label: "bow off the contact", Unit: "°", Fn: func(g *Game) float64 { return aimOff(g, "at") }},
	"aim-away":     {Label: "stern off the contact", Unit: "°", Fn: func(g *Game) float64 { return aimOff(g, "away") }},
	"weapons-free": {Label: "weapons free", Not: "weapons hold", Bool: true, Fn: func(g *Game) float64 { return b2f(g.WeaponsFree) }},
}

// params fill {name} placeholders in rule orders.
var params = map[string]func(g *Game) string{
	// Reactor setting that covers demand with a 10% margin.
	"reactor-needed": func(g *Game) string {
		need := g.Ship.TotalDemand() / g.Ship.Spec.MaxPe * 110
		return strconv.Itoa(int(math.Min(100, math.Ceil(need/5)*5)))
	},
	"worst-damage": worstDamage,
}

func pick(ok bool, a, b float64) float64 {
	if ok {
		return a
	}
	return b
}

func heatTicks(g *Game) float64 {
	if n := ticksTo(g.Ship.ProjectThermal(g.Ship.ReactorSet, g.Ship.RadiatorsDeployed, 30), sim.TempDamage); n > 0 {
		return float64(n)
	}
	return never
}

func worstDamage(g *Game) string {
	worst, name := 1.0, ""
	for i, v := range g.Ship.Integrity {
		if v < worst {
			worst, name = v, subsystemArg.Enum[i]
		}
	}
	return name
}

func fcSigma(g *Game) float64 {
	if tr := g.Ship.FCTrack; tr != nil && tr.Valid {
		return tr.PosSigma() / 1e3
	}
	return never
}

func fcRange(g *Game) float64 {
	if tr := g.Ship.FCTrack; tr != nil && tr.Valid {
		return tr.Pos.Dist(g.Ship.Pos) / 1e3
	}
	return never
}

func contactRange(g *Game) float64 {
	if _, tr := g.primaryContact(); tr != nil {
		return tr.Pos.Dist(g.Ship.Pos) / 1e3
	}
	return never
}

// beaconClosing is how fast we are closing on the beacon (m/s).
func beaconClosing(g *Game) float64 {
	if g.Beacon == nil {
		return 0
	}
	rel := g.BeaconPos().Sub(g.Ship.Pos)
	return rel.Dot(g.Ship.Vel.Sub(g.BeaconVel())) / math.Max(rel.Len(), 1)
}

// closingSpeed is how fast the contact's range is shrinking (m/s, from
// Sensors' track; negative when opening).
func closingSpeed(g *Game) float64 {
	_, tr := g.primaryContact()
	if tr == nil {
		return 0
	}
	rel := tr.Pos.Sub(g.Ship.Pos)
	return -rel.Dot(tr.Vel.Sub(g.Ship.Vel)) / math.Max(rel.Len(), 1)
}

func trackSigma(g *Game) float64 {
	if _, tr := g.primaryContact(); tr != nil {
		return tr.PosSigma() / 1e3
	}
	return never
}

func analyzed(g *Game) float64 {
	id, _ := g.primaryContact()
	return b2f(id >= 0 && g.intel.analysis[id] != nil)
}

func lostContact(g *Game) float64 {
	id, _ := g.primaryContact()
	return b2f(id < 0 && g.lastContact >= 0 && g.Tick-g.lastContact <= 20)
}

// handoffDue: Sensors has a track good enough to cue fire control, and
// Tactical has none, the wrong one, or a much worse one.
func handoffDue(g *Game) float64 {
	id, tr := g.primaryContact()
	if tr == nil || tr.PosSigma() > g.Ship.Spec.FCCueSigma {
		return 0
	}
	fc := g.Ship.FCTrack
	if fc == nil || !fc.Valid || g.Ship.FCTarget != id {
		return 1
	}
	return b2f(!g.Ship.FCLock && fc.PosSigma() > 3*tr.PosSigma()+1000)
}

func missilesOut(g *Game) float64 {
	n := 0
	for _, m := range g.World.Missiles {
		if m.Owner == g.Ship.ID {
			n++
		}
	}
	return float64(n)
}

func decoysOut(g *Game) float64 {
	n := 0
	for _, d := range g.World.Decoys {
		if d.Owner == g.Ship.ID {
			n++
		}
	}
	return float64(n)
}

func signalAge(g *Game) float64 {
	id, _ := g.primaryContact()
	if sa := g.intel.signal[id]; sa != nil {
		return float64(g.Tick - sa.Tick)
	}
	return never
}

func (g *Game) heard(f func(emissions) bool) bool {
	for _, e := range g.intel.emissions {
		if f(e) {
			return true
		}
	}
	return false
}

func threat(g *Game) float64 {
	n, _ := g.inboundMissiles()
	return b2f(n > 0 || g.heard(func(e emissions) bool { return e.FCLockOnUs }) || contactRange(g) < 150)
}

// aimOff is how far (degrees) the bow is from pointing at/away from the
// contact; 0 when there is no contact.
func aimOff(g *Game, mode string) float64 {
	a, err := pointAngle(g, mode)
	if err != nil {
		return 0
	}
	return math.Abs(sim.WrapAngle(a-g.Ship.Heading)) * 180 / math.Pi
}

// --- Conditions ------------------------------------------------------------

type cond struct {
	name string
	op   string // "", "!", ">", "<", ">=", "<=", "=="
	n    float64
}

func parseCond(s string) (cond, error) {
	if name, ok := strings.CutPrefix(s, "!"); ok {
		return checkCond(cond{name: name, op: "!"})
	}
	for _, op := range []string{">=", "<=", "==", ">", "<"} {
		if name, val, ok := strings.Cut(s, op); ok {
			n, err := strconv.ParseFloat(val, 64)
			if err != nil {
				return cond{}, fmt.Errorf("bad number in %q", s)
			}
			return checkCond(cond{name: name, op: op, n: n})
		}
	}
	return checkCond(cond{name: s})
}

func checkCond(c cond) (cond, error) {
	m, ok := metrics[c.name]
	switch {
	case !ok:
		return c, fmt.Errorf("unknown metric %q", c.name)
	case m.Bool != (c.op == "" || c.op == "!"):
		return c, fmt.Errorf("metric %q used with the wrong kind of test", c.name)
	}
	return c, nil
}

func (c cond) holds(g *Game) bool {
	v := metrics[c.name].Fn(g)
	switch c.op {
	case "":
		return v != 0
	case "!":
		return v == 0
	case ">":
		return v > c.n
	case "<":
		return v < c.n
	case ">=":
		return v >= c.n
	case "<=":
		return v <= c.n
	default:
		return v == c.n
	}
}

func (c cond) String() string {
	m := metrics[c.name]
	switch c.op {
	case "":
		return m.Label
	case "!":
		return m.Not
	}
	op := map[string]string{">": ">", "<": "<", ">=": "≥", "<=": "≤", "==": "="}[c.op]
	unit := m.Unit
	if unit != "" && unit != "%" && unit != "°" {
		unit = " " + unit
	}
	return fmt.Sprintf("%s %s %g%s", m.Label, op, c.n, unit)
}

func (r Rule) conds() []cond {
	var out []cond
	for _, f := range strings.Fields(r.If) {
		c, err := parseCond(f)
		if err != nil {
			panic(fmt.Sprintf("doctrine rule %q: %v", r.If, err))
		}
		out = append(out, c)
	}
	return out
}

func (r Rule) holds(g *Game) bool {
	for _, c := range r.conds() {
		if !c.holds(g) {
			return false
		}
	}
	return true
}

// String renders the rule for players: "if coolant > 1050 K and radiators
// stowed: radiators deploy".
func (r Rule) String() string {
	var parts []string
	for _, c := range r.conds() {
		parts = append(parts, c.String())
	}
	when := "always"
	if len(parts) > 0 {
		when = "if " + strings.Join(parts, " and ")
	}
	do := strings.NewReplacer("{reactor-needed}", "<enough for demand +10%>", "{worst-damage}", "<most damaged system>").Replace(r.Do)
	return fmt.Sprintf("%s → %s", when, do)
}

// --- Postures --------------------------------------------------------------

var restartRule = Rule{If: "scrammed coolant<1100", Do: "restart", Why: "reactor is down and cool enough"}
var repairRule = Rule{If: "damaged", Do: "repair {worst-damage}", Why: "damage reported"}
var eccmRules = []Rule{
	{If: "jammed !eccm", Do: "eccm on", Why: "enemy jamming"},
	{If: "!jammed eccm", Do: "eccm off", Why: "jamming has stopped"},
}

var postures = map[Role][]Posture{
	Helm: {
		{Name: "hold", Summary: "Hold station near the beacon; open the range if the contact will pass close", Rules: []Rule{
			{If: "contact cpa-km<30 cpa-ticks<15 aim-away>20", Do: "point away", Why: "contact will pass within 30 km"},
			{If: "contact cpa-km<30 cpa-ticks<15 aim-away<=20 throttle<50", Do: "throttle 50", Why: "opening the range"},
			{If: "beacon-km>350 beacon-closing<100 aim-beacon>20", Do: "point beacon", Why: "drifting from the beacon"},
			{If: "beacon-km>350 beacon-closing<100 aim-beacon<=20 throttle<40", Do: "throttle 40", Why: "returning to the beacon"},
			{If: "throttle>0 beacon-closing>=150", Do: "throttle 0", Why: "coasting back to the beacon"},
			{If: "throttle>0 cpa-km>=30 beacon-km<=350", Do: "throttle 0", Why: "range is safe"},
		}},
		{Name: "evasive", Summary: "Jink whenever threatened", Rules: []Rule{
			{If: "threat !evasive", Do: "evasive on", Why: "under threat"},
			{If: "!threat evasive", Do: "evasive off", Why: "threat has passed"},
		}},
		{Name: "intercept", Summary: "Close on the contact at full burn", Rules: []Rule{
			{If: "contact aim-at>15", Do: "point at", Why: "bringing the bow onto the contact"},
			{If: "contact aim-at<=15 throttle<100 closing<400", Do: "throttle 100", Why: "closing"},
			{If: "throttle>0 closing>=500", Do: "throttle 0", Why: "closing fast enough; coasting"},
		}},
		{Name: "economy", Summary: "Minimal burns, preserve Δv", Rules: []Rule{
			{If: "throttle>0", Do: "throttle 0", Why: "saving fuel"},
			{If: "evasive", Do: "evasive off", Why: "jinking burns fuel"},
		}},
	},
	Tactical: {
		{Name: "measured", Summary: "Fire at Pk ≥ 50%, arm point defense when missiles are inbound", Rules: []Rule{
			{If: "inbound>0 !pd", Do: "pd on", Why: "missiles inbound"},
			{If: "!charging slugs<4", Do: "charge on", Why: "capacitors low"},
			{If: "fc-track !fc-lock pk<50 fc-sigma<20", Do: "lock", Why: "solution too weak"},
			{If: "fc-track pk>=50 slugs>=2", Do: "fire 2", Why: "Pk ≥ 50%"},
		}},
		{Name: "defensive", Summary: "Point defense and capacitors first; fire only when fired upon", Rules: []Rule{
			{If: "!pd", Do: "pd on", Why: "defense first"},
			{If: "!charging slugs<4", Do: "charge on", Why: "capacitors low"},
			{If: "fc-track targeted !fc-lock fc-sigma<20", Do: "lock", Why: "they are targeting us"},
			{If: "fc-track locked-on pk>=30 slugs>=1", Do: "fire 1", Why: "they have a lock on us"},
			{If: "fc-track inbound>0 pk>=30 slugs>=1", Do: "fire 1", Why: "we are under missile attack"},
		}},
		{Name: "aggressive", Summary: "Fire at Pk ≥ 25%, launch missiles early", Rules: []Rule{
			{If: "inbound>0 !pd", Do: "pd on", Why: "missiles inbound"},
			{If: "!charging slugs<4", Do: "charge on", Why: "capacitors low"},
			{If: "fc-track !fc-lock pk<25 fc-sigma<20", Do: "lock", Why: "tightening the solution"},
			{If: "fc-track magazine>0 missiles-out==0 fc-range<250", Do: "launch 1", Why: "target in missile range"},
			{If: "fc-track pk>=25 slugs>=2", Do: "fire 2", Why: "Pk ≥ 25%"},
		}},
		{Name: "conserve", Summary: "Fire only at Pk ≥ 70%; no missiles without a direct order", Rules: []Rule{
			{If: "inbound>0 !pd", Do: "pd on", Why: "missiles inbound"},
			{If: "!charging slugs<4", Do: "charge on", Why: "capacitors low"},
			{If: "fc-track pk>=70 slugs>=1", Do: "fire 1", Why: "Pk ≥ 70%"},
		}},
	},
	Engineering: {
		{Name: "balanced", Summary: "Keep coolant under 1,100 K, meet demand where possible", Rules: []Rule{
			restartRule,
			{If: "coolant>1050 !radiators", Do: "radiators deploy", Why: "coolant high"},
			{If: "heat-ticks<=3 flushes>0 coolant>1150", Do: "flush", Why: "heat damage imminent"},
			{If: "heat-ticks<=10 radiators reactor>30", Do: "reactor 30", Why: "running too hot"},
			{If: "deficit>0 coolant<950 reactor-short", Do: "reactor {reactor-needed}", Why: "power deficit"},
			repairRule,
		}},
		{Name: "max-power", Summary: "Run hot: full reactor, radiators out, accept heat risk", Rules: []Rule{
			restartRule,
			{If: "!radiators", Do: "radiators deploy", Why: "we need the cooling"},
			{If: "override reactor<120", Do: "reactor 120", Why: "override authorized"},
			{If: "reactor<100", Do: "reactor 100", Why: "maximum power"},
			{If: "coolant>1350 flushes>0", Do: "flush", Why: "dumping heat"},
			repairRule,
		}},
		{Name: "cold-running", Summary: "Signature first: radiators stowed, minimum reactor", Rules: []Rule{
			restartRule,
			{If: "!radiators coolant>=1250", Do: "radiators deploy", Why: "we are about to cook"},
			{If: "radiators coolant<1150", Do: "radiators stow", Why: "running dark"},
			{If: "reactor>25", Do: "reactor 25", Why: "minimum heat"},
			repairRule,
		}},
		{Name: "damage-control", Summary: "Repairs first, conservative power", Rules: []Rule{
			restartRule,
			repairRule,
			{If: "reactor>60", Do: "reactor 60", Why: "easing the load on damaged systems"},
			{If: "coolant>950 !radiators", Do: "radiators deploy", Why: "keeping it cool"},
		}},
	},
	Sensors: {
		{Name: "standard", Summary: "Passive; hand off good tracks; pulse when the track is lost", Rules: []Rule{
			{If: "active", Do: "active off", Why: "passive watch"},
			{If: "handoff-due", Do: "handoff", Why: "fire control needs a fresh track"},
			{If: "lost since-scan>=3", Do: "scan", Why: "contact lost"},
			{If: "contact !analyzed sigma<10", Do: "analyze", Why: "unidentified contact"},
		}},
		{Name: "stealth", Summary: "Passive only, never emits", Rules: []Rule{
			{If: "active", Do: "active off", Why: "silent running"},
			{If: "handoff-due", Do: "handoff", Why: "fire control needs a fresh track"},
			{If: "contact !analyzed sigma<10", Do: "analyze", Why: "unidentified contact"},
		}},
		{Name: "full-picture", Summary: "Continuous active radar", Rules: []Rule{
			{If: "!active", Do: "active on", Why: "full picture"},
			{If: "handoff-due", Do: "handoff", Why: "fire control needs a fresh track"},
			{If: "contact !analyzed sigma<10", Do: "analyze", Why: "unidentified contact"},
		}},
	},
	EW: {
		{Name: "standard", Summary: "ECCM when jammed, a decoy against inbound missiles", Rules: append(slices.Clone(eccmRules),
			Rule{If: "emcon", Do: "emcon off", Why: "no call for silence"},
			Rule{If: "inbound>0 decoys>0 decoys-out<1", Do: "decoy", Why: "missiles inbound"},
			Rule{If: "contact signal-age>=15", Do: "analyze", Why: "checking how well they track us"},
		)},
		{Name: "stealth", Summary: "EMCON, no jamming", Rules: append([]Rule{
			{If: "!emcon", Do: "emcon on", Why: "silent running"},
		}, eccmRules...)},
		{Name: "defensive", Summary: "Jam whenever targeted, decoys early", Rules: append(slices.Clone(eccmRules),
			Rule{If: "emcon", Do: "emcon off", Why: "we need the jammer"},
			Rule{If: "targeted !jamming", Do: "jam on", Why: "we are being targeted"},
			Rule{If: "!targeted jamming", Do: "jam off", Why: "no longer targeted"},
			Rule{If: "inbound>0 decoys>0 decoys-out<2", Do: "decoy", Why: "missiles inbound"},
		)},
		{Name: "offensive", Summary: "Jam their sensors while we attack", Rules: append(slices.Clone(eccmRules),
			Rule{If: "emcon", Do: "emcon off", Why: "we need the jammer"},
			Rule{If: "contact range<400 !jamming", Do: "jam on", Why: "degrading their track"},
			Rule{If: "!contact jamming", Do: "jam off", Why: "nothing to jam"},
		)},
	},
}

// ShipPosture sets every station's posture at once.
type ShipPosture struct {
	Name    string
	Summary string
	Set     map[Role]string
}

var shipPostures = []ShipPosture{
	{"routine", "Every station on its default posture", map[Role]string{Helm: "hold", Tactical: "measured", Engineering: "balanced", Sensors: "standard", EW: "standard"}},
	{"run-silent", "Go dark and stay dark", map[Role]string{Helm: "economy", Tactical: "conserve", Engineering: "cold-running", Sensors: "stealth", EW: "stealth"}},
	{"defense", "Survive: jink, defend, jam", map[Role]string{Helm: "evasive", Tactical: "defensive", Engineering: "balanced", Sensors: "standard", EW: "defensive"}},
	{"attack", "Close and kill", map[Role]string{Helm: "intercept", Tactical: "aggressive", Engineering: "max-power", Sensors: "full-picture", EW: "offensive"}},
	{"sprint", "Get somewhere fast", map[Role]string{Helm: "intercept", Tactical: "defensive", Engineering: "max-power", Sensors: "standard", EW: "standard"}},
}

// PosturesFor lists a station's postures; the first is its default.
func PosturesFor(r Role) []Posture { return postures[r] }

// ShipPostures lists the ship-wide postures.
func ShipPostures() []ShipPosture { return shipPostures }

// FindPosture resolves a posture name (or unique prefix) for station r.
func FindPosture(r Role, name string) (Posture, error) {
	var match []Posture
	for _, p := range postures[r] {
		if p.Name == name {
			return p, nil
		}
		if strings.HasPrefix(p.Name, name) {
			match = append(match, p)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	var names []string
	for _, p := range postures[r] {
		names = append(names, p.Name)
	}
	return Posture{}, fmt.Errorf("%s postures: %s", r.Short(), strings.Join(names, ", "))
}

func findShipPosture(name string) (ShipPosture, error) {
	var match []ShipPosture
	for _, p := range shipPostures {
		if p.Name == name {
			return p, nil
		}
		if strings.HasPrefix(p.Name, name) {
			match = append(match, p)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	var names []string
	for _, p := range shipPostures {
		names = append(names, p.Name)
	}
	return ShipPosture{}, fmt.Errorf("ship postures: %s", strings.Join(names, ", "))
}

// Autonomous reports whether station r is run by its officer's doctrine
// (every station except the one the player mans).
func (g *Game) Autonomous(r Role) bool { return r != Captain && r != g.Role }

// PostureOf is station r's current posture name ("" when the player mans it).
func (g *Game) PostureOf(r Role) string {
	if !g.Autonomous(r) {
		return ""
	}
	return g.stations[r].posture
}

// Held lists the settings at station r that a direct order has fixed;
// doctrine leaves them alone until the posture is set again.
func (g *Game) Held(r Role) []string {
	var out []string
	for k := range g.stations[r].held {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Blocked is what station r's doctrine wants but is not authorized to do.
func (g *Game) Blocked(r Role) string { return g.stations[r].blocked }

func (g *Game) setPosture(r Role, name string) {
	st := g.stations[r]
	st.posture, st.blocked = name, ""
	clear(st.held)
}

// settingKey groups orders that set the same persistent state; a direct
// order on one of these holds it against doctrine. Actions (fire, repair,
// scan...) are not settings.
var settingKey = map[string]string{
	"heading": "course", "point": "course", "throttle": "throttle", "evasive": "evasive",
	"charge": "charge", "pd": "pd", "lock": "fc radar", "unlock": "fc radar",
	"reactor": "reactor", "radiators": "radiators", "priority": "priority",
	"active": "radar", "jam": "jam", "eccm": "eccm", "emcon": "emcon",
}

// errAuthority marks refusals that come from the captain's authorizations
// rather than circumstance; doctrine reports these.
func isAuthority(err error) bool {
	return errors.Is(err, errWeaponsHold) || errors.Is(err, errEMCON) || errors.Is(err, errNeedsOverride)
}

// resolve turns a rule's order line into an order for station r.
func resolve(g *Game, r Role, line string) (*OrderDef, []Value, error) {
	words := strings.Fields(line)
	for i, w := range words {
		if name, ok := strings.CutPrefix(w, "{"); ok {
			f := params[strings.TrimSuffix(name, "}")]
			if f == nil {
				return nil, nil, fmt.Errorf("unknown parameter %s", w)
			}
			if words[i] = f(g); words[i] == "" {
				return nil, nil, errors.New("nothing to do")
			}
		}
	}
	for _, d := range OrdersFor(r) {
		if d.Verb == words[0] {
			v, err := ParseArgs(d.Args, words[1:])
			return d, v, err
		}
	}
	return nil, nil, fmt.Errorf("%s has no order %q", r.Short(), words[0])
}

// runDoctrine lets each idle officer act on their posture.
func (g *Game) runDoctrine() {
	if g.Over() {
		return
	}
	for r := Helm; r < NumRoles; r++ {
		st := g.stations[r]
		if !g.Autonomous(r) || st.current != nil || len(st.queue) > 0 {
			continue
		}
		p, _ := FindPosture(r, st.posture)
		blocked := ""
		for _, rule := range p.Rules {
			if !rule.holds(g) {
				continue
			}
			d, v, err := resolve(g, r, rule.Do)
			if err != nil {
				continue
			}
			if key, ok := settingKey[d.Verb]; ok && st.held[key] {
				continue
			}
			if err := g.Check(d, v); err != nil {
				if isAuthority(err) && blocked == "" {
					blocked = fmt.Sprintf("wants to %s (%s), but %v", d.describe(v), rule.Why, err)
				}
				continue
			}
			g.logf(r, Info, "%s (%s): %s: %s.", r.Short(), p.Name, d.describe(v), rule.Why)
			g.enqueue(&Order{Def: d, Args: v, Station: r, Issued: g.Tick, Started: -1, Auto: true})
			break
		}
		if blocked != st.blocked {
			if blocked != "" {
				g.logf(r, Caution, "%s (%s) %s.", r.Short(), p.Name, blocked)
			}
			st.blocked = blocked
		}
	}
}

// postureConflicts are known frictions between station postures (design
// §4.7: the officers say so in their reports).
func (g *Game) postureConflicts() map[Role][]string {
	out := map[Role][]string{}
	p := func(r Role) string { return g.PostureOf(r) }
	add := func(a, b Role, msg string) {
		out[a] = append(out[a], msg)
		out[b] = append(out[b], msg)
	}
	if p(Sensors) == "full-picture" && (p(EW) == "stealth" || g.Ship.EMCON) {
		add(Sensors, EW, "Sensors wants continuous radar but EW holds EMCON")
	}
	if p(Engineering) == "cold-running" && (p(Tactical) == "aggressive" || p(Tactical) == "measured") {
		add(Engineering, Tactical, "cold running starves the capacitors Tactical needs")
	}
	if p(Helm) == "intercept" && (p(Engineering) == "cold-running" || p(EW) == "stealth" || p(Sensors) == "stealth") {
		add(Helm, Engineering, "full burns light us up: running dark is wasted")
	}
	if p(EW) == "offensive" && p(Sensors) == "stealth" {
		add(EW, Sensors, "our jammer gives away the position Sensors is hiding")
	}
	return out
}

// PostureLines describes a posture and its rules.
func PostureLines(r Role, p Posture) []string {
	out := []string{fmt.Sprintf("%s %s: %s", r, strings.ToUpper(p.Name), p.Summary)}
	for i, rule := range p.Rules {
		out = append(out, fmt.Sprintf("  %d. %s", i+1, rule))
	}
	return out
}

// DoctrineLines describes station r's current doctrine for players.
func (g *Game) DoctrineLines(r Role) []string {
	if !g.Autonomous(r) {
		return []string{fmt.Sprintf("%s: manned by you (no doctrine).", r)}
	}
	p, _ := FindPosture(r, g.stations[r].posture)
	out := []string{fmt.Sprintf("%s posture %s: %s", r, strings.ToUpper(p.Name), p.Summary)}
	for i, rule := range p.Rules {
		out = append(out, fmt.Sprintf("  %d. %s", i+1, rule))
	}
	if h := g.Held(r); len(h) > 0 {
		out = append(out, "  Held by direct order (doctrine won't touch): "+strings.Join(h, ", "))
	}
	if b := g.Blocked(r); b != "" {
		out = append(out, "  Blocked: "+b)
	}
	return out
}

// MetricDoc describes a doctrine metric for the manual.
type MetricDoc struct {
	Name, Label, Not, Unit string
	Bool                   bool
}

// MetricDocs lists every metric doctrine rules can test, by name.
func MetricDocs() []MetricDoc {
	var out []MetricDoc
	for name, m := range metrics {
		out = append(out, MetricDoc{Name: name, Label: m.Label, Not: m.Not, Unit: m.Unit, Bool: m.Bool})
	}
	slices.SortFunc(out, func(a, b MetricDoc) int { return strings.Compare(a.Name, b.Name) })
	return out
}
