package game

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Panel is a console view a role can bring up with `show` (free: viewing
// your own console costs no time). Panels only use the role's knowledge.
type Panel struct {
	Name    string
	Summary string
	Render  func(g *Game) []string
}

var panels = map[Role][]Panel{
	Captain: {
		{"reports", "Latest report from every station", (*Game).panelReports},
		{"crew", "What each station is doing", (*Game).panelCrew},
		{"map", "Plot from the last Sensors report, dead-reckoned", (*Game).panelPicture},
	},
	Helm: {
		{"nav", "Heading, velocity, fuel, closest approach", (*Game).panelNav},
		{"map", "Plot of the contact from Sensors' track", (*Game).panelHelmMap},
		{"orbit", "Orbit around the nearest body", (*Game).panelOrbit},
	},
	Tactical: {
		{"weapons", "Capacitors, magazine, fire-control solution", (*Game).panelWeapons},
		{"map", "Plot of the fire-control track and inbound missiles", (*Game).panelTacMap},
	},
	Engineering: {
		{"power", "Reactor and power bus", (*Game).panelPower},
		{"thermal", "Coolant loop, trend and projection", (*Game).panelThermal},
		{"damage", "Hull and subsystem integrity", (*Game).panelDamage},
	},
	Sensors: {
		{"contacts", "Tracked contacts", (*Game).panelContacts},
		{"track", "Primary track detail", (*Game).panelTrack},
		{"map", "Plot of every contact and inbound missile", (*Game).panelSensMap},
	},
	EW: {
		{"signature", "Our signatures and detectability", (*Game).panelSignature},
		{"emissions", "Emitters we can hear", (*Game).panelEmissions},
	},
}

// PanelsFor lists the panels a role can show.
func PanelsFor(r Role) []Panel { return panels[r] }

// FindPanel resolves a panel name (or unique prefix) for role r.
func FindPanel(r Role, name string) (Panel, error) {
	var match []Panel
	for _, p := range panels[r] {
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
	names := make([]string, 0, len(panels[r]))
	for _, p := range panels[r] {
		names = append(names, p.Name)
	}
	return Panel{}, fmt.Errorf("%s panels: %s", r, strings.Join(names, ", "))
}

// Dashboard is the compact always-visible summary for a role (design §7.2).
func (g *Game) Dashboard(r Role) []string {
	if r == Captain {
		return g.panelReportsCompact()
	}
	rep := g.makeReport(r)
	lines := rep.Lines(false)
	st := g.Status(r)
	if st.Current != nil {
		lines = append(lines, fmt.Sprintf("Working: %s (%s left), %d queued", st.Current, fmtTicks(st.Current.Remaining(g.Tick)), len(st.Queue)))
	}
	return lines
}

// --- Captain ---

func (g *Game) panelReportsCompact() []string {
	var out []string
	for r := Helm; r < NumRoles; r++ {
		rep := g.reports[r]
		out = append(out, fmt.Sprintf("%-4s T+%03d %s %s", r.Short(), rep.Tick, rep.Level.Symbol(), rep.Headline))
	}
	return out
}

func (g *Game) panelReports() []string {
	var out []string
	for r := Helm; r < NumRoles; r++ {
		rep := g.reports[r]
		out = append(out, fmt.Sprintf("%s (%s, as of T+%03d, %s old)", r, rep.Level, rep.Tick, fmtTicks(g.Tick-rep.Tick)))
		for _, l := range rep.Lines(false) {
			out = append(out, "  "+l)
		}
	}
	return out
}

func (g *Game) panelCrew() []string {
	out := []string{fmt.Sprintf("Alert %s, weapons %s, fatigue %.0f/100", g.Alert, map[bool]string{true: "FREE", false: "HOLD"}[g.WeaponsFree], g.Fatigue)}
	for r := Role(0); r < NumRoles; r++ {
		st := g.Status(r)
		doing := "idle"
		if st.Current != nil {
			doing = fmt.Sprintf("%s (%s left)", st.Current, fmtTicks(st.Current.Remaining(g.Tick)))
		}
		var q []string
		for _, o := range st.Queue {
			q = append(q, o.String())
		}
		job := g.JobOf(r)
		if st.Current != nil && st.Current.Auto {
			doing += " [doctrine]"
			if job != nil {
				doing = strings.Replace(doing, "[doctrine]", "[job]", 1)
			}
		}
		if job != nil {
			tag := fmt.Sprintf("JOB%d %s", job.ID, strings.ToUpper(job.Objective.Name))
			if !g.Autonomous(r) {
				tag += " (you)"
			}
			doing = fmt.Sprintf("%-14s %s", tag, doing)
		} else if p := g.PostureOf(r); p != "" {
			doing = fmt.Sprintf("%-14s %s", strings.ToUpper(p), doing)
		} else if r != Captain {
			doing = fmt.Sprintf("%-14s %s", "(you)", doing)
		}
		line := fmt.Sprintf("%-5s %s", r.Short(), doing)
		if len(q) > 0 {
			line += "; then " + strings.Join(q, ", ")
		}
		out = append(out, line)
	}
	return out
}

func (g *Game) panelPicture() []string {
	rep := g.reports[Sensors]
	tr := rep.Contact
	if tr == nil {
		return []string{fmt.Sprintf("No contact in the T+%03d Sensors report.", rep.Tick)}
	}
	// The captain's picture is as of the report: coast it to now, as a
	// plotting officer would, and say so.
	c := tr.Clone()
	c.PredictTo(g.World.Time())
	out := g.plot([]*sim.Track{c}, nil, 1)
	return append(out, fmt.Sprintf("◆ contact as of T+%03d report, dead-reckoned (±%s)", rep.Tick, fmtDist(c.PosSigma())))
}

func (g *Game) panelHelmMap() []string {
	_, tr := g.primaryContact()
	if tr == nil {
		return []string{"No contact. Heading " + fmtBearing(g.Ship.Heading) + "."}
	}
	return g.plot([]*sim.Track{tr}, nil, 0)
}

func (g *Game) panelTacMap() []string {
	var trs []*sim.Track
	if tr := g.Ship.FCTrack; tr != nil && tr.Valid {
		trs = append(trs, tr)
	}
	ms := g.missilePositions()
	if len(trs) == 0 && len(ms) == 0 {
		return []string{"No fire-control track."}
	}
	return g.plot(trs, ms, 0)
}

func (g *Game) panelSensMap() []string {
	var trs []*sim.Track
	for _, id := range g.contactIDs() {
		trs = append(trs, g.Ship.Tracks[id])
	}
	ms := g.missilePositions()
	if len(trs) == 0 && len(ms) == 0 {
		return []string{"No contacts."}
	}
	return g.plot(trs, ms, 0)
}

// missilePositions are inbound missiles Sensors can see (bright motors).
func (g *Game) missilePositions() []sim.Vec2 {
	var out []sim.Vec2
	for _, m := range g.World.MissilesInbound(g.Ship.ID) {
		if !sim.Occluded(g.World.Bodies, g.Ship.Pos, m.Pos, g.World.Time()) {
			out = append(out, m.Pos)
		}
	}
	return out
}

// SetViewSize tells size-aware panels (maps) how much room they have; zero
// restores their default size. Panes set it while rendering.
func (g *Game) SetViewSize(cols, rows int) { g.viewCols, g.viewRows = cols, rows }

// plot draws a map sized to the current view (default 15×41). extra is the
// number of lines the caller adds around it (the scale line is counted).
func (g *Game) plot(trs []*sim.Track, missiles []sim.Vec2, extra int) []string {
	rows, cols := 15, 41
	if g.viewRows > 0 {
		rows = max(5, g.viewRows-1-extra)
		cols = max(11, g.viewCols)
	}
	if rows%2 == 0 {
		rows--
	}
	if cols%2 == 0 {
		cols--
	}
	var scene mapScene
	if g.Beacon != nil {
		b := g.BeaconPos()
		scene.beacon = &b
	}
	for _, b := range g.World.Bodies {
		scene.bodies = append(scene.bodies, bodyMark{b.PosAt(g.World.Time()), b.Radius})
	}
	return plot(g.Ship, trs, missiles, scene, rows, cols)
}

// mapScene is the fixed geography a map shows: beacon and bodies (our own
// navigation knowledge, not sensor data).
type mapScene struct {
	beacon *sim.Vec2
	bodies []bodyMark
}

type bodyMark struct {
	pos    sim.Vec2
	radius float64
}

// plot draws a small character map centered on our ship, scaled to fit the
// contacts, with uncertainty rings; × marks missiles.
func plot(s *sim.Ship, trs []*sim.Track, missiles []sim.Vec2, scene mapScene, rows, cols int) []string {
	span := 10e3
	if scene.beacon != nil {
		span = math.Max(span, scene.beacon.Sub(s.Pos).Len()*1.25)
	}
	for _, tr := range trs {
		span = math.Max(span, math.Max(tr.Pos.Sub(s.Pos).Len()*1.25, 3*tr.PosSigma()))
	}
	for _, m := range missiles {
		span = math.Max(span, m.Sub(s.Pos).Len()*1.25)
	}
	grid := make([][]rune, rows)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", cols))
	}
	cx, cy := cols/2, rows/2
	// Terminal cells are about twice as tall as wide: scale y by half so
	// rings stay round, fitting span into whichever axis is tighter.
	k := math.Min(float64(cols/2), float64(rows/2)*2) / span // columns per meter
	cell := func(p sim.Vec2) (int, int, bool) {
		x := cx + int(math.Round(p.X*k))
		y := cy - int(math.Round(p.Y*k/2))
		return x, y, x >= 0 && x < cols && y >= 0 && y < rows
	}
	// Range ring at half span.
	for a := 0.0; a < 2*math.Pi; a += 0.05 {
		if x, y, ok := cell(sim.FromAngle(a).Scale(span / 2)); ok {
			grid[y][x] = '·'
		}
	}
	// Bodies: fill the cells inside them.
	for _, b := range scene.bodies {
		for y := range rows {
			for x := range cols {
				p := sim.V(float64(x-cx)/k, float64(cy-y)*2/k)
				if p.Add(s.Pos).Dist(b.pos) < b.radius {
					grid[y][x] = '░'
				}
			}
		}
	}
	if scene.beacon != nil {
		if x, y, ok := cell(scene.beacon.Sub(s.Pos)); ok {
			grid[y][x] = '⊕'
		}
	}
	for _, tr := range trs {
		rel := tr.Pos.Sub(s.Pos)
		// Uncertainty ring (1σ) around the estimate.
		for a := 0.0; a < 2*math.Pi; a += 0.1 {
			if x, y, ok := cell(rel.Add(sim.FromAngle(a).Scale(tr.PosSigma()))); ok {
				grid[y][x] = '∘'
			}
		}
		if x, y, ok := cell(rel); ok {
			grid[y][x] = '◆'
		}
	}
	for _, m := range missiles {
		if x, y, ok := cell(m.Sub(s.Pos)); ok {
			grid[y][x] = '×'
		}
	}
	arrows := []rune("→↗↑↖←↙↓↘")
	grid[cy][cx] = arrows[int(math.Round(sim.WrapAngle(s.Heading)/(math.Pi/4))+8)%8]
	out := make([]string, rows)
	for i, r := range grid {
		out[i] = string(r)
	}
	legend := fmt.Sprintf("ring = %s", fmtDist(span/2))
	if scene.beacon != nil {
		legend += "  ⊕ beacon"
	}
	if len(scene.bodies) > 0 {
		legend += "  ░ moon"
	}
	return append(out, legend)
}

// --- Helm ---

func (g *Game) panelNav() []string {
	s := g.Ship
	out := []string{
		fmt.Sprintf("Heading   %s → %s   turn rate %.1f°/s", fmtBearing(s.Heading), fmtBearing(s.TargetHeading), s.TurnRate()*180/math.Pi),
		fmt.Sprintf("Velocity  %s on %s", fmtSpeed(s.Vel.Len()), fmtBearing(s.Vel.Angle())),
		fmt.Sprintf("Throttle  %s %s%s", bar(s.Throttle, 1, 20), fmtPct(s.Throttle), map[bool]string{true: "  EVASIVE", false: ""}[s.Evasive]),
		fmt.Sprintf("Fuel      %s %s  Δv %s", bar(s.Fuel, s.Spec.FuelMax, 20), fmtPct(s.Fuel/s.Spec.FuelMax), fmtSpeed(s.DeltaV())),
	}
	if id, t, d, ok := g.cpa(); ok {
		out = append(out, fmt.Sprintf("%s CPA   %s in %s", Designation(id), fmtDist(d), fmtTicks(int(math.Round(t/sim.Dt)))))
	}
	if g.Beacon != nil {
		out = append(out, g.beaconLines()...)
	}
	return out
}

func (g *Game) panelOrbit() []string {
	b := sim.DominantBody(g.World.Bodies, g.Ship.Pos, g.World.Time())
	if b == nil {
		return []string{"Deep space: no significant gravity."}
	}
	return orbitLines(sim.OrbitAbout(b, g.Ship.Pos, g.Ship.Vel, g.World.Time()))
}

// --- Tactical ---

func (g *Game) panelWeapons() []string {
	s := g.Ship
	out := []string{
		fmt.Sprintf("Capacitors %s %s  (%d slugs)%s", bar(s.CapE, s.Spec.CapMax, 20), fmtEnergy(s.CapE), int(s.CapE/s.Spec.ShotEnergy), map[bool]string{true: " charging", false: ""}[s.Charging]),
		fmt.Sprintf("Missiles %d/%d   PD %s   weapons %s", s.Missiles, s.Spec.MissileCap, map[bool]string{true: "ARMED", false: "safe"}[s.PDArmed], map[bool]string{true: "FREE", false: "HOLD"}[g.WeaponsFree]),
	}
	if fc := s.FCTrack; fc != nil && fc.Valid {
		pk, tof := g.tacticalPk()
		out = append(out,
			fmt.Sprintf("FC track %s  ±%s  age %.0f s  radar %s", Designation(s.FCTarget), fmtDist(fc.PosSigma()), fc.Age(g.World.Time()), map[bool]string{true: "LOCKED", false: "off"}[s.FCLock]),
			fmt.Sprintf("Range %s  flight %.1f s  est. Pk %s %s", fmtDist(fc.Pos.Dist(s.Pos)), tof, bar(pk, 1, 10), fmtPct(pk)))
	} else {
		out = append(out, "FC track: none (needs a Sensors hand-off)")
	}
	if n, near := g.inboundMissiles(); n > 0 {
		out = append(out, fmt.Sprintf("INBOUND: %d missile(s), nearest %s", n, fmtDist(near)))
	}
	return out
}

// --- Engineering ---

func (g *Game) panelPower() []string {
	s := g.Ship
	out := []string{
		fmt.Sprintf("Reactor %s %s of %s (set %s)%s", bar(s.ReactorPe, s.Spec.MaxPe, 20), fmtPower(s.ReactorPe), fmtPower(s.Spec.MaxPe), fmtPct(s.ReactorSet), map[bool]string{true: " SCRAMMED", false: ""}[s.Scrammed]),
		"Priority  Load          Demand    Fed",
	}
	for i, l := range s.Priority {
		out = append(out, fmt.Sprintf("  %d.      %-12s %7s  %s %s", i+1, l, fmtPower(s.Demand[l]), bar(s.Satisfaction[l], 1, 10), fmtPct(s.Satisfaction[l])))
	}
	return out
}

func (g *Game) panelThermal() []string {
	s := g.Ship
	temps := g.history.Series(30, func(x Snapshot) float64 { return x.CoolantT })
	trend := g.history.trend(3, func(x Snapshot) float64 { return x.CoolantT })
	out := []string{
		fmt.Sprintf("Coolant %s %.0f K (%s)", bar(s.CoolantT, sim.TempContainment, 20), s.CoolantT, signedRate(trend, "K")),
		fmt.Sprintf("Heat in %s, out %s, radiators %s", fmtPower(s.HeatIn), fmtPower(s.HeatOut), map[bool]string{true: "deployed", false: "stowed"}[s.RadiatorsDeployed]),
		"Last 30 ticks  " + sparkline(temps),
		fmt.Sprintf("Limits: warn %.0f, damage %.0f, SCRAM %.0f, containment %.0f K", sim.TempWarning, sim.TempDamage, sim.TempScram, sim.TempContainment),
	}
	if n := ticksTo(s.ProjectThermal(s.ReactorSet, s.RadiatorsDeployed, 60), sim.TempDamage); n > 0 {
		out = append(out, fmt.Sprintf("Projection: damage threshold in %s at current settings", fmtTicks(n)))
	} else {
		out = append(out, "Projection: stable at current settings")
	}
	return out
}

func (g *Game) panelDamage() []string {
	s := g.Ship
	out := []string{fmt.Sprintf("Hull         %s %.0f%%", bar(s.Hull, 100, 20), s.Hull)}
	for i, v := range s.Integrity {
		out = append(out, fmt.Sprintf("%-12s %s %s", sim.Subsystem(i), bar(v, 1, 20), fmtPct(v)))
	}
	return out
}

// --- Sensors ---

func (g *Game) panelContacts() []string {
	ids := g.contactIDs()
	if len(ids) == 0 {
		return []string{"No contacts."}
	}
	out := []string{"ID   Bearing  Range       ±         Closing     Class"}
	for _, id := range ids {
		tr := g.Ship.Tracks[id]
		rel := tr.Pos.Sub(g.Ship.Pos)
		closing := -rel.Dot(tr.Vel.Sub(g.Ship.Vel)) / math.Max(rel.Len(), 1)
		class := "unknown"
		if a := g.intel.analysis[id]; a != nil {
			class = "frigate"
		}
		out = append(out, fmt.Sprintf("%-4s %s      %-11s %-9s %-11s %s", Designation(id), fmtBearing(rel.Angle()), fmtDist(rel.Len()), fmtDist(tr.PosSigma()), fmtSpeed(closing), class))
	}
	if n, near := g.inboundMissiles(); n > 0 {
		out = append(out, fmt.Sprintf("MISSILES: %d inbound, nearest %s", n, fmtDist(near)))
	}
	return out
}

func (g *Game) panelTrack() []string {
	id, tr := g.primaryContact()
	if tr == nil {
		return []string{"No track."}
	}
	out := []string{
		fmt.Sprintf("%s  position ±%s  velocity ±%s", Designation(id), fmtDist(tr.PosSigma()), fmtSpeed(tr.VelSigma())),
		fmt.Sprintf("Updates %d, last %.0f s ago, quality %s %s", tr.Updates, tr.Age(g.World.Time()), bar(tr.Quality(), 1, 10), fmtPct(tr.Quality())),
		fmt.Sprintf("Radar %s%s", map[bool]string{true: "ACTIVE", false: "passive"}[g.Ship.SensorsActive], map[bool]string{true: " (EMCON)", false: ""}[g.Ship.EMCON]),
	}
	return append(out, g.plot([]*sim.Track{tr}, nil, len(out))...)
}

// --- EW ---

func (g *Game) panelSignature() []string {
	s := g.Ship
	return []string{
		fmt.Sprintf("IR  %.2g W  (radiators %s, plume %s)", s.IRSignature(), map[bool]string{true: "out", false: "stowed"}[s.RadiatorsDeployed], fmtPct(s.ThrustFrac)),
		fmt.Sprintf("EM  %.2g W  (radar %s, FC %s, jam %s, EMCON %s)", s.EMSignature(), onOffStr(s.SensorsActive), onOffStr(s.FCLock), onOffStr(s.Jamming), onOffStr(s.EMCON)),
		fmt.Sprintf("Detectable by a sensor like ours out to ~%s", fmtDist(detectionRange(s))),
		fmt.Sprintf("ECCM %s, decoys %d/%d", onOffStr(s.ECCM), s.Decoys, s.Spec.DecoyCap),
	}
}

func (g *Game) panelEmissions() []string {
	var out []string
	ids := g.contactIDsAll()
	slices.Sort(ids)
	for _, id := range ids {
		em, ok := g.intel.emissions[id]
		if !ok {
			continue
		}
		out = append(out, fmt.Sprintf("%s: radar %s, jamming %s, fire control on us %s", Designation(id), onOffStr(em.Radar), onOffStr(em.Jamming), onOffStr(em.FCLockOnUs)))
	}
	if len(out) == 0 {
		out = append(out, "No emitters heard.")
	}
	if sa := g.latestSignal(); sa != nil {
		out = append(out, "Last signal analysis: "+sa.summary(sa.ID))
	}
	return out
}

// sparkline renders values as ▁▂▃▄▅▆▇█.
func sparkline(v []float64) string {
	if len(v) == 0 {
		return ""
	}
	lo, hi := slices.Min(v), slices.Max(v)
	ticks := []rune("▁▂▃▄▅▆▇█")
	out := make([]rune, len(v))
	for i, x := range v {
		k := 0
		if hi > lo {
			k = int((x - lo) / (hi - lo) * float64(len(ticks)-1))
		}
		out[i] = ticks[k]
	}
	return string(out)
}
