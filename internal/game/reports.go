package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Report is a station's synthesized summary for the captain (design §3): a
// status level, a headline, a few key figures and a recommendation. It is a
// snapshot: Tick says how old it is.
type Report struct {
	Station  Role
	Tick     int
	Level    Level
	Headline string
	Figures  []string
	Advice   string
	// Detail is the extra material an officer gives in a full briefing.
	Detail []string
	// Contact is Sensors' track as of the report (for the captain's plot).
	Contact *sim.Track
}

// Report returns the latest report from station r.
func (g *Game) Report(r Role) Report { return g.reports[r] }

func (g *Game) refreshReports() {
	for r := Helm; r < NumRoles; r++ {
		g.reports[r] = g.makeReport(r)
	}
}

func (g *Game) makeReport(r Role) Report {
	var rep Report
	switch r {
	case Helm:
		rep = g.helmReport()
	case Tactical:
		rep = g.tacticalReport()
	case Engineering:
		rep = g.engineeringReport()
	case Sensors:
		rep = g.sensorsReport()
	case EW:
		rep = g.ewReport()
	}
	rep.Station, rep.Tick = r, g.Tick
	g.doctrineReport(r, &rep)
	return rep
}

// doctrineReport adds the officer's posture, anything doctrine is held back
// from doing, and posture conflicts (design §4.7).
func (g *Game) doctrineReport(r Role, rep *Report) {
	if !g.Autonomous(r) {
		return
	}
	line := "Posture " + strings.ToUpper(g.PostureOf(r))
	if j := g.JobOf(r); j != nil {
		line = fmt.Sprintf("On job %d: %s (posture %s set aside)", j.ID, j.Pipeline(), strings.ToUpper(g.PostureOf(r)))
	}
	if h := g.Held(r); len(h) > 0 {
		line += "; holding your " + strings.Join(h, ", ")
	}
	rep.Figures = append(rep.Figures, line)
	if b := g.Blocked(r); b != "" {
		raise(&rep.Level, Caution)
		rep.Figures = append(rep.Figures, "Doctrine "+b)
	}
	for _, c := range g.postureConflicts()[r] {
		raise(&rep.Level, Caution)
		rep.Figures = append(rep.Figures, "Conflict: "+c)
	}
}

func raise(l *Level, to Level) {
	if to > *l {
		*l = to
	}
}

// cpa returns time (s) and distance of closest approach to the primary
// contact from Sensors' track.
func (g *Game) cpa() (id int, t, d float64, ok bool) {
	id, tr := g.primaryContact()
	if tr == nil {
		return -1, 0, 0, false
	}
	t, d = sim.ClosestApproach(tr.Pos.Sub(g.Ship.Pos), tr.Vel.Sub(g.Ship.Vel))
	return id, t, d, true
}

func (g *Game) helmReport() Report {
	s := g.Ship
	rep := Report{Headline: fmt.Sprintf("Heading %s, %s.", fmtBearing(s.Heading), fmtSpeed(s.Vel.Len()))}
	fuel := s.Fuel / s.Spec.FuelMax
	rep.Figures = []string{
		fmt.Sprintf("Fuel %s, Δv %s", fmtPct(fuel), fmtSpeed(s.DeltaV())),
		fmt.Sprintf("Throttle %s%s", fmtPct(s.Throttle), map[bool]string{true: ", evasive", false: ""}[s.Evasive]),
	}
	if fuel < 0.2 {
		raise(&rep.Level, Caution)
		rep.Advice = "Fuel is low: conserve burns."
	}
	if id, t, d, ok := g.cpa(); ok {
		rep.Figures = append(rep.Figures, fmt.Sprintf("%s closest approach %s in %s", Designation(id), fmtDist(d), fmtTicks(int(t/sim.Dt))))
		if d < 30e3 && t < 15*sim.Dt {
			raise(&rep.Level, Warning)
			rep.Advice = fmt.Sprintf("%s passes within %s: recommend a course change or evasive.", Designation(id), fmtDist(d))
		}
	}
	if g.Beacon != nil {
		d := g.Ship.Pos.Dist(g.BeaconPos())
		rep.Figures = append(rep.Figures, fmt.Sprintf("Beacon %s (zone %s), closing %s", fmtDist(d), fmtDist(ZoneRadius), fmtSpeed(beaconClosing(g))))
		switch {
		case d > ZoneRadius:
			raise(&rep.Level, Critical)
			rep.Advice = fmt.Sprintf("Outside the patrol zone for %s: turn for the beacon now!", fmtTicks(g.outsideTicks))
		case d > 400e3:
			raise(&rep.Level, Warning)
			rep.Advice = "Near the edge of the patrol zone: recommend returning toward the beacon."
		}
	}
	if rep.Advice == "" {
		rep.Advice = "Holding course."
	}
	if b := sim.DominantBody(g.World.Bodies, s.Pos, g.World.Time()); b != nil {
		o := sim.OrbitAbout(b, s.Pos, s.Vel, g.World.Time())
		rep.Detail = append(rep.Detail, orbitLines(o)...)
		if !o.Escape && o.PeriapsisAltitude() < 0 {
			raise(&rep.Level, Critical)
			rep.Advice = fmt.Sprintf("Collision course with %s! Burn radial-out or prograde.", b.Name)
		}
	}
	rep.Detail = append(rep.Detail, fmt.Sprintf("Mass %.0f t, max accel %.2f m/s²", s.Mass()/1e3, s.MaxAccel()))
	return rep
}

