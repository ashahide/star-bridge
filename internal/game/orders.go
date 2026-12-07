package game

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// The order catalogue (design §4.1–4.6, §7.5). Each station's verbs are its
// whole capability: the shell exposes exactly these, gated by role.

var onOff = Arg{Name: "state", Enum: []string{"on", "off"}}

var (
	errWeaponsHold   = errors.New("weapons are on HOLD (captain: @tac roe free)")
	errEMCON         = errors.New("EMCON is in force: no emissions")
	errNoContact     = errors.New("no contact tracked")
	errNeedsOverride = errors.New("over 100% requires the captain's override authorization")
)

var orderDefs []*OrderDef

// OrderDefs lists every order definition.
func OrderDefs() []*OrderDef { return orderDefs }

// OrdersFor lists the orders a station can carry out.
func OrdersFor(r Role) []*OrderDef {
	var out []*OrderDef
	for _, d := range orderDefs {
		if d.Role == r {
			out = append(out, d)
		}
	}
	return out
}

func def(d *OrderDef) { orderDefs = append(orderDefs, d) }

// toggle builds an on/off order that takes effect when it starts.
func toggle(r Role, verb, summary string, check func(*Game, bool) error, set func(*Game, bool)) {
	def(&OrderDef{
		Verb: verb, Role: r, Summary: summary, Args: []Arg{onOff}, Base: 1,
		Check: func(g *Game, v []Value) error {
			if check == nil {
				return nil
			}
			return check(g, v[0].S == "on")
		},
		Start:    func(g *Game, o *Order) { set(g, o.Args[0].S == "on") },
		Describe: func(v []Value) string { return verb + " " + v[0].S },
	})
}

// turnTicks is how long a turn to theta takes.
func turnTicks(s *sim.Ship, theta float64) int {
	d := math.Abs(sim.WrapAngle(theta - s.Heading))
	return max(1, int(math.Ceil(d/(s.TurnRate()*sim.Dt)-1e-9)))
}

// pointAngle resolves a helm "point" mode to a heading, from Helm's knowledge
// (Sensors' track for contacts, our own state for orbital directions).
func pointAngle(g *Game, mode string) (float64, error) {
	s := g.Ship
	switch mode {
	case "at", "away":
		_, tr := g.primaryContact()
		if tr == nil {
			return 0, errNoContact
		}
		a := tr.Pos.Sub(s.Pos).Angle()
		if mode == "away" {
			a += math.Pi
		}
		return sim.WrapAngle(a), nil
	case "beacon":
		if g.Beacon == nil {
			return 0, errors.New("no patrol beacon in this mission")
		}
		return g.BeaconPos().Sub(s.Pos).Angle(), nil
	case "prograde", "retrograde":
		v := s.Vel
		if b := sim.DominantBody(g.World.Bodies, s.Pos, g.World.Time()); b != nil {
			v = v.Sub(b.VelAt(g.World.Time()))
		}
		if v.Len() < 1 {
			return 0, errors.New("no meaningful velocity to point along")
		}
		a := v.Angle()
		if mode == "retrograde" {
			a += math.Pi
		}
		return sim.WrapAngle(a), nil
	default: // radial-in, radial-out
		b := sim.DominantBody(g.World.Bodies, s.Pos, g.World.Time())
		if b == nil {
			return 0, errors.New("no body nearby to orient on")
		}
		a := b.PosAt(g.World.Time()).Sub(s.Pos).Angle()
		if mode == "radial-out" {
			a += math.Pi
		}
		return sim.WrapAngle(a), nil
	}
}

var subsystemArg = Arg{Name: "subsystem", Enum: []string{"reactor", "drive", "radiators", "sensors", "weapons", "ew", "life-support"}}

var loadArg = Arg{Name: "load", Enum: []string{"life-support", "drive", "sensors", "weapons", "ew"}}

func subsystemOf(s string) sim.Subsystem {
	return sim.Subsystem(slices.Index(subsystemArg.Enum, s))
}

