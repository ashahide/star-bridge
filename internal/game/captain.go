package game

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// relayDef is the captain passing an order to a station: one tick of the
// captain's attention, then the station receives it (design §4.1).
var relayDef = &OrderDef{
	Verb: "relay", Role: Captain, Captain: true, Base: 1,
	Complete: func(g *Game, o *Order) {
		in := o.Relay
		in.Issued = g.Tick
		if err := g.Check(in.Def, in.Args); err != nil {
			g.logf(in.Station, Caution, "%s: unable to %s: %v.", in.Station.Short(), in, err)
			return
		}
		// Acknowledge before enqueueing: an order that acts on start (fire)
		// logs its results during enqueue.
		if o.Station == Captain {
			g.logf(in.Station, Info, "%s acknowledges: %s.", in.Station.Short(), in)
		} else {
			g.logf(in.Station, Info, "%s → %s: request received, %s.", o.Station.Short(), in.Station.Short(), in)
		}
		if _, err := g.enqueue(in); err != nil {
			g.logf(in.Station, Caution, "%s: %v.", in.Station.Short(), err)
		}
	},
}

var stationArg = Arg{Name: "station", Enum: []string{"helm", "tac", "eng", "sens", "ew"}}

func stationOf(s string) Role {
	r, _ := ParseStation(s)
	return r
}

// postureTarget is a station or the whole ship.
var postureTarget = Arg{Name: "station", Enum: []string{"helm", "tac", "eng", "sens", "ew", "ship"}}

// resolvePosture validates a posture order: (station, posture name).
func (g *Game) resolvePosture(target, name string) (map[Role]string, error) {
	if target == "ship" {
		sp, err := findShipPosture(name)
		if err != nil {
			return nil, err
		}
		return sp.Set, nil
	}
	r := stationOf(target)
	if !g.Autonomous(r) {
		return nil, fmt.Errorf("%s is manned by you", r)
	}
	p, err := FindPosture(r, name)
	if err != nil {
		return nil, err
	}
	return map[Role]string{r: p.Name}, nil
}

