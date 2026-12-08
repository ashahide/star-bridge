package game

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Objectives and jobs (design §4.8). The captain does not fly the ship: they
// give OBJECTIVES to groups of stations, written as a pipeline:
//
//	sens | ew find
//	sens | tac | helm attack
//
// A running objective is a JOB. While a station is in a job, the job's rules
// replace its posture. Stations piped together also LINK, and links do
// things neither station can alone:
//
//	sens → tac    Sensors' track feeds fire control every tick (no hand-offs)
//	sens + ew     EW's emitter bearings are fused in: passive sensitivity ×2
//	helm + tac    Helm holds the ship steady when Tactical has a shot
//	ew → helm     Helm jinks on EW's warnings instead of all the time
//
// Officers in a job talk to each other; when the player mans a station in a
// job, they get those messages and the job's cues instead.

// Objective is something the captain can task a group of stations with.
type Objective struct {
	Name    string
	Summary string
	Needs   []Role // at least one of these must take part
	Rules   map[Role][]Rule
	Links   []string // what piping stations together adds, for help
}

// Job is an objective in progress.
type Job struct {
	ID        int
	Objective *Objective
	Members   []Role // pipeline order
	Started   int
}

// Has reports whether r takes part.
func (j *Job) Has(r Role) bool { return slices.Contains(j.Members, r) }

// Pipeline renders the job as typed: "sens | tac | helm attack".
func (j *Job) Pipeline() string {
	var parts []string
	for _, r := range j.Members {
		parts = append(parts, strings.ToLower(r.Short()))
	}
	return strings.Join(parts, " | ") + " " + j.Objective.Name
}

// Shared safety rules: a job replaces the posture, so it keeps these.
var (
	pdRule     = Rule{If: "inbound>0 !pd", Do: "pd on", Why: "missiles inbound"}
	chargeRule = Rule{If: "!charging slugs<4", Do: "charge on", Why: "capacitors low"}
	decoyRule  = Rule{If: "inbound>0 decoys>0 decoys-out<1", Do: "decoy", Why: "missiles inbound"}
	heatRules  = []Rule{
		restartRule,
		{If: "coolant>1050 !radiators", Do: "radiators deploy", Why: "coolant high"},
		{If: "heat-ticks<=3 flushes>0 coolant>1150", Do: "flush", Why: "heat damage imminent"},
	}
	zoneRules = []Rule{
		{If: "beacon-km>450 aim-beacon>20", Do: "point beacon", Why: "at the edge of the patrol zone"},
		{If: "beacon-km>450 aim-beacon<=20 beacon-closing<50 throttle<60", Do: "throttle 60", Why: "back into the patrol zone"},
	}
)

func with(base []Rule, more ...Rule) []Rule { return append(slices.Clone(base), more...) }