func loadOf(s string) sim.Load { return sim.Load(slices.Index(loadArg.Enum, s)) }

func init() {
	helmOrders()
	tacticalOrders()
	engineeringOrders()
	sensorsOrders()
	ewOrders()
	captainOrders()
}

// --- Helm --------------------------------------------------------------------

func helmOrders() {
	def(&OrderDef{
		Verb: "heading", Role: Helm, Summary: "Turn to a compass heading (time depends on the turn)",
		Args:     []Arg{{Name: "deg", Min: 0, Max: 359.99, Unit: "deg"}},
		Physical: func(g *Game, v []Value) int { return turnTicks(g.Ship, sim.FromCompassDeg(v[0].N)) },
		Start:    func(g *Game, o *Order) { g.Ship.TargetHeading = sim.FromCompassDeg(o.Args[0].N) },
		Complete: func(g *Game, o *Order) { g.logf(Helm, Info, "HELM: steady on %03.0f.", o.Args[0].N) },
		Describe: func(v []Value) string { return fmt.Sprintf("heading %03.0f", v[0].N) },
	})
	def(&OrderDef{
		Verb: "throttle", Role: Helm, Summary: "Set main drive throttle", Base: 1,
		Args:     []Arg{{Name: "pct", Min: 0, Max: 100, Unit: "%"}},
		Start:    func(g *Game, o *Order) { g.Ship.Throttle = o.Args[0].N / 100 },
		Describe: func(v []Value) string { return fmt.Sprintf("throttle %.0f%%", v[0].N) },
	})
	point := &OrderDef{
		Verb: "point", Role: Helm, Summary: "Point the bow at/away from the contact, at the beacon, or along the orbit",
		Args: []Arg{{Name: "direction", Enum: []string{"at", "away", "beacon", "prograde", "retrograde", "radial-in", "radial-out"}}},
		Check: func(g *Game, v []Value) error {
			_, err := pointAngle(g, v[0].S)
			return err
		},
		Physical: func(g *Game, v []Value) int {
			a, err := pointAngle(g, v[0].S)
			if err != nil {
				return 1
			}
			return turnTicks(g.Ship, a)
		},
		Start: func(g *Game, o *Order) {
			if a, err := pointAngle(g, o.Args[0].S); err == nil {
				g.Ship.TargetHeading = a
			}
		},
		Complete: func(g *Game, o *Order) {
			g.logf(Helm, Info, "HELM: pointing %s, heading %s.", o.Args[0].S, fmtBearing(g.Ship.Heading))
		},
	}
	def(point)
	toggle(Helm, "evasive", "Random jinks: spoils firing solutions, costs fuel and heat", nil,
		func(g *Game, on bool) { g.Ship.Evasive = on })
}

// --- Tactical ------------------------------------------------------------------