func captainOrders() {
	linkOrders()
	def(&OrderDef{
		Verb: "posture", Role: Captain, Captain: true, Summary: "Set a station's doctrine posture, or the whole ship's (2 ticks)",
		Args: []Arg{postureTarget, {Name: "posture", Free: true}},
		Physical: func(_ *Game, v []Value) int {
			if v[0].S == "ship" {
				return 2
			}
			return 1
		},
		Check: func(g *Game, v []Value) error {
			_, err := g.resolvePosture(v[0].S, v[1].S)
			return err
		},
		Complete: func(g *Game, o *Order) {
			set, err := g.resolvePosture(o.Args[0].S, o.Args[1].S)
			if err != nil {
				return
			}
			if o.Args[0].S == "ship" {
				sp, _ := findShipPosture(o.Args[1].S)
				g.logf(Captain, Info, "Captain: ship posture %s.", strings.ToUpper(sp.Name))
			}
			for r := Helm; r < NumRoles; r++ {
				if name, ok := set[r]; ok && g.Autonomous(r) {
					g.setPosture(r, name)
					g.logf(r, Info, "%s: posture %s, aye.", r.Short(), strings.ToUpper(name))
				}
			}
		},
		Describe: func(v []Value) string { return "posture " + v[0].S + " " + v[1].S },
	})
	def(&OrderDef{
		Verb: "task", Role: Captain, Captain: true,
		Summary: "Give stations an objective: sens | tac | helm attack (1 tick, 2 for 3+ stations)",
		Args:    []Arg{{Name: "objective", Enum: objectiveNames()}, {Name: "stations", Free: true}},
		Physical: func(_ *Game, v []Value) int {
			if m, err := parsePipeline(v[1].S); err == nil && len(m) >= 3 {
				return 2
			}
			return 1
		},
		Check: func(g *Game, v []Value) error {
			_, _, err := g.checkJob(v[0].S, v[1].S)
			return err
		},
		Complete: func(g *Game, o *Order) {
			if obj, members, err := g.checkJob(o.Args[0].S, o.Args[1].S); err == nil {
				g.startJob(obj, members)
			}
		},
		Describe: func(v []Value) string {
			m, _ := parsePipeline(v[1].S)
			return (&Job{Objective: &Objective{Name: v[0].S}, Members: m}).Pipeline()
		},
	})
	def(&OrderDef{
		Verb: "break", Role: Captain, Captain: true, Base: 1,
		Summary: "End a job: break 2, break attack, break all (stations return to their postures)",
		Args:    []Arg{{Name: "job", Free: true}},
		Check: func(g *Game, v []Value) error {
			_, err := g.findJob(v[0].S)
			return err
		},
		Complete: func(g *Game, o *Order) {
			jobs, _ := g.findJob(o.Args[0].S)
			for _, j := range jobs {
				g.endJob(j, fmt.Sprintf("Job %d (%s) stood down. Stations back on their postures.", j.ID, j.Pipeline()))
			}
		},
	})
	def(&OrderDef{
		Verb: "alert", Role: Captain, Captain: true, Base: 1, Summary: "Set alert condition (red: faster crew, more power, fatigue)",
		Args: []Arg{{Name: "condition", Enum: []string{"green", "yellow", "red"}}},
		Start: func(g *Game, o *Order) {
			g.Alert = map[string]Alert{"green": Green, "yellow": Yellow, "red": Red}[o.Args[0].S]
			g.logf(Captain, Info, "Captain: set condition %s throughout the ship.", g.Alert)
		},
	})
	def(&OrderDef{
		Verb: "roe", Role: Captain, Captain: true, Base: 1, Summary: "Weapons free or hold: Tactical may not fire or launch until free (also @tac roe)",
		Args: []Arg{{Name: "rule", Enum: []string{"hold", "free"}}},
		Start: func(g *Game, o *Order) {
			g.WeaponsFree = o.Args[0].S == "free"
			g.logf(Captain, Info, "Captain: weapons %s.", strings.ToUpper(o.Args[0].S))
		},
	})
	def(&OrderDef{
		Verb: "authorize", Role: Captain, Captain: true, Base: 1, Summary: "Engineering safety override (reactor >100%, no auto-SCRAM)",
		Args: []Arg{{Name: "override", Enum: []string{"on", "off"}}},
		Start: func(g *Game, o *Order) {
			g.Ship.Override = o.Args[0].S == "on"
			if !g.Ship.Override && g.Ship.ReactorSet > 1 {
				g.Ship.ReactorSet = 1
			}
			g.logf(Captain, Info, "Captain: engineering safety override %s.", strings.ToUpper(o.Args[0].S))
		},
		Describe: func(v []Value) string { return "authorize override " + v[0].S },
	})
	def(&OrderDef{
		Verb: "report", Role: Captain, Captain: true, Base: 1, Summary: "Status round: fresh reports from every station",
		Complete: func(g *Game, _ *Order) {
			g.refreshReports()
			g.logf(Captain, Info, "All stations have reported.")
		},
	})
	def(&OrderDef{
		Verb: "ask", Role: Captain, Captain: true, Base: 1, Summary: "Ask a station a specific question",
		Args: []Arg{stationArg, {Name: "topic", Free: true}, {Name: "key=value", Rest: true, Optional: true}},
		Check: func(g *Game, v []Value) error {
			_, _, err := findTopic(stationOf(v[0].S), v[1].S)
			if err != nil {
				return err
			}
			_, err = parseKV(v[2].S)
			return err
		},
		Complete: func(g *Game, o *Order) {
			r := stationOf(o.Args[0].S)
			t, _, _ := findTopic(r, o.Args[1].S)
			kv, _ := parseKV(o.Args[2].S)
			for _, line := range t.Answer(g, kv) {
				g.logf(r, Info, "%s: %s", r.Short(), line)
			}
		},
	})
	def(&OrderDef{
		Verb: "briefing", Role: Captain, Captain: true, Base: 2, Summary: "Full briefing from a station: figures, detail, advice",
		Args: []Arg{stationArg},
		Complete: func(g *Game, o *Order) {
			r := stationOf(o.Args[0].S)
			rep := g.makeReport(r)
			g.reports[r] = rep
			for _, line := range rep.Lines(true) {
				g.logf(r, rep.Level, "%s: %s", r.Short(), line)
			}
		},
	})
	def(&OrderDef{
		Verb: "crosscheck", Role: Captain, Captain: true, Base: 2, Summary: "Have two stations reconcile what they believe",
		Args: []Arg{stationArg, stationArg},
		Check: func(g *Game, v []Value) error {
			if v[0].S == v[1].S {
				return errors.New("pick two different stations")
			}
			return nil
		},
		Complete: func(g *Game, o *Order) {
			for _, line := range g.crosscheck(stationOf(o.Args[0].S), stationOf(o.Args[1].S)) {
				g.logf(Captain, Info, "%s", line)
			}
		},
	})
}

// --- Questions (ask) ---------------------------------------------------------

// Topic is a question a station can answer from its own knowledge.
type Topic struct {
	Name    string
	Summary string
	Answer  func(g *Game, kv map[string]string) []string
}

