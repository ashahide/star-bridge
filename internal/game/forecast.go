package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// The forecast answers "what happens at the end of this tick, and soon?"
// It is built ONLY from what the ship knows: our own state and orders, our
// officers' plans, Sensors' tracks and what EW hears. It never reads the
// enemy's true state.

// Source tags who is behind an action.
const (
	TagYou  = "YOU"  // a direct order (yours, or the captain's)
	TagAuto = "AUTO" // an officer's posture
	TagLink = "LINK" // a standing link's cue
)

// ForecastLine is one line of the forecast.
type ForecastLine struct {
	Tag   string // YOU, AUTO, JOB n, or "" for observations
	Who   string // station short name, contact designation, or "SHIP"
	Text  string
	Level Level
	Enemy bool // about the contact, from our sensors
}

func (f ForecastLine) String() string {
	tag := ""
	if f.Tag != "" {
		tag = "[" + f.Tag + "]"
	}
	return fmt.Sprintf("%-7s %-4s %s", tag, f.Who, f.Text)
}

// assumedMissileRange is what we assume a frigate-class contact can launch
// from: our own class's figure. Until Sensors identifies it, it is a guess.
const assumedMissileRange = 250e3

// Forecast lists what will happen next tick, threats first.
func (g *Game) Forecast() []ForecastLine {
	var threats, ours, ship []ForecastLine
	threats = g.enemyForecast()

	for r := Captain; r < NumRoles; r++ {
		if l, ok := g.stationForecast(r); ok {
			ours = append(ours, l)
		}
	}
	ship = g.shipForecast()
	out := []ForecastLine{{Who: "XO", Text: g.outlook(), Level: g.outlookLevel()}}
	out = append(out, threats...)
	out = append(out, ours...)
	return append(out, ship...)
}

// outlook is the XO's "if you do nothing" line.
func (g *Game) outlook() string {
	var jobs []string
	for _, j := range g.jobs {
		jobs = append(jobs, fmt.Sprintf("%s (job %d)", j.Objective.Name, j.ID))
	}
	running := "No jobs"
	if len(jobs) > 0 {
		running = "Running: " + strings.Join(jobs, ", ")
	}
	if len(g.links) > 0 {
		var ln []string
		for _, k := range g.links {
			ln = append(ln, k.Name())
		}
		running += "; links " + strings.Join(ln, ", ")
	}
	attack := g.running("attack")
	switch {
	case attack != nil && !g.WeaponsFree:
		return running + ". Weapons HOLD: the attack closes but will not fire."
	case attack != nil:
		return running + ". Tactical fires at Pk ≥ 40%; everyone else reacts."
	case g.xo.phase == PhaseSearch && g.running("find") == nil:
		return running + ". Nobody is hunting: Sensors only listens."
	case g.xo.phase >= PhaseContact:
		return running + ". Nobody will attack: officers only react to threats."
	}
	return running + "."
}

func (g *Game) outlookLevel() Level {
	if g.running("attack") == nil && g.xo.phase >= PhaseClosing && g.xo.phase != PhaseWithdrawing {
		return Caution
	}
	return Info
}

// orderTag is the source tag of an order.
func orderTag(o *Order) string {
	switch {
	case o.Job > 0:
		return fmt.Sprintf("JOB %d", o.Job)
	case o.Link:
		return TagLink
	case o.Auto:
		return TagAuto
	default:
		return TagYou
	}
}

func (g *Game) stationForecast(r Role) (ForecastLine, bool) {
	st := g.stations[r]
	l := ForecastLine{Who: r.Short()}
	if c := st.current; c != nil {
		l.Tag = orderTag(c)
		left := c.Remaining(g.Tick)
		when := "done next tick"
		if left > 1 {
			when = fmt.Sprintf("%s left", fmtTicks(left))
		}
		l.Text = fmt.Sprintf("%s (%s)", c, when)
		if n := len(st.queue); n > 0 {
			l.Text += fmt.Sprintf(", then %s", st.queue[0])
		}
		return l, true
	}
	if r == Captain {
		return l, false
	}
	if !g.Autonomous(r) {
		l.Tag = TagYou
		l.Text = "idle: waiting for your order"
		if j := g.JobOf(r); j != nil && st.cue != "" {
			l.Text = fmt.Sprintf("idle; job %d wants %s", j.ID, st.cue)
			l.Level = Caution
		}
		return l, true
	}
	pl := g.plan(r)
	if pl.Def == nil {
		if pl.Blocked != "" {
			l.Tag, l.Text, l.Level = TagAuto, pl.Blocked, Caution
			if pl.Job != nil {
				l.Tag = fmt.Sprintf("JOB %d", pl.Job.ID)
			}
			return l, true
		}
		return l, false // idle with nothing to do: not worth a line
	}
	l.Tag = TagAuto
	switch {
	case pl.Job != nil:
		l.Tag = fmt.Sprintf("JOB %d", pl.Job.ID)
	case pl.LinkName != "":
		l.Tag = TagLink
	}
	l.Text = fmt.Sprintf("will %s: %s", pl.Def.describe(pl.Args), pl.Rule.Why)
	return l, true
}