func tacticalOrders() {
	toggle(Tactical, "charge", "Charge the railgun capacitors (draws power)", nil,
		func(g *Game, on bool) { g.Ship.Charging = on })
	def(&OrderDef{
		Verb: "fire", Role: Tactical, Summary: "Fire railgun slugs on the fire-control track", Base: 1,
		Args: []Arg{{Name: "slugs", Min: 1, Max: 4, Int: true, Optional: true, Default: "1"}},
		Check: func(g *Game, v []Value) error {
			switch s := g.Ship; {
			case !g.WeaponsFree:
				return errWeaponsHold
			case s.FCTrack == nil || !s.FCTrack.Valid:
				return sim.ErrNoFCTrack
			case s.CapE < s.Spec.ShotEnergy:
				return fmt.Errorf("capacitors at %s, a slug needs %s", fmtEnergy(s.CapE), fmtEnergy(s.Spec.ShotEnergy))
			}
			return nil
		},
		Start: func(g *Game, o *Order) {
			n := int(o.Args[0].N)
			for i := 0; i < n; i++ {
				if _, err := g.World.FireRailgun(g.Ship); err != nil {
					g.logf(Tactical, Caution, "TAC: %d of %d slugs fired: %v.", i, n, err)
					break
				}
			}
			g.translateEvents(g.World.DrainEvents())
		},
		Describe: func(v []Value) string { return fmt.Sprintf("fire %.0f", v[0].N) },
	})
	def(&OrderDef{
		Verb: "launch", Role: Tactical, Summary: "Launch missiles at the fire-control target", Base: 1,
		Args: []Arg{{Name: "missiles", Min: 1, Max: 2, Int: true, Optional: true, Default: "1"}},
		Check: func(g *Game, v []Value) error {
			switch s := g.Ship; {
			case !g.WeaponsFree:
				return errWeaponsHold
			case s.FCTrack == nil || !s.FCTrack.Valid:
				return sim.ErrNoFCTrack
			case s.Missiles < int(v[0].N):
				return fmt.Errorf("only %d missiles left", s.Missiles)
			}
			return nil
		},
		Start: func(g *Game, o *Order) {
			for range int(o.Args[0].N) {
				if _, err := g.World.LaunchMissile(g.Ship); err != nil {
					g.logf(Tactical, Caution, "TAC: launch failed: %v.", err)
					break
				}
			}
			g.translateEvents(g.World.DrainEvents())
		},
		Describe: func(v []Value) string { return fmt.Sprintf("launch %.0f", v[0].N) },
	})
	def(&OrderDef{
		Verb: "lock", Role: Tactical, Summary: "Fire-control radar lock (needs a cue; emits)", Base: 2,
		Check: func(g *Game, _ []Value) error {
			switch s := g.Ship; {
			case s.EMCON:
				return errEMCON
			case s.FCTrack == nil || !s.FCTrack.Valid:
				return errors.New("no cue for the fire-control radar: Sensors must hand off a track")
			case s.FCTrack.PosSigma() > s.Spec.FCCueSigma:
				return fmt.Errorf("cue too vague (±%s); FC radar needs better than ±%s", fmtDist(s.FCTrack.PosSigma()), fmtDist(s.Spec.FCCueSigma))
			}
			return nil
		},
		Start: func(g *Game, _ *Order) { g.Ship.FCLock = true },
		Complete: func(g *Game, _ *Order) {
			if tr := g.Ship.FCTrack; tr != nil {
				g.logf(Tactical, Info, "TAC: fire-control lock established, ±%s.", fmtDist(tr.PosSigma()))
			}
		},
	})
	def(&OrderDef{
		Verb: "unlock", Role: Tactical, Summary: "Shut down the fire-control radar", Base: 1,
		Start: func(g *Game, _ *Order) { g.Ship.FCLock = false },
	})
	toggle(Tactical, "pd", "Arm or disarm point defense", nil, func(g *Game, on bool) { g.Ship.PDArmed = on })
}

// --- Engineering ---------------------------------------------------------------