func (g *Game) beaconLines() []string {
	if g.Beacon == nil {
		return []string{"There is no patrol beacon on this mission."}
	}
	rel := g.BeaconPos().Sub(g.Ship.Pos)
	out := []string{
		fmt.Sprintf("Beacon bearing %s, %s; patrol zone edge at %s.", fmtBearing(rel.Angle()), fmtDist(rel.Len()), fmtDist(ZoneRadius)),
		fmt.Sprintf("Relative speed %s, closing %s.", fmtSpeed(g.Ship.Vel.Sub(g.BeaconVel()).Len()), fmtSpeed(beaconClosing(g))),
	}
	if g.outsideTicks > 0 {
		out = append(out, fmt.Sprintf("OUTSIDE THE ZONE for %s of %d allowed.", fmtTicks(g.outsideTicks), ZoneGraceTicks))
	}
	return out
}

func orbitLines(o sim.Orbit) []string {
	if o.Escape {
		return []string{fmt.Sprintf("Escape trajectory from %s, periapsis %s altitude", o.Body.Name, fmtDist(o.PeriapsisAltitude()))}
	}
	return []string{
		fmt.Sprintf("Orbit of %s: periapsis %s alt, apoapsis %s alt", o.Body.Name, fmtDist(o.PeriapsisAltitude()), fmtDist(o.Apoapsis-o.Body.Radius)),
		fmt.Sprintf("Eccentricity %.3f, period %s", o.Ecc, fmtTicks(int(o.Period/sim.Dt))),
	}
}

// tacticalPk is Tactical's estimate of a single slug's hit chance on its FC
// track (0 if no track). Radius is a guess: Tactical assumes stowed radiators.
func (g *Game) tacticalPk() (pk, tof float64) {
	return sim.EstimatePk(g.Ship, g.Ship.FCTrack, g.Ship.Spec.Radius, 0.5)
}

func (g *Game) tacticalReport() Report {
	s := g.Ship
	shots := int(s.CapE / s.Spec.ShotEnergy)
	rep := Report{}
	roe := map[bool]string{true: "FREE", false: "HOLD"}[g.WeaponsFree]
	rep.Figures = []string{
		fmt.Sprintf("Caps %s (%d slugs ready)%s, missiles %d", fmtPct(s.CapE/s.Spec.CapMax), shots, map[bool]string{true: ", charging", false: ""}[s.Charging], s.Missiles),
		fmt.Sprintf("Weapons %s, point defense %s", roe, map[bool]string{true: "armed", false: "safe"}[s.PDArmed]),
	}
	fc := s.FCTrack
	sensID, sensTr := g.primaryContact()
	switch {
	case fc == nil || !fc.Valid:
		rep.Headline = "No fire-control track."
		if sensTr != nil {
			rep.Advice = fmt.Sprintf("Request Sensors hand off %s.", Designation(sensID))
		}
	default:
		pk, tof := g.tacticalPk()
		rep.Headline = fmt.Sprintf("FC track %s ±%s, est. Pk %s per slug.", Designation(s.FCTarget), fmtDist(fc.PosSigma()), fmtPct(pk))
		rep.Figures = append(rep.Figures, fmt.Sprintf("Range %s, flight time %.1f s, FC radar %s", fmtDist(fc.Pos.Dist(s.Pos)), tof, map[bool]string{true: "LOCKED", false: "off"}[s.FCLock]))
		switch {
		case pk >= 0.5 && !g.WeaponsFree:
			rep.Advice = fmt.Sprintf("Firing solution at %s: request weapons free.", fmtPct(pk))
		case pk >= 0.5 && shots == 0:
			rep.Advice = "Good solution but capacitors are empty: charge."
		case pk < 0.2 && !s.FCLock:
			rep.Advice = "Solution too weak: lock fire-control radar (emits) or get a fresh hand-off."
		case pk < 0.2:
			rep.Advice = "Solution weak: close the range or wait for the lock to settle."
		}
		rep.Detail = append(rep.Detail, fmt.Sprintf("Track age %.0f s, velocity ±%s", fc.Age(g.World.Time()), fmtSpeed(fc.VelSigma())))
	}
	if n, near := g.inboundMissiles(); n > 0 {
		raise(&rep.Level, Warning)
		rep.Headline = fmt.Sprintf("%d missile(s) inbound, nearest %s!", n, fmtDist(near))
		if !s.PDArmed {
			raise(&rep.Level, Critical)
			rep.Advice = "Arm point defense!"
		}
	}
	if rep.Advice == "" && !s.Charging && shots < 4 {
		rep.Advice = "Recommend charging capacitors."
	}
	return rep
}