var objectives = []*Objective{
	{
		Name: "find", Summary: "Find and identify the contact",
		Needs: []Role{Sensors, EW},
		Rules: map[Role][]Rule{
			Sensors: {
				{If: "lost since-scan>=3", Do: "scan", Why: "contact lost"},
				{If: "contact !analyzed sigma<10", Do: "analyze", Why: "unidentified contact"},
				{If: "active", Do: "active off", Why: "listening"},
			},
			EW: with(eccmRules,
				decoyRule,
				Rule{If: "jamming", Do: "jam off", Why: "listening"},
				Rule{If: "contact signal-age>=15", Do: "analyze", Why: "how well are they tracking us?"},
			),
			Tactical: {pdRule, chargeRule},
		},
		Links: []string{
			"sens + ew   EW's emitter bearings fused in: passive sensitivity ×2",
			"sens → tac  Sensors' track feeds fire control every tick",
		},
	},
	{
		Name: "attack", Summary: "Close to firing range and kill the contact (needs @tac roe free)",
		Needs: []Role{Tactical},
		Rules: map[Role][]Rule{
			Tactical: {
				pdRule, chargeRule,
				{If: "fc-track !fc-lock pk<40 fc-sigma<20", Do: "lock", Why: "tightening the solution"},
				{If: "fc-track magazine>0 missiles-out==0 fc-range<250", Do: "launch 2", Why: "target in missile range"},
				{If: "with-helm fc-track steady pk>=40 slugs>=2", Do: "fire 2", Why: "steady platform, Pk ≥ 40%"},
				{If: "!with-helm fc-track pk>=40 slugs>=2", Do: "fire 2", Why: "Pk ≥ 40%"},
			},
			Helm: with(zoneRules,
				Rule{If: "with-tac tac-ready evasive", Do: "evasive off", Why: "steady for the shot", Tell: "tac:steady, take the shot"},
				Rule{If: "with-tac tac-ready throttle>0", Do: "throttle 0", Why: "drive off for the shot", Tell: "tac:drive off, steady for the shot"},
				Rule{If: "threat !tac-ready !evasive", Do: "evasive on", Why: "jinking until we have a shot"},
				Rule{If: "contact range>150 closing<300 aim-at>15", Do: "point at", Why: "closing to firing range"},
				Rule{If: "contact range>150 closing<300 aim-at<=15 throttle<100", Do: "throttle 100", Why: "closing to firing range"},
				Rule{If: "throttle>0 range>150 closing>=300", Do: "throttle 0", Why: "closing fast enough; coasting in"},
				Rule{If: "contact range<=150 closing>150 aim-away>15", Do: "point away", Why: "turning to brake onto the firing line"},
				Rule{If: "contact range<=150 closing>150 aim-away<=15 throttle<100", Do: "throttle 100", Why: "braking onto the firing line"},
				Rule{If: "throttle>0 range<=150 closing<=50", Do: "throttle 0", Why: "on the firing line", Tell: "tac:on the firing line"},
			),
			Sensors: {
				{If: "lost since-scan>=3", Do: "scan", Why: "contact lost"},
				{If: "!with-tac handoff-due", Do: "handoff", Why: "fire control needs a fresh track"},
			},
			EW: with(eccmRules,
				decoyRule,
				Rule{If: "emcon", Do: "emcon off", Why: "we need the jammer"},
				Rule{If: "contact range<300 !jamming", Do: "jam on", Why: "degrading their fire control"},
			),
			Engineering: with(heatRules,
				Rule{If: "!weapons-first", Do: "priority weapons", Why: "guns first"},
				Rule{If: "reactor<70 coolant<950", Do: "reactor 70", Why: "power for the guns"},
				Rule{If: "deficit>0 coolant<950 reactor-short", Do: "reactor {reactor-needed}", Why: "power deficit"},
				repairRule,
			),
		},
		Links: []string{
			"sens → tac  Sensors' track feeds fire control every tick (no hand-offs)",
			"helm + tac  Helm holds steady when Tactical has a shot; a burning or",
			"            jinking ship shoots about 5× wider",
			"eng → tac   guns first on the power bus",
		},
	},
	{
		Name: "evade", Summary: "Survive the contact's fire",
		Needs: []Role{Helm},
		Rules: map[Role][]Rule{
			Helm: with(zoneRules,
				Rule{If: "with-ew threat !evasive", Do: "evasive on", Why: "EW calls a threat", Tell: "ew:jinking"},
				Rule{If: "with-ew !threat evasive", Do: "evasive off", Why: "EW says clear: saving fuel"},
				Rule{If: "!with-ew !evasive", Do: "evasive on", Why: "no warning from EW: jinking all the time"},
				Rule{If: "contact range<60 aim-away>15", Do: "point away", Why: "too close"},
				Rule{If: "contact range<60 aim-away<=15 throttle<100", Do: "throttle 100", Why: "opening the range"},
				Rule{If: "throttle>0 range>=80", Do: "throttle 0", Why: "range opened"},
			),
			EW: with(eccmRules,
				Rule{If: "emcon", Do: "emcon off", Why: "we need the jammer"},
				Rule{If: "targeted !jamming", Do: "jam on", Why: "we are being targeted"},
				Rule{If: "inbound>0 decoys>0 decoys-out<2", Do: "decoy", Why: "missiles inbound"},
			),
			Tactical: {{If: "!pd", Do: "pd on", Why: "defense first"}, chargeRule},
		},
		Links: []string{
			"ew → helm   Helm jinks only on EW's warnings (saves fuel and heat);",
			"            without EW it jinks all the time",
		},
	},
	{
		Name: "hide", Summary: "Go dark: no burns, no emissions, minimum heat",
		Needs: []Role{Helm, Tactical, Engineering, Sensors, EW},
		Rules: map[Role][]Rule{
			Helm: {
				{If: "evasive", Do: "evasive off", Why: "jinking lights us up"},
				{If: "throttle>0", Do: "throttle 0", Why: "the drive is our brightest signature"},
			},
			Engineering: {
				restartRule,
				{If: "!radiators coolant>=1250", Do: "radiators deploy", Why: "we are about to cook"},
				{If: "radiators coolant<1150", Do: "radiators stow", Why: "running dark"},
				{If: "reactor>25", Do: "reactor 25", Why: "minimum heat"},
				repairRule,
			},
			EW: {
				{If: "!emcon", Do: "emcon on", Why: "silent running"},
				{If: "inbound>0 decoys>0 decoys-out<1", Do: "decoy", Why: "missiles inbound"},
			},
			Sensors:  {{If: "active", Do: "active off", Why: "silent running"}},
			Tactical: {pdRule, {If: "charging", Do: "charge off", Why: "cold guns"}},
		},
		Links: []string{"eng + ew    one order takes the whole ship dark"},
	},
}