func engineeringOrders() {
	def(&OrderDef{
		Verb: "reactor", Role: Engineering, Summary: "Set reactor output (over 100% needs captain's override)", Base: 1,
		Args: []Arg{{Name: "pct", Min: 0, Max: 120, Unit: "%"}},
		Check: func(g *Game, v []Value) error {
			switch {
			case g.Ship.Scrammed:
				return errors.New("reactor is scrammed: restart it first")
			case v[0].N > 100 && !g.Ship.Override:
				return errNeedsOverride
			}
			return nil
		},
		Start:    func(g *Game, o *Order) { g.Ship.ReactorSet = o.Args[0].N / 100 },
		Describe: func(v []Value) string { return fmt.Sprintf("reactor %.0f%%", v[0].N) },
	})
	def(&OrderDef{
		Verb: "radiators", Role: Engineering, Summary: "Deploy (cool, bright, big target) or stow radiators", Base: 2,
		Args: []Arg{{Name: "state", Enum: []string{"deploy", "stow"}}},
		Check: func(g *Game, v []Value) error {
			if (v[0].S == "deploy") == g.Ship.RadiatorsDeployed {
				return fmt.Errorf("radiators are already %s", map[bool]string{true: "deployed", false: "stowed"}[g.Ship.RadiatorsDeployed])
			}
			return nil
		},
		Complete: func(g *Game, o *Order) {
			g.Ship.RadiatorsDeployed = o.Args[0].S == "deploy"
			g.logf(Engineering, Info, "ENG: radiators %s.", map[bool]string{true: "deployed", false: "stowed"}[g.Ship.RadiatorsDeployed])
		},
	})
	def(&OrderDef{
		Verb: "flush", Role: Engineering, Summary: "Emergency coolant flush: −250 K now, bright IR flare", Base: 1,
		Check: func(g *Game, _ []Value) error {
			if g.Ship.Flushes <= 0 {
				return errors.New("no coolant reserve left")
			}
			return nil
		},
		Start: func(g *Game, _ *Order) {
			g.Ship.FlushCoolant()
			g.logf(Engineering, Info, "ENG: coolant flushed, %.0f K. %d flushes left.", g.Ship.CoolantT, g.Ship.Flushes)
		},
	})
	def(&OrderDef{
		Verb: "priority", Role: Engineering, Summary: "Move a load to the top of the power priority list", Base: 1,
		Args: []Arg{loadArg},
		Complete: func(g *Game, o *Order) {
			l := loadOf(o.Args[0].S)
			p := g.Ship.Priority[:]
			i := slices.Index(p, l)
			copy(p[1:i+1], p[:i])
			p[0] = l
		},
	})
	def(&OrderDef{
		Verb: "repair", Role: Engineering, Summary: "Damage control on a subsystem (+35% integrity)", Base: 4,
		Args: []Arg{subsystemArg},
		Check: func(g *Game, v []Value) error {
			if g.Ship.Integrity[subsystemOf(v[0].S)] >= 1 {
				return fmt.Errorf("%s is undamaged", v[0].S)
			}
			return nil
		},
		Complete: func(g *Game, o *Order) {
			sys := subsystemOf(o.Args[0].S)
			g.Ship.Repair(sys, 0.35)
			g.logf(Engineering, Info, "ENG: repairs on %s complete, integrity %.0f%%.", sys, g.Ship.Integrity[sys]*100)
		},
	})
	def(&OrderDef{
		Verb: "restart", Role: Engineering, Summary: "Restart the reactor after a SCRAM (comes back at 20%)", Base: 4,
		Check: func(g *Game, _ []Value) error {
			switch {
			case !g.Ship.Scrammed:
				return errors.New("reactor is running")
			case g.Ship.CoolantT >= sim.TempWarning:
				return fmt.Errorf("coolant must be below %.0f K to restart (now %.0f K)", sim.TempWarning, g.Ship.CoolantT)
			}
			return nil
		},
		Complete: func(g *Game, _ *Order) {
			g.Ship.Scrammed, g.Ship.ReactorSet = false, 0.2
			g.logf(Engineering, Info, "ENG: reactor restarted at 20%%.")
		},
	})
}

// --- Sensors -------------------------------------------------------------------