// ticksTo is the first projected tick at which temps reaches limit (-1: never).
func ticksTo(temps []float64, limit float64) int {
	for i, t := range temps {
		if t >= limit {
			return i + 1
		}
	}
	return -1
}

func (g *Game) engineeringReport() Report {
	s := g.Ship
	trend := g.history.trend(3, func(x Snapshot) float64 { return x.CoolantT })
	rep := Report{Headline: fmt.Sprintf("Coolant %.0f K (%s), reactor %s.", s.CoolantT, signedRate(trend, "K"), fmtPct(s.ReactorPe/s.Spec.MaxPe))}
	demand := s.TotalDemand()
	rep.Figures = []string{
		fmt.Sprintf("Power %s of %s demand", fmtPower(s.ReactorPe), fmtPower(demand)),
		fmt.Sprintf("Radiators %s, %d coolant flushes", map[bool]string{true: "deployed", false: "stowed"}[s.RadiatorsDeployed], s.Flushes),
	}
	switch {
	case s.CoolantT >= sim.TempDamage:
		rep.Level = Critical
	case s.CoolantT >= sim.TempWarning:
		rep.Level = Warning
	}
	proj := s.ProjectThermal(s.ReactorSet, s.RadiatorsDeployed, 30)
	if n := ticksTo(proj, sim.TempDamage); n > 0 {
		raise(&rep.Level, Caution)
		rep.Figures = append(rep.Figures, fmt.Sprintf("Critical heat in ~%s at current settings", fmtTicks(n)))
		if n <= 10 {
			raise(&rep.Level, Warning)
			if !s.RadiatorsDeployed {
				rep.Advice = "Deploy radiators or cut the reactor, or we start cooking."
			} else {
				rep.Advice = "Reduce reactor output or flush coolant."
			}
		}
	}
	if s.Scrammed {
		raise(&rep.Level, Critical)
		rep.Headline = fmt.Sprintf("REACTOR SCRAMMED. Coolant %.0f K.", s.CoolantT)
		rep.Advice = "Restart the reactor once coolant is below 1,100 K."
	}
	if demand > s.ReactorPe*1.001 {
		raise(&rep.Level, Caution)
		if rep.Advice == "" {
			rep.Advice = fmt.Sprintf("Power deficit of %s: raise the reactor or shed loads.", fmtPower(demand-s.ReactorPe))
		}
	}
	var damaged []string
	worst, worstSys := 1.0, sim.Subsystem(0)
	for i, v := range s.Integrity {
		if v < 1 {
			damaged = append(damaged, fmt.Sprintf("%s %s", sim.Subsystem(i), fmtPct(v)))
			if v < worst {
				worst, worstSys = v, sim.Subsystem(i)
			}
		}
	}
	if len(damaged) > 0 {
		raise(&rep.Level, Caution)
		rep.Figures = append(rep.Figures, "Damage: "+strings.Join(damaged, ", "))
		if rep.Advice == "" {
			rep.Advice = fmt.Sprintf("Recommend repairs on %s.", strings.ToLower(worstSys.String()))
		}
	}
	rep.Figures = append(rep.Figures, fmt.Sprintf("Hull %.0f%%", s.Hull))
	if rep.Advice == "" {
		rep.Advice = "All systems nominal."
	}
	for l := sim.Load(0); l < sim.NumLoads; l++ {
		rep.Detail = append(rep.Detail, fmt.Sprintf("%-12s %8s  %s", l, fmtPower(s.Demand[l]), fmtPct(s.Satisfaction[l])))
	}
	return rep
}

