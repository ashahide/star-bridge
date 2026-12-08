package manual

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/sim"
)

// Reference chapters are computed from the simulation's own spec and
// constants, so most of them cannot drift from the game. A few descriptive
// lines (power loads, damage) are still hand-written: keep them in step.

func row(name, value, note string) string {
	if note == "" {
		return fmt.Sprintf("  %-22s %s", name, value)
	}
	return fmt.Sprintf("  %-22s %-16s %s", name, value, note)
}

func refShip() []string {
	sp := sim.DefaultSpec()
	s := sim.NewShip("ref", sp)
	flow := sp.MaxThrust / (sp.Isp * sim.G0)
	m, d := sp.Missile, sp.Decoy
	return []string{
		fmt.Sprintf("Ours, a %s, and the raider's, a %s, share one", game.UEN.Frigate().Name+"-class", game.Hive.Frigate().Name+"-class"),
		"frigate spec (see  manual fleets ). Values from the game itself.",
		"",
		"MASS AND DRIVE",
		row("Dry mass", fmt.Sprintf("%.0f t", sp.DryMass/1e3), ""),
		row("Fuel", fmt.Sprintf("%.0f t", sp.FuelMax/1e3), "full tank"),
		row("Max thrust", fmt.Sprintf("%.1f MN", sp.MaxThrust/1e6), ""),
		row("Specific impulse", fmt.Sprintf("%.0f s", sp.Isp), fmt.Sprintf("exhaust %.1f km/s", sp.Isp*sim.G0/1e3)),
		row("Acceleration", fmt.Sprintf("%.2f m/s²", sp.MaxThrust/s.Mass()), fmt.Sprintf("full tank; %.2f empty", sp.MaxThrust/sp.DryMass)),
		row("Fuel flow", fmt.Sprintf("%.2f t/tick", flow*sim.Dt/1e3), "at full throttle"),
		row("Δv, full tank", fmt.Sprintf("%.0f m/s", s.DeltaV()), fmt.Sprintf("%.0f ticks of full burn", sp.FuelMax/flow/sim.Dt)),
		row("Turn rate", fmt.Sprintf("%.0f°/s", sp.TurnRate*180/math.Pi), fmt.Sprintf("%.0f° per tick", sp.TurnRate*180/math.Pi*sim.Dt)),
		row("Evasive side thrust", fmt.Sprintf("%.0f%%", sp.LateralFrac*100), "of max thrust"),
		"",
		"REACTOR AND HEAT",
		row("Reactor max", fmt.Sprintf("%.0f MW", sp.MaxPe/1e6), "electric"),
		row("Efficiency", fmt.Sprintf("%.0f%%", sp.ReactorEff*100), "the rest is heat"),
		row("Reactor lag", fmt.Sprintf("τ %.0f s", sp.ReactorTau), fmt.Sprintf("%.0f%% of the gap per tick", (1-math.Exp(-sim.Dt/sp.ReactorTau))*100)),
		row("Coolant heat capacity", fmt.Sprintf("%.0f MJ/K", sp.HeatCap/1e6), ""),
		row("Radiators deployed", fmt.Sprintf("%.0f m²", sp.RadAreaDeployed), ""),
		row("Radiators stowed", fmt.Sprintf("%.0f m²", sp.RadAreaStowed), ""),
		row("Emissivity", fmt.Sprintf("%.2f", sp.Emissivity), ""),
		row("Drive waste heat", fmt.Sprintf("%.0f MW", sp.DriveWaste/1e6), "at full thrust"),
		row("Coolant flush", fmt.Sprintf("−%.0f K", sp.FlushDrop), fmt.Sprintf("%d per mission", sp.Flushes)),
		"",
		"SIGNATURE AND SIZE",
		row("Drive plume IR", fmt.Sprintf("%.0f GW", sp.PlumeIR/1e9), "at full thrust"),
		row("Flush flare IR", fmt.Sprintf("%.0f GW", sp.FlushFlare/1e9), "halves each tick"),
		row("Hull radius", fmt.Sprintf("%.0f m", sp.Radius), fmt.Sprintf("%.0f m radiators deployed", sp.Radius*sp.RadiatorBloat)),
		row("Hull", "100", ""),
		"",
		"RAILGUN",
		row("Capacitor bank", fmt.Sprintf("%.1f GJ", sp.CapMax/1e9), fmt.Sprintf("%.0f slugs", sp.CapMax/sp.ShotEnergy)),
		row("Energy per slug", fmt.Sprintf("%.1f GJ", sp.ShotEnergy/1e9), fmt.Sprintf("%.0f%% to coolant", sp.ShotHeat*100)),
		row("Charging power", fmt.Sprintf("%.0f MW", sp.ChargePower/1e6), fmt.Sprintf("%.1f slugs/tick", sp.ChargePower*sim.Dt/sp.ShotEnergy)),
		row("Capacitor leak", fmt.Sprintf("%.2f%%/tick", sp.CapLeak*sim.Dt*100), ""),
		row("Slug speed", fmt.Sprintf("%.0f km/s", sp.SlugSpeed/1e3), ""),
		row("Slug damage", fmt.Sprintf("%.0f hull", sp.SlugDamage), "+ a subsystem hit"),
		row("Dispersion", fmt.Sprintf("%.1f mrad", sp.Dispersion*1e3), fmt.Sprintf("%.0f m per 100 km, 1σ", sp.Dispersion*100e3)),
		"",
		"MISSILES",
		row("Magazine", fmt.Sprintf("%d", sp.MissileCap), ""),
		row("Acceleration", fmt.Sprintf("%.0f m/s²", m.Accel), fmt.Sprintf("%.0f s of burn", m.Burn)),
		row("Δv", fmt.Sprintf("%.0f km/s", m.Accel*m.Burn/1e3), fmt.Sprintf("%.0f%% kept for homing", m.Reserve*100)),
		row("Launch speed", fmt.Sprintf("%.0f m/s", m.LaunchSpeed), ""),
		row("Seeker range", fmt.Sprintf("%.0f km", m.Seeker/1e3), ""),
		row("Damage", fmt.Sprintf("%.0f hull", m.Damage), ""),
		row("Lifetime", fmt.Sprintf("%.0f s", m.Life), ""),
		"",
		"DEFENSES",
		row("Point defense range", fmt.Sprintf("%.0f km", sp.PDRange/1e3), ""),
		row("PD kill rate", fmt.Sprintf("%.2f /s", sp.PDKillRate), "while a missile is inside"),
		row("Decoys", fmt.Sprintf("%d", sp.DecoyCap), ""),
		row("Decoy IR / EM", fmt.Sprintf("%.0f GW / %.0f MW", d.IR/1e9, d.EM/1e6), ""),
		row("Decoy life", fmt.Sprintf("%.0f s", d.Life), fmt.Sprintf("ejected at %.0f m/s", d.EjectSpeed)),
		row("FC radar cue", fmt.Sprintf("±%.0f km", sp.FCCueSigma/1e3), "track needed to lock"),
		"",
		"POWER LOADS (demand)",
		row("Life support", "15 MW", "+10 YELLOW, +25 RED"),
		row("Drive", "60 MW", "× throttle"),
		row("Sensors", "10 MW", "+50 active radar"),
		row("Weapons", fmt.Sprintf("%.0f MW", sp.ChargePower/1e6), "charging; +25 PD, +40 FC radar"),
		row("EW", "80 MW", "jamming; +30 ECCM"),
	}
}