func sensorsOrders() {
	def(&OrderDef{
		Verb: "scan", Role: Sensors, Summary: "Single active radar pulse (good return; reveals us for a tick)", Base: 1,
		Check: func(g *Game, _ []Value) error {
			if g.Ship.EMCON {
				return errEMCON
			}
			return nil
		},
		Start: func(g *Game, _ *Order) { g.Ship.ActivePulse, g.lastScan = true, g.Tick },
	})
	toggle(Sensors, "active", "Continuous active radar: great track, we are a lighthouse",
		func(g *Game, on bool) error {
			if on && g.Ship.EMCON {
				return errEMCON
			}
			return nil
		},
		func(g *Game, on bool) { g.Ship.SensorsActive = on })
	def(&OrderDef{
		Verb: "handoff", Role: Sensors, Summary: "Hand a copy of the contact track to fire control", Base: 1,
		Check: func(g *Game, _ []Value) error {
			if id, _ := g.primaryContact(); id < 0 {
				return errNoContact
			}
			return nil
		},
		Complete: func(g *Game, _ *Order) {
			id, tr := g.primaryContact()
			if tr == nil {
				g.logf(Sensors, Caution, "SENS: hand-off failed, contact lost.")
				return
			}
			g.Ship.FCTrack, g.Ship.FCTarget = tr.Clone(), id
			g.logf(Tactical, Info, "TAC: track on %s received from Sensors, ±%s.", Designation(id), fmtDist(tr.PosSigma()))
		},
	})
	def(&OrderDef{
		Verb: "analyze", Role: Sensors, Summary: "Deep analysis of the contact: class, heat, damage", Base: 3,
		Check: func(g *Game, _ []Value) error {
			if id, _ := g.primaryContact(); id < 0 {
				return errNoContact
			}
			return nil
		},
		Complete: func(g *Game, _ *Order) {
			id, _ := g.primaryContact()
			a, err := g.analyzeContact(id)
			if err != nil {
				g.logf(Sensors, Caution, "SENS: analysis inconclusive: %v.", err)
				return
			}
			g.logf(Sensors, Info, "SENS: %s is a %s. Coolant ~%.0f K, radiators %s, %s. %s.",
				Designation(id), a.Class, a.CoolantT, map[bool]string{true: "out", false: "stowed"}[a.Radiators],
				map[bool]string{true: "under thrust", false: "coasting"}[a.Thrusting], capitalize(a.HullStatus))
		},
	})
}

// --- EW ------------------------------------------------------------------------

func ewOrders() {
	toggle(EW, "jam", "Jam enemy radar (they can still home on the noise)",
		func(g *Game, on bool) error {
			if on && g.Ship.EMCON {
				return errEMCON
			}
			return nil
		},
		func(g *Game, on bool) { g.Ship.Jamming = on })
	toggle(EW, "eccm", "Counter enemy jamming (costs power)", nil, func(g *Game, on bool) { g.Ship.ECCM = on })
	toggle(EW, "emcon", "Emissions control: silences radar, FC radar and jamming", nil,
		func(g *Game, on bool) {
			s := g.Ship
			s.EMCON = on
			if on && (s.SensorsActive || s.FCLock || s.Jamming) {
				s.SensorsActive, s.FCLock, s.Jamming = false, false, false
				g.logf(EW, Info, "EW: EMCON set. Active radar, fire control and jamming are down.")
			}
		})
	def(&OrderDef{
		Verb: "decoy", Role: EW, Summary: "Launch a decoy", Base: 1,
		Check: func(g *Game, _ []Value) error {
			if g.Ship.Decoys <= 0 {
				return sim.ErrNoDecoys
			}
			return nil
		},
		Start: func(g *Game, _ *Order) {
			if _, err := g.World.LaunchDecoy(g.Ship); err == nil {
				g.translateEvents(g.World.DrainEvents())
			}
		},
	})
	def(&OrderDef{
		Verb: "analyze", Role: EW, Summary: "Signal analysis: how well is the contact tracking us?", Base: 2,
		Check: func(g *Game, _ []Value) error {
			if id, _ := g.primaryContact(); id < 0 {
				return errNoContact
			}
			return nil
		},
		Complete: func(g *Game, _ *Order) {
			id, _ := g.primaryContact()
			sa, err := g.analyzeSignals(id)
			if err != nil {
				g.logf(EW, Caution, "EW: analysis failed: %v.", err)
				return
			}
			g.logf(EW, Info, "EW: %s", sa.summary(id))
		},
	})
}

func (sa *signalAnalysis) summary(id int) string {
	var b strings.Builder
	if math.IsInf(sa.TrackSigma, 1) {
		fmt.Fprintf(&b, "%s shows no sign of tracking us.", Designation(id))
	} else {
		fmt.Fprintf(&b, "%s is tracking us to about ±%s (estimate ×/÷%.1f).", Designation(id), fmtDist(sa.TrackSigma), sa.ConfidenceX)
	}
	if sa.FCLockOnUs {
		b.WriteString(" Their fire-control radar is on us.")
	}
	return b.String()
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