func (g *Game) sensorsReport() Report {
	rep := Report{}
	ids := g.contactIDs()
	if len(ids) == 0 {
		rep.Headline = "No contacts."
		rep.Advice = "Passive watch. An active scan would reach further but reveal us."
	} else {
		id := ids[0]
		tr := g.Ship.Tracks[id]
		rel := tr.Pos.Sub(g.Ship.Pos)
		closing := -rel.Dot(tr.Vel.Sub(g.Ship.Vel)) / math.Max(rel.Len(), 1)
		rep.Headline = fmt.Sprintf("%s bearing %s, %s, ±%s.", Designation(id), fmtBearing(rel.Angle()), fmtDist(rel.Len()), fmtDist(tr.PosSigma()))
		rep.Contact = tr.Clone()
		rep.Figures = []string{
			fmt.Sprintf("Closing at %s, last update %.0f s ago", fmtSpeed(closing), tr.Age(g.World.Time())),
		}
		if a := g.intel.analysis[id]; a != nil {
			rep.Figures = append(rep.Figures, fmt.Sprintf("Classified T+%03d: %s", a.Tick, a.Class))
		} else {
			rep.Figures = append(rep.Figures, "Unclassified")
		}
		raise(&rep.Level, Caution)
		switch {
		case tr.PosSigma() > 5e3:
			rep.Advice = "Track is soft: recommend an active scan (reveals us)."
		case g.intel.analysis[id] == nil:
			rep.Advice = "Track is good enough to analyze the contact."
		case g.Ship.FCTrack == nil:
			rep.Advice = "Ready to hand off to Tactical."
		}
		if len(ids) > 1 {
			rep.Figures = append(rep.Figures, fmt.Sprintf("%d contacts total", len(ids)))
		}
	}
	if n, near := g.inboundMissiles(); n > 0 {
		rep.Level = Critical
		rep.Figures = append(rep.Figures, fmt.Sprintf("%d missile(s) inbound, nearest %s", n, fmtDist(near)))
	}
	if rep.Advice == "" {
		rep.Advice = "Maintaining track."
	}
	return rep
}

func (g *Game) ewReport() Report {
	s := g.Ship
	rep := Report{Headline: fmt.Sprintf("We are detectable to ~%s.", fmtDist(detectionRange(s)))}
	rep.Figures = []string{
		fmt.Sprintf("IR %.2g W, EM %.2g W%s", s.IRSignature(), s.EMSignature(), map[bool]string{true: ", EMCON", false: ""}[s.EMCON]),
		fmt.Sprintf("Jamming %s, ECCM %s, decoys %d", onOffStr(s.Jamming), onOffStr(s.ECCM), s.Decoys),
	}
	for _, id := range g.contactIDsAll() {
		em, ok := g.intel.emissions[id]
		if !ok {
			continue
		}
		var what []string
		if em.Radar {
			what = append(what, "search radar")
		}
		if em.Jamming {
			what = append(what, "jamming")
		}
		if em.FCLockOnUs {
			what = append(what, "FIRE-CONTROL LOCK ON US")
			raise(&rep.Level, Warning)
			rep.Advice = "We are targeted: recommend jamming and decoys."
		}
		if len(what) > 0 {
			raise(&rep.Level, Caution)
			rep.Figures = append(rep.Figures, fmt.Sprintf("%s emitting: %s", Designation(id), strings.Join(what, ", ")))
		}
	}
	if sa := g.latestSignal(); sa != nil {
		rep.Detail = append(rep.Detail, fmt.Sprintf("Signal analysis T+%03d: their track on us ±%s", sa.Tick, fmtDist(sa.TrackSigma)))
	}
	if _, tr := g.primaryContact(); tr != nil && rep.Advice == "" {
		if s.RadiatorsDeployed {
			rep.Advice = "Radiators make us bright in IR: stow them to stay dark."
		} else if s.SensorsActive || s.FCLock {
			rep.Advice = "Our radar is giving us away."
		}
	}
	if rep.Advice == "" {
		rep.Advice = "No threats emitting."
	}
	return rep
}

func onOffStr(b bool) string { return map[bool]string{true: "on", false: "off"}[b] }

// contactIDsAll lists every other ship ID EW might hear, in order.
func (g *Game) contactIDsAll() []int {
	var ids []int
	for _, o := range g.World.Ships {
		if o != g.Ship {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

func (g *Game) latestSignal() *signalAnalysis {
	var best *signalAnalysis
	for _, id := range g.contactIDsAll() {
		if sa := g.intel.signal[id]; sa != nil && (best == nil || sa.Tick > best.Tick) {
			best = sa
		}
	}
	return best
}

// ReportLines renders a report for display (compact or full briefing).
func (rep Report) Lines(full bool) []string {
	lines := []string{rep.Headline}
	lines = append(lines, rep.Figures...)
	if full {
		lines = append(lines, rep.Detail...)
	}
	if rep.Advice != "" {
		lines = append(lines, "Recommend: "+rep.Advice)
	}
	return lines
}