func refPhysics() []string {
	out := []string{
		"TIME",
		row("Tick", fmt.Sprintf("%.0f s", sim.Dt), "every rule advances exactly one tick"),
		"",
		"PHYSICAL CONSTANTS",
		row("g0", fmt.Sprintf("%.5f m/s²", sim.G0), "standard gravity (for Isp)"),
		row("σ Stefan-Boltzmann", fmt.Sprintf("%.4g", sim.StefanBoltzmann), "W/(m²·K⁴)"),
		row("Background", fmt.Sprintf("%.0f K", sim.SpaceTemp), "deep space"),
		"",
		"COOLANT THRESHOLDS",
		row("Warning", fmt.Sprintf("%.0f K", sim.TempWarning), "reactor restart needs below this"),
		row("Heat damage", fmt.Sprintf("%.0f K", sim.TempDamage), "30%/tick chance of 5-10% to a system"),
		row("SCRAM", fmt.Sprintf("%.0f K", sim.TempScram), "unless overridden"),
		row("Containment failure", fmt.Sprintf("%.0f K", sim.TempContainment), "ship lost"),
		"",
		"SENSOR CONSTANTS",
		row("IR gain", fmt.Sprintf("%.0g", sim.IRGain), "passive SNR per W/m²"),
		row("EM gain", fmt.Sprintf("%.0g", sim.EMGain), ""),
		row("Radar constant", fmt.Sprintf("%.0g", sim.RadarK), "SNR·m⁴"),
		row("FC radar gain", fmt.Sprintf("×%v", sim.FCRadarGain), "narrow beam"),
		row("Jamming constant", fmt.Sprintf("%.0g", sim.JamK), "noise·m²"),
		row("ECCM factor", fmt.Sprintf("%.2f", sim.ECCMFactor), "of jamming left"),
		row("Passive angular", fmt.Sprintf("%.3f", sim.PassiveAngular), "error ≈ R·k/√SNR"),
		row("Active angular", fmt.Sprintf("%.3f", sim.ActiveAngular), ""),
		row("Min passive error", fmt.Sprintf("%.0f m", sim.MinPassiveSig), ""),
		row("Min active error", fmt.Sprintf("%.0f m", sim.MinActiveSig), ""),
		row("Track process accel", fmt.Sprintf("%.1f m/s²", sim.TrackAccel), "how fast ± grows"),
		row("Track dropped at", fmt.Sprintf("±%.0f km", sim.TrackDropSigma/1e3), ""),
		row("FC range gate", fmt.Sprintf("max(3σ, %.0f km)", sim.FCGate/1e3), "decoys outside are ignored"),
		row("Platform shake", fmt.Sprintf("%.1f m/s²", sim.ShakeAccel), "own accel that doubles dispersion"),
		"",
		"FORMULAS (one tick, in order)",
		"  power     loads fed in priority order from reactor output",
		"  turn      heading moves ≤ turn rate × 10 s toward the order",
		"  burn      Δv = Isp·g0·ln(m0/m1)     fuel = F·Δt/(Isp·g0)",
		"  velocity  v += Δv_thrust + g·Δt      g = Σ GM/r² toward each body",
		"  position  x += v·Δt                  (new v: semi-implicit Euler)",
		"  reactor   P += (1 − e^(−Δt/τ)) × (setting × max − P)",
		"  heat      T += Δt × (P/η + drive waste − εσA(T⁴ − 3⁴)) / C",
		"  caps      E = min(max, (1 − leak·Δt)·E + charge·Δt)",
		"",
		"DETECTION",
		"  passive SNR = eff × (IR·IRgain + EM·EMgain) / r²",
		"  radar SNR   = eff × K / r⁴ / (1 + jamming noise)",
		"  jam noise   = JamK × jammer eff / r²  (×1/3 with ECCM)",
		"  P(detect)   = 1 − e^(−SNR/2) each tick",
		"  error σ     = max(min, r × angular / √SNR) per axis",
		"",
		"PASSIVE DETECTION RANGE OF A SHIP LIKE OURS (SNR 3)",
	}
	sp := sim.DefaultSpec()
	sig := func(T float64, dep bool) float64 {
		s := sim.NewShip("ref", sp)
		s.CoolantT, s.RadiatorsDeployed = T, dep
		return s.IRSignature()
	}
	pass := func(ir, em float64) string {
		return fmt.Sprintf("%.0f km", math.Sqrt((ir*sim.IRGain+em*sim.EMGain)/3)/1e3)
	}
	out = append(out,
		row("Cold, stowed, 600 K", pass(sig(600, false), 1e5), ""),
		row("Normal, deployed", pass(sig(650, true), 1e5), ""),
		row("Radar on", pass(sig(650, true), 1e8), ""),
		row("Full burn", pass(sig(650, true)+sp.PlumeIR, 1e5), ""),
		row("Search radar reach", fmt.Sprintf("%.0f km", math.Pow(sim.RadarK/3, 0.25)/1e3), ""),
		row("FC radar reach", fmt.Sprintf("%.0f km", math.Pow(sim.FCRadarGain*sim.RadarK/3, 0.25)/1e3), ""),
		row("Burn-through vs jammer", burnThrough(1), fmt.Sprintf("%s with ECCM", burnThrough(sim.ECCMFactor))),
		"",
		"EQUILIBRIUM COOLANT TEMPERATURE (heat out = heat in, no drive)",
	)
	for _, set := range []float64{0.25, 0.4, 0.7, 1.0} {
		q := set * sp.MaxPe / sp.ReactorEff
		teq := func(a float64) float64 { return math.Pow(q/(sp.Emissivity*sim.StefanBoltzmann*a), 0.25) }
		out = append(out, row(fmt.Sprintf("Reactor %.0f%%", set*100),
			fmt.Sprintf("%.0f K deployed", teq(sp.RadAreaDeployed)), fmt.Sprintf("%.0f K stowed", teq(sp.RadAreaStowed))))
	}
	return append(out, "", "Stowed, every setting settles above the 1,300 K damage line: running dark",
		"is always on a clock.")
}