// Objectives lists every objective.
func Objectives() []*Objective { return objectives }

// FindObjective looks an objective up by name or unique prefix.
func FindObjective(name string) (*Objective, error) {
	name = strings.ToLower(name)
	var match []*Objective
	for _, o := range objectives {
		if o.Name == name {
			return o, nil
		}
		if strings.HasPrefix(o.Name, name) {
			match = append(match, o)
		}
	}
	if len(match) == 1 {
		return match[0], nil
	}
	var names []string
	for _, o := range objectives {
		names = append(names, o.Name)
	}
	return nil, fmt.Errorf("no objective %q (%s)", name, strings.Join(names, ", "))
}

// parsePipeline turns "sens|tac|helm" into stations, in order.
func parsePipeline(s string) ([]Role, error) {
	var out []Role
	for _, w := range strings.FieldsFunc(s, func(c rune) bool { return c == '|' || c == ',' || c == '+' || c == ' ' }) {
		r, err := ParseStation(w)
		if err != nil || r == Captain {
			return nil, fmt.Errorf("%q is not a station (helm, tac, eng, sens, ew)", w)
		}
		if slices.Contains(out, r) {
			return nil, fmt.Errorf("%s is in the pipeline twice", r.Short())
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, errors.New("name the stations: sens | ew find")
	}
	return out, nil
}

func (g *Game) checkJob(obj string, pipe string) (*Objective, []Role, error) {
	o, err := FindObjective(obj)
	if err != nil {
		return nil, nil, err
	}
	members, err := parsePipeline(pipe)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range members {
		if _, ok := o.Rules[r]; !ok {
			return nil, nil, fmt.Errorf("%s has no part in %s (it uses %s)", r.Short(), o.Name, objectiveRoles(o))
		}
	}
	if !slices.ContainsFunc(members, func(r Role) bool { return slices.Contains(o.Needs, r) }) {
		var need []string
		for _, r := range o.Needs {
			need = append(need, strings.ToLower(r.Short()))
		}
		return nil, nil, fmt.Errorf("%s needs %s", o.Name, strings.Join(need, " or "))
	}
	return o, members, nil
}

func objectiveRoles(o *Objective) string {
	var out []string
	for r := Helm; r < NumRoles; r++ {
		if _, ok := o.Rules[r]; ok {
			out = append(out, strings.ToLower(r.Short()))
		}
	}
	return strings.Join(out, ", ")
}

// startJob creates a job, taking its members out of any other job.
func (g *Game) startJob(o *Objective, members []Role) *Job {
	for _, r := range members {
		g.leaveJob(r)
	}
	g.nextJob++
	j := &Job{ID: g.nextJob, Objective: o, Members: members, Started: g.Tick}
	g.jobs = append(g.jobs, j)
	for _, r := range members {
		st := g.stations[r]
		st.cue = ""
		if g.Autonomous(r) {
			g.cancelAuto(r)
		}
	}
	g.logf(Captain, Info, "Job %d: %s. %s", j.ID, j.Pipeline(), strings.Join(g.jobLinks(j), " "))
	if o.Name == "attack" && !g.WeaponsFree {
		g.logf(Captain, Caution, "Job %d: weapons are on HOLD. Tactical will close but not fire until you order @tac roe free.", j.ID)
	}
	return j
}

// jobLinks describes the links active in a job.
func (g *Game) jobLinks(j *Job) []string {
	var out []string
	if j.Has(Sensors) && j.Has(Tactical) {
		out = append(out, "Sensors feeds fire control.")
	}
	if j.Objective.Name == "find" && j.Has(Sensors) && j.Has(EW) {
		out = append(out, "Sensors and EW fused.")
	}
	if j.Objective.Name == "attack" && j.Has(Helm) && j.Has(Tactical) {
		out = append(out, "Helm steadies for Tactical's shots.")
	}
	if j.Objective.Name == "evade" && j.Has(Helm) && j.Has(EW) {
		out = append(out, "Helm jinks on EW's warnings.")
	}
	return out
}

// leaveJob takes r out of its job; a job left without a needed station ends.
func (g *Game) leaveJob(r Role) {
	j := g.JobOf(r)
	if j == nil {
		return
	}
	j.Members = slices.DeleteFunc(j.Members, func(x Role) bool { return x == r })
	if !slices.ContainsFunc(j.Members, func(x Role) bool { return slices.Contains(j.Objective.Needs, x) }) {
		g.endJob(j, fmt.Sprintf("Job %d (%s) ends: no station left to carry it.", j.ID, j.Objective.Name))
	}
}

func (g *Game) endJob(j *Job, msg string) {
	g.jobs = slices.DeleteFunc(g.jobs, func(x *Job) bool { return x == j })
	for _, r := range j.Members {
		g.stations[r].cue = ""
		if g.Autonomous(r) {
			g.cancelAuto(r)
		}
	}
	g.logf(Captain, Info, "%s", msg)
}

// cancelAuto drops a station's doctrine/job order in progress so it re-plans.
func (g *Game) cancelAuto(r Role) {
	st := g.stations[r]
	if c := st.current; c != nil && c.Auto {
		if cancel, ok := cancelHooks[c.Def.Verb]; ok {
			cancel(g, c)
		}
		st.current = nil
	}
}

// Jobs lists running jobs.
func (g *Game) Jobs() []*Job { return g.jobs }

// JobOf is the job station r is in, or nil.
func (g *Game) JobOf(r Role) *Job {
	for _, j := range g.jobs {
		if j.Has(r) {
			return j
		}
	}
	return nil
}

// findJob resolves "2", "attack" or "all".
func (g *Game) findJob(s string) ([]*Job, error) {
	if strings.EqualFold(s, "all") {
		if len(g.jobs) == 0 {
			return nil, errors.New("no jobs running")
		}
		return slices.Clone(g.jobs), nil
	}
	if n, err := strconv.Atoi(strings.TrimPrefix(s, "#")); err == nil {
		for _, j := range g.jobs {
			if j.ID == n {
				return []*Job{j}, nil
			}
		}
		return nil, fmt.Errorf("no job %d", n)
	}
	var out []*Job
	for _, j := range g.jobs {
		if strings.HasPrefix(j.Objective.Name, strings.ToLower(s)) {
			out = append(out, j)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no %s job running", s)
	}
	return out, nil
}

// runLinks applies what linked stations do for each other, every tick.
func (g *Game) runLinks() {
	g.Ship.SensorFusion = 1
	for _, j := range g.jobs {
		if j.Objective.Name == "find" && j.Has(Sensors) && j.Has(EW) {
			g.Ship.SensorFusion = 2
		}
		if j.Has(Sensors) && j.Has(Tactical) {
			g.feedFireControl()
		}
	}
	g.standingData()
}

// feedFireControl gives Tactical Sensors' track when it is better (or
// Tactical has none). Fed several ways in one tick, it acts once.
func (g *Game) feedFireControl() {
	id, tr := g.primaryContact()
	fc := g.Ship.FCTrack
	if tr == nil || fc != nil && fc.Valid && g.Ship.FCTarget == id && fc.PosSigma() <= tr.PosSigma()*1.2 {
		return
	}
	first := fc == nil || !fc.Valid || g.Ship.FCTarget != id
	g.Ship.FCTrack, g.Ship.FCTarget = tr.Clone(), id
	if first {
		g.logf(Tactical, Info, "TAC: Sensors' track on %s feeding fire control, ±%s.", Designation(id), fmtDist(tr.PosSigma()))
	}
}

// jobRules is what station r follows in job j. Membership metrics
// (with-helm, ...) read g.ruleJob while the rules are evaluated.
func (g *Game) jobRules(j *Job, r Role) []Rule { return j.Objective.Rules[r] }

// cueManned tells a player manning a station in a job what the job wants.
func (g *Game) cueManned(j *Job, r Role) {
	st := g.stations[r]
	cue := ""
	for _, rule := range g.jobRules(j, r) {
		if !rule.holds(g) {
			continue
		}
		d, v, err := resolve(g, r, rule.Do)
		if err != nil || g.Check(d, v) != nil {
			continue
		}
		cue = fmt.Sprintf("%s → %s", d.describe(v), rule.Why)
		break
	}
	if cue != "" && cue != st.cue {
		g.logf(r, Caution, "JOB %d %s → you: %s.", j.ID, strings.ToUpper(j.Objective.Name), cue)
	}
	st.cue = cue
}

// tell sends a message from one officer to another station in the job.
func (g *Game) tell(j *Job, from Role, msg string) {
	to, text, ok := strings.Cut(msg, ":")
	if !ok {
		return
	}
	r, err := ParseStation(to)
	if err != nil || !j.Has(r) {
		return
	}
	if r == g.Role {
		g.logf(r, Caution, "%s → you: %s.", from.Short(), text)
	} else {
		g.logRoutine(from, "%s → %s: %s.", from.Short(), r.Short(), text)
	}
}

// steadyPk is Tactical's Pk estimate if the ship were not accelerating.
func (g *Game) steadyPk() float64 {
	s := g.Ship
	thr, ev := s.Throttle, s.Evasive
	s.Throttle, s.Evasive = 0, false
	pk, _ := g.tacticalPk()
	s.Throttle, s.Evasive = thr, ev
	return pk
}

func init() {
	inJob := func(r Role) func(g *Game) float64 {
		return func(g *Game) float64 { return b2f(g.ruleJob != nil && g.ruleJob.Has(r)) }
	}
	metrics["with-helm"] = metric{Label: "Helm in the job", Not: "no Helm in the job", Bool: true, Fn: inJob(Helm)}
	metrics["with-tac"] = metric{Label: "Tactical in the job", Not: "no Tactical in the job", Bool: true, Fn: inJob(Tactical)}
	metrics["with-ew"] = metric{Label: "EW in the job", Not: "no EW in the job", Bool: true, Fn: inJob(EW)}
	metrics["steady"] = metric{Label: "ship steady (no burn, no jinks)", Not: "ship accelerating", Bool: true,
		Fn: func(g *Game) float64 { return b2f(g.Ship.Throttle == 0 && !g.Ship.Evasive) }}
	metrics["tac-ready"] = metric{Label: "Tactical has a shot if we hold steady", Not: "no shot yet", Bool: true,
		Fn: func(g *Game) float64 {
			s := g.Ship
			return b2f(s.FCTrack != nil && s.FCTrack.Valid && s.CapE >= 2*s.Spec.ShotEnergy && g.WeaponsFree && g.steadyPk() >= 0.4)
		}}
	metrics["tac-wants"] = metric{Label: "Tactical means to fire (fire order pending, or a player at Tactical)", Not: "Tactical not firing", Bool: true,
		Fn: func(g *Game) float64 {
			st := g.stations[Tactical]
			if !g.Autonomous(Tactical) {
				return 1
			}
			for _, o := range append([]*Order{st.current}, st.queue...) {
				if o != nil && o.Def.Verb == "fire" {
					return 1
				}
			}
			return 0
		}}
	metrics["weapons-first"] = metric{Label: "weapons first on the bus", Not: "weapons not first on the bus", Bool: true,
		Fn: func(g *Game) float64 { return b2f(g.Ship.Priority[0] == sim.LoadWeapons) }}
}

// ObjectiveLines describes an objective: summary, who takes part, links
// and each station's rules.
func ObjectiveLines(o *Objective, rules bool) []string {
	var need []string
	for _, r := range o.Needs {
		need = append(need, strings.ToLower(r.Short()))
	}
	out := []string{
		fmt.Sprintf("%s: %s", strings.ToUpper(o.Name), o.Summary),
		fmt.Sprintf("  stations: %s (needs %s)", objectiveRoles(o), strings.Join(need, " or ")),
	}
	for _, l := range o.Links {
		out = append(out, "  link "+l)
	}
	if rules {
		for r := Helm; r < NumRoles; r++ {
			rs, ok := o.Rules[r]
			if !ok {
				continue
			}
			out = append(out, "  "+r.String()+":")
			for i, rule := range rs {
				out = append(out, fmt.Sprintf("    %d. %s", i+1, rule))
			}
		}
	}
	return out
}

// JobLines describes the running jobs for the jobs view.
func (g *Game) JobLines() []string {
	if len(g.jobs) == 0 {
		out := []string{"No jobs running. Stations are on their postures (reactive only)."}
		if g.Role == Captain {
			out = append(out, "Give an objective as a pipeline:")
			for _, o := range objectives {
				out = append(out, fmt.Sprintf("  %-7s %s", o.Name, o.Summary))
			}
			out = append(out, "e.g.  sens | ew find     sens | tac | helm attack     help task")
		}
		return out
	}
	var out []string
	for _, j := range g.jobs {
		out = append(out, fmt.Sprintf("JOB %d  %s  (since T+%03d)", j.ID, j.Pipeline(), j.Started))
		for _, l := range g.jobLinks(j) {
			out = append(out, "  link: "+l)
		}
		for _, r := range j.Members {
			st := g.stations[r]
			doing := "ready"
			switch {
			case !g.Autonomous(r):
				doing = "manned by you"
				if st.cue != "" {
					doing += ": job wants " + st.cue
				}
			case st.current != nil:
				doing = st.current.String()
			case st.blocked != "":
				doing = st.blocked
			}
			out = append(out, fmt.Sprintf("  %-4s %s", r.Short(), doing))
		}
	}
	return out
}