// enemyForecast projects the contact and its missiles from our tracks.
func (g *Game) enemyForecast() []ForecastLine {
	var out []ForecastLine
	s := g.Ship

	// Missiles: Sensors sees their motors.
	if n, nearest := g.inboundMissiles(); n > 0 {
		eta := g.missileETA()
		text := fmt.Sprintf("%d missile(s) inbound, nearest %s", n, fmtDist(nearest))
		if eta >= 0 {
			text += fmt.Sprintf(", impact in ~%s", fmtTicks(eta))
		}
		def := []string{}
		if s.PDArmed {
			def = append(def, "PD armed")
		} else {
			def = append(def, "PD NOT armed")
		}
		if d := decoysOut(g); d > 0 {
			def = append(def, fmt.Sprintf("%.0f decoy(s) out", d))
		}
		out = append(out, ForecastLine{Who: "MSL", Text: text + " (" + strings.Join(def, ", ") + ")", Level: Warning, Enemy: true})
	}

	id, tr := g.primaryContact()
	if tr == nil {
		text := "No contact held."
		if g.lastContact > 0 {
			text = fmt.Sprintf("No contact held (last seen T+%03d).", g.lastContact)
		}
		return append(out, ForecastLine{Who: "C?", Text: text, Enemy: true})
	}
	name := Designation(id)
	heard := g.intel.emissions[id]

	// Where it will be at the end of the tick, if it holds its course.
	next := tr.Pos.Add(tr.Vel.Scale(sim.Dt))
	myNext := s.Pos.Add(s.Vel.Scale(sim.Dt))
	r0, r1 := tr.Pos.Dist(s.Pos), next.Dist(myNext)
	closing := closingSpeed(g)
	verb := "closing"
	if closing < 0 {
		verb = "opening"
	}
	out = append(out, ForecastLine{Who: name, Enemy: true, Text: fmt.Sprintf("~%s next tick (%s %.0f m/s; ±%s)",
		fmtDist(r1), verb, math.Abs(closing), fmtDist(tr.PosSigma()))})

	if heard.FCLockOnUs {
		out = append(out, ForecastLine{Who: name, Enemy: true, Level: Warning, Text: "has a fire-control lock on us: expect slugs"})
	}
	if heard.Jamming {
		out = append(out, ForecastLine{Who: name, Enemy: true, Level: Caution, Text: "is jamming our radar"})
	}

	// Crossings we can predict from the track.
	if closing > 0 {
		cross := func(rng float64, what string) {
			if r0 > rng {
				t := int(math.Ceil((r0 - rng) / closing / sim.Dt))
				if t <= 15 {
					out = append(out, ForecastLine{Who: name, Enemy: true, Level: Caution, Text: fmt.Sprintf("inside %s (%s) in ~%s", fmtDist(rng), what, fmtTicks(t))})
				}
			}
		}
		guess := "if a frigate like us"
		if a := g.intel.analysis[id]; a != nil && strings.Contains(a.Class, "frigate") {
			guess = "frigate"
		}
		cross(assumedMissileRange, "its missile range, "+guess)
		cross(150e3, "railgun range")
	}
	if _, t, d, ok := g.cpa(); ok && t > 0 && t < 20*sim.Dt {
		out = append(out, ForecastLine{Who: name, Enemy: true, Text: fmt.Sprintf("closest approach %s in ~%s if both hold course", fmtDist(d), fmtTicks(int(math.Ceil(t/sim.Dt))))})
	}
	return out
}

// missileETA is ticks until the nearest visible inbound missile reaches us
// at its current closing speed (-1 if none is closing).
func (g *Game) missileETA() int {
	best := -1
	for _, m := range g.World.MissilesInbound(g.Ship.ID) {
		if sim.Occluded(g.World.Bodies, g.Ship.Pos, m.Pos, g.World.Time()) {
			continue
		}
		rel := m.Pos.Sub(g.Ship.Pos)
		closing := -rel.Dot(m.Vel.Sub(g.Ship.Vel)) / math.Max(rel.Len(), 1)
		if closing <= 0 {
			continue
		}
		t := int(math.Ceil(rel.Len() / closing / sim.Dt))
		if best < 0 || t < best {
			best = t
		}
	}
	return best
}

// shipForecast covers our own physics: heat, guns, hull.
func (g *Game) shipForecast() []ForecastLine {
	s := g.Ship
	var out []ForecastLine
	proj := s.ProjectThermal(s.ReactorSet, s.RadiatorsDeployed, 40)
	if len(proj) > 0 {
		next := proj[0]
		text := fmt.Sprintf("coolant %.0f → %.0f K", s.CoolantT, next)
		lvl := Info
		switch n := ticksTo(proj, sim.TempDamage); {
		case n > 0 && n <= 10:
			text += fmt.Sprintf("; heat damage in ~%s at these settings", fmtTicks(n))
			lvl = Warning
		case n > 0:
			text += fmt.Sprintf("; heat damage in ~%s", fmtTicks(n))
			lvl = Caution
		}
		if math.Abs(next-s.CoolantT) >= 3 || lvl > Info {
			out = append(out, ForecastLine{Who: "SHIP", Text: text, Level: lvl})
		}
	}
	shots := int(s.CapE / s.Spec.ShotEnergy)
	if s.Charging && s.CapE < s.Spec.CapMax {
		nextE := math.Min(s.Spec.CapMax, s.CapE+s.Spec.ChargePower*sim.Dt*s.Satisfaction[sim.LoadWeapons])
		if n := int(nextE / s.Spec.ShotEnergy); n > shots {
			out = append(out, ForecastLine{Who: "SHIP", Text: fmt.Sprintf("guns: %d slug(s) ready next tick", n)})
		}
	}
	if j := g.JobOf(Tactical); j != nil && j.Objective.Name == "attack" && !g.WeaponsFree {
		out = append(out, ForecastLine{Who: "SHIP", Level: Caution, Text: "weapons HOLD: the attack will not fire (@tac roe free)"})
	}
	return out
}

// ForecastLines renders the forecast as text.
func (g *Game) ForecastLines() []string {
	var out []string
	for _, l := range g.Forecast() {
		out = append(out, l.String())
	}
	return out
}