func burnThrough(eccm float64) string {
	for r := 1e3; r < 1e6; r += 1e3 {
		if sim.RadarK/math.Pow(r, 4)/(1+eccm*sim.JamK/(r*r)) < 3 {
			return fmt.Sprintf("%.0f km", r/1e3)
		}
	}
	return "—"
}

func refMetrics() []string {
	out := lines(`
Doctrine rules test these conditions against the station's own knowledge.
In a rule:  name  means true,  !name  false,  name<N  name>N  name>=N ...
compare a number. All conditions on a rule must hold.
  {If: "inbound>0 !pd", Do: "pd on", Why: "missiles inbound"}
reads: if any missile is inbound and PD is not armed, arm PD.`)
	out = append(out, "")
	for _, m := range game.MetricDocs() {
		desc := m.Label
		if m.Bool && m.Not != "" {
			desc += " / not: " + m.Not
		}
		if m.Unit != "" {
			desc += " (" + strings.TrimSpace(m.Unit) + ")"
		}
		out = append(out, fmt.Sprintf("  %-15s %s", m.Name, desc))
	}
	return out
}

// refFleets is the fleet catalog: both navies, their classes and how their
// ships are named.
func refFleets() []string {
	out := []string{
		"Who flies what. Every ship in the game today is a frigate on the spec in",
		"the reference (see  manual ref-ship ). The other classes are the catalog",
		"future missions draw on.",
		"",
	}
	for _, f := range []game.Faction{game.UEN, game.Hive} {
		title := "THE " + strings.ToUpper(f.Name)
		if f.Prefix != "" {
			title = strings.ToUpper(f.Name)
		}
		if f.Prefix != "" {
			title += " (" + f.Prefix + ")"
		}
		out = append(out, title)
		out = append(out, wrap(f.About, 76)...)
		if f.Prefix != "" {
			out = append(out, "Ships are named "+f.Prefix+" and a virtue or a word of exploration;",
				"classes are named in Latin.")
		} else {
			out = append(out, "Ships go by class and hull number, e.g. "+game.EnemyShipName(1)+".")
		}
		out = append(out, "")
		for _, c := range f.Classes {
			out = append(out, fmt.Sprintf("  %-12s %-13s %s", c.Name, c.Type, c.Role))
		}
		out = append(out, "In service in the game today: the "+f.Frigate().Designation()+".", "",
			"WHAT THE "+strings.ToUpper(kind(f))+" MEAN")
		for _, c := range f.Classes {
			out = append(out, fmt.Sprintf("  %-12s %s", c.Name, c.Meaning))
		}
		out = append(out, "")
		if len(f.Names) > 0 {
			out = append(out, "SHIP NAMES OF THE "+f.Prefix)
			out = append(out, wrap(strings.Join(f.Names, ", ")+".", 76)...)
			out = append(out, "Your ship is picked from these by the seed.", "")
		}
	}
	return append(out,
		"EXAMPLES",
		"  status                    your ship's name heads the report",
		"  ask sens contact-class    Sensors names the contact's class",
		"  manual ref-ship           the frigate spec both navies fly",
	)
}

// kind is what a faction's class names are.
func kind(f game.Faction) string {
	if f.Prefix != "" {
		return "Latin names"
	}
	return "reporting names"
}

// wrap breaks s into lines of at most width runes.
func wrap(s string, width int) []string {
	var out []string
	line := ""
	for _, w := range strings.Fields(s) {
		if line != "" && len([]rune(line))+1+len([]rune(w)) > width {
			out = append(out, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += w
	}
	return append(out, line)
}