var topics = map[Role][]Topic{
	Helm: {
		{"cpa", "Closest approach to the contact", func(g *Game, _ map[string]string) []string {
			id, t, d, ok := g.cpa()
			if !ok {
				return []string{"No contact to compute an approach against."}
			}
			return []string{fmt.Sprintf("On present courses %s passes %s from us in %s (Sensors' track).", Designation(id), fmtDist(d), fmtTicks(int(math.Round(t/sim.Dt))))}
		}},
		{"fuel", "Fuel and Δv remaining", func(g *Game, _ map[string]string) []string {
			s := g.Ship
			full := s.Spec.MaxThrust / (s.Spec.Isp * sim.G0) * sim.Dt
			return []string{fmt.Sprintf("Fuel %s, Δv %s, about %s of full burn left.", fmtPct(s.Fuel/s.Spec.FuelMax), fmtSpeed(s.DeltaV()), fmtTicks(int(s.Fuel/full)))}
		}},
		{"periapsis", "Our orbit around the nearest body", func(g *Game, _ map[string]string) []string {
			b := sim.DominantBody(g.World.Bodies, g.Ship.Pos, g.World.Time())
			if b == nil {
				return []string{"We are in deep space; no body to orbit."}
			}
			return orbitLines(sim.OrbitAbout(b, g.Ship.Pos, g.Ship.Vel, g.World.Time()))
		}},
		{"beacon", "Where we are relative to the patrol beacon", func(g *Game, _ map[string]string) []string {
			return g.beaconLines()
		}},
	},
	Tactical: {
		{"pk", "Hit chance now, or at range=<km>", func(g *Game, kv map[string]string) []string {
			tr := g.Ship.FCTrack
			if tr == nil || !tr.Valid {
				return []string{"No fire-control track; I cannot estimate."}
			}
			pk, tof := g.tacticalPk()
			out := []string{fmt.Sprintf("Per slug: %s at %s (%.1f s flight).", fmtPct(pk), fmtDist(tr.Pos.Dist(g.Ship.Pos)), tof)}
			if r, ok := kv["range"]; ok {
				km, err := strconv.ParseFloat(strings.TrimSuffix(r, "km"), 64)
				if err == nil && km > 0 {
					hyp := tr.Clone()
					dir := tr.Pos.Sub(g.Ship.Pos).Norm()
					hyp.Pos = g.Ship.Pos.Add(dir.Scale(km * 1e3))
					pk2, _ := sim.EstimatePk(g.Ship, hyp, g.Ship.Spec.Radius, 0.5)
					out = append(out, fmt.Sprintf("With the same track quality at %.0f km: %s.", km, fmtPct(pk2)))
				}
			}
			return out
		}},
		{"magazine", "Weapons inventory", func(g *Game, _ map[string]string) []string {
			s := g.Ship
			return []string{fmt.Sprintf("%d slugs charged, %d missiles, point defense %s.", int(s.CapE/s.Spec.ShotEnergy), s.Missiles, map[bool]string{true: "armed", false: "safe"}[s.PDArmed])}
		}},
	},
	Engineering: {
		{"ticks-to-critical", "When we overheat, optionally at reactor=<pct> radiators=<deploy|stow>", func(g *Game, kv map[string]string) []string {
			s := g.Ship
			set, dep := s.ReactorSet, s.RadiatorsDeployed
			desc := "at current settings"
			if v, ok := kv["reactor"]; ok {
				if p, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64); err == nil {
					set = p / 100
					desc = fmt.Sprintf("at %.0f%% reactor", p)
				}
			}
			if v, ok := kv["radiators"]; ok {
				dep = strings.HasPrefix(v, "dep")
				desc += map[bool]string{true: ", radiators out", false: ", radiators stowed"}[dep]
			}
			proj := s.ProjectThermal(set, dep, 60)
			n := ticksTo(proj, sim.TempDamage)
			if n < 0 {
				return []string{fmt.Sprintf("%s we hold below critical; coolant reaches ~%.0f K in 60 ticks.", capitalize(desc), proj[len(proj)-1])}
			}
			return []string{fmt.Sprintf("%s we reach %.0f K in about %s.", capitalize(desc), sim.TempDamage, fmtTicks(n))}
		}},
		{"power-margin", "Power supply versus demand", func(g *Game, _ map[string]string) []string {
			s := g.Ship
			return []string{fmt.Sprintf("Producing %s, demand %s, margin %s.", fmtPower(s.ReactorPe), fmtPower(s.TotalDemand()), fmtPower(s.ReactorPe-s.TotalDemand()))}
		}},
	},
	Sensors: {
		{"track-confidence", "How good is our track?", func(g *Game, _ map[string]string) []string {
			id, tr := g.primaryContact()
			if tr == nil {
				return []string{"No contact."}
			}
			return []string{fmt.Sprintf("%s: position ±%s, velocity ±%s, %d updates, last %.0f s ago.", Designation(id), fmtDist(tr.PosSigma()), fmtSpeed(tr.VelSigma()), tr.Updates, tr.Age(g.World.Time()))}
		}},
		{"contact-class", "What is the contact?", func(g *Game, _ map[string]string) []string {
			id, _ := g.primaryContact()
			if a := g.intel.analysis[id]; id >= 0 && a != nil {
				return []string{fmt.Sprintf("As of T+%03d: %s. %s.", a.Tick, a.Class, capitalize(a.HullStatus))}
			}
			return []string{"Unknown. A deep analysis would take 3 ticks."}
		}},
	},
	EW: {
		{"detected-by", "Are we being tracked?", func(g *Game, _ map[string]string) []string {
			if sa := g.latestSignal(); sa != nil {
				return []string{fmt.Sprintf("As of T+%03d: their track on us about ±%s.", sa.Tick, fmtDist(sa.TrackSigma))}
			}
			return []string{fmt.Sprintf("No analysis yet. At our signature, a sensor like ours sees us from ~%s.", fmtDist(detectionRange(g.Ship)))}
		}},
		{"signature", "Our signatures", func(g *Game, _ map[string]string) []string {
			s := g.Ship
			return []string{fmt.Sprintf("IR %.2g W, EM %.2g W; detectable to ~%s.", s.IRSignature(), s.EMSignature(), fmtDist(detectionRange(s)))}
		}},
	},
}

// TopicsFor lists the questions a station can answer.
func TopicsFor(r Role) []Topic { return topics[r] }

func findTopic(r Role, name string) (Topic, int, error) {
	var match []int
	for i, t := range topics[r] {
		if t.Name == name {
			return t, i, nil
		}
		if strings.HasPrefix(t.Name, name) {
			match = append(match, i)
		}
	}
	if len(match) == 1 {
		return topics[r][match[0]], match[0], nil
	}
	names := make([]string, len(topics[r]))
	for i, t := range topics[r] {
		names[i] = t.Name
	}
	sort.Strings(names)
	return Topic{}, -1, fmt.Errorf("%s can answer: %s", r.Short(), strings.Join(names, ", "))
}

func parseKV(s string) (map[string]string, error) {
	kv := map[string]string{}
	for _, f := range strings.Fields(s) {
		k, v, ok := strings.Cut(f, "=")
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("expected key=value, got %q", f)
		}
		kv[k] = v
	}
	return kv, nil
}

// crosscheck surfaces disagreement between two stations' beliefs.
func (g *Game) crosscheck(a, b Role) []string {
	pair := map[Role]bool{a: true, b: true}
	switch {
	case pair[Sensors] && pair[Tactical]:
		id, st := g.primaryContact()
		fc := g.Ship.FCTrack
		switch {
		case st == nil && fc == nil:
			return []string{"SENS/TAC: neither of us holds a track."}
		case fc == nil:
			return []string{fmt.Sprintf("SENS/TAC: Sensors holds %s ±%s; Tactical has no track. A hand-off is needed.", Designation(id), fmtDist(st.PosSigma()))}
		case st == nil:
			return []string{fmt.Sprintf("SENS/TAC: Tactical is working from a track Sensors has lost (±%s). It is coasting.", fmtDist(fc.PosSigma()))}
		}
		gap := st.Pos.Dist(fc.Pos)
		allowed := 3 * math.Hypot(st.PosSigma(), fc.PosSigma())
		verdict := "consistent"
		if gap > allowed {
			verdict = "DISAGREE: one of the tracks is stale or seduced"
		}
		return []string{fmt.Sprintf("SENS/TAC: positions differ by %s (Sensors ±%s, Tactical ±%s, age %.0f s): %s.",
			fmtDist(gap), fmtDist(st.PosSigma()), fmtDist(fc.PosSigma()), fc.Age(g.World.Time()), verdict)}
	case pair[Engineering] && pair[Tactical]:
		s := g.Ship
		need := s.Spec.ChargePower
		margin := s.ReactorPe - s.TotalDemand()
		return []string{fmt.Sprintf("ENG/TAC: charging needs %s; bus margin is %s. %s", fmtPower(need), fmtPower(margin),
			map[bool]string{true: "We can support it.", false: "Something else has to give."}[margin >= 0 || s.Charging && s.Satisfaction[sim.LoadWeapons] >= 1])}
	case pair[Engineering] && pair[EW]:
		s := g.Ship
		dep := s.HeatRejection(s.CoolantT) / s.RadiatorArea() * s.Spec.RadAreaDeployed
		sto := s.HeatRejection(s.CoolantT) / s.RadiatorArea() * s.Spec.RadAreaStowed
		return []string{fmt.Sprintf("ENG/EW: radiators out radiate %.2g W (cool, bright); stowed %.2g W (dark, hot). That is %.0f× the IR signature.", dep, sto, dep/sto)}
	}
	return []string{fmt.Sprintf("%s/%s: we share nothing to reconcile.", a.Short(), b.Short())}
}

func objectiveNames() []string {
	var out []string
	for _, o := range objectives {
		out = append(out, o.Name)
	}
	return out
}
