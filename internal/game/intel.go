package game

import (
	"fmt"
	"math"
	"sort"

	"github.com/ashahide/star-bridge/internal/sim"
)

// intel is station knowledge that goes beyond the sim's tracks: analyses,
// classifications and detected emissions. Everything here was earned by a
// station action or a sensor detection; none of it is free truth.
type intel struct {
	// Sensors' deep analysis, by contact ID.
	analysis map[int]*contactAnalysis
	// Emissions EW detected from each contact on the last tick.
	emissions map[int]emissions
	// EW signal analysis of how well a contact tracks us.
	signal map[int]*signalAnalysis
}

type contactAnalysis struct {
	Tick       int
	Class      string
	CoolantT   float64 // estimate, K
	Radiators  bool
	Thrusting  bool
	HullStatus string
}

type emissions struct {
	Radar, FCLockOnUs, Jamming bool
}

type signalAnalysis struct {
	ID          int // contact analyzed
	Tick        int
	TrackSigma  float64 // estimated σ of their track on us; +Inf if they have none
	FCLockOnUs  bool
	ConfidenceX float64 // ± factor on the estimate
}

func (in *intel) init() {
	in.analysis = map[int]*contactAnalysis{}
	in.emissions = map[int]emissions{}
	in.signal = map[int]*signalAnalysis{}
}

// update refreshes passive emission detection (EW's console). Emitters are
// detected when their EM output would give a passive SNR above 3.
func (in *intel) update(g *Game) {
	me := g.Ship
	prev := in.emissions
	in.emissions = map[int]emissions{}
	defer func() { in.callOut(g, prev) }()
	eff := me.Integrity[sim.SysEW]
	for _, o := range g.World.Ships {
		if o == me || !o.Alive() || sim.Occluded(g.World.Bodies, me.Pos, o.Pos, g.World.Time()) {
			continue
		}
		r := me.Pos.Dist(o.Pos)
		if sim.PassiveSNR(0, o.EMSignature(), r, eff) < 3 {
			continue
		}
		in.emissions[o.ID] = emissions{
			Radar:      (o.SensorsActive || o.ActivePulse) && !o.EMCON,
			FCLockOnUs: o.FCLock && o.FCTarget == me.ID && !o.EMCON,
			Jamming:    o.Jamming && !o.EMCON,
		}
	}
}

// callOut has EW announce emitters switching on (design §4.6: the lock
// warning is the most urgent thing EW says).
func (in *intel) callOut(g *Game, prev map[int]emissions) {
	for _, id := range sortedKeys(in.emissions) {
		e, p, c := in.emissions[id], prev[id], Designation(id)
		switch {
		case e.FCLockOnUs && !p.FCLockOnUs:
			g.logf(EW, Warning, "EW: fire-control lock on us from %s!", c)
		case e.Jamming && !p.Jamming:
			g.logf(EW, Caution, "EW: %s is jamming.", c)
		case e.Radar && !p.Radar:
			g.logf(EW, Caution, "EW: %s search radar active.", c)
		}
	}
}

func sortedKeys[V any](m map[int]V) []int {
	ks := make([]int, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Ints(ks)
	return ks
}

// --- Contacts as the stations know them ---------------------------------

// Designation is how the crew names a contact: C1, C2, ...
func Designation(id int) string { return fmt.Sprintf("C%d", id) }

// contactIDs lists the contacts Sensors currently tracks, in ID order.
func (g *Game) contactIDs() []int {
	ids := make([]int, 0, len(g.Ship.Tracks))
	for id, tr := range g.Ship.Tracks {
		if tr.Valid {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	return ids
}

// primaryContact is the lowest-numbered tracked contact.
func (g *Game) primaryContact() (int, *sim.Track) {
	ids := g.contactIDs()
	if len(ids) == 0 {
		return -1, nil
	}
	return ids[0], g.Ship.Tracks[ids[0]]
}

// inboundMissiles counts missiles heading for us that Sensors can see (their
// motors are bright: line of sight is enough).
func (g *Game) inboundMissiles() (n int, nearest float64) {
	nearest = math.Inf(1)
	for _, m := range g.World.MissilesInbound(g.Ship.ID) {
		if sim.Occluded(g.World.Bodies, g.Ship.Pos, m.Pos, g.World.Time()) {
			continue
		}
		n++
		nearest = math.Min(nearest, m.Pos.Dist(g.Ship.Pos))
	}
	return n, nearest
}

// detectionRange is EW's estimate of the range at which a sensor like ours
// would get a solid passive detection (SNR 3) of our current signature.
func detectionRange(s *sim.Ship) float64 {
	return math.Sqrt((s.IRSignature()*sim.IRGain + s.EMSignature()*sim.EMGain) / 3)
}

// analyzeContact performs Sensors' deep analysis. The quality depends on the
// track: a poor track gives no classification.
func (g *Game) analyzeContact(id int) (*contactAnalysis, error) {
	tr := g.Ship.Tracks[id]
	o := g.World.Ship(id)
	if tr == nil || o == nil {
		return nil, fmt.Errorf("lost the contact during analysis")
	}
	if tr.PosSigma() > 10e3 {
		return nil, fmt.Errorf("track too weak to analyze (±%s); need better than ±10 km", fmtDist(tr.PosSigma()))
	}
	rng := g.World.Rng
	a := &contactAnalysis{
		Tick:      g.Tick,
		Class:     "warship, " + Hive.Frigate().Designation() + " (drive and radiator profile match)",
		CoolantT:  o.CoolantT + rng.NormFloat64()*40,
		Radiators: o.RadiatorsDeployed,
		Thrusting: o.ThrustFrac > 0.05,
	}
	switch {
	case o.Hull > 75:
		a.HullStatus = "no visible damage"
	case o.Hull > 40:
		a.HullStatus = "venting, moderate damage"
	default:
		a.HullStatus = "heavy damage, debris trail"
	}
	g.intel.analysis[id] = a
	return a, nil
}

// analyzeSignals performs EW's signal analysis on a contact: how well do
// they track us? The estimate is noisy (±30%).
func (g *Game) analyzeSignals(id int) (*signalAnalysis, error) {
	o := g.World.Ship(id)
	if o == nil || !o.Alive() {
		return nil, fmt.Errorf("no emitter to analyze")
	}
	sa := &signalAnalysis{ID: id, Tick: g.Tick, TrackSigma: math.Inf(1), ConfidenceX: 1.3}
	if tr := o.Tracks[g.Ship.ID]; tr != nil && tr.Valid {
		sa.TrackSigma = tr.PosSigma() * math.Exp(g.World.Rng.NormFloat64()*0.25)
	}
	sa.FCLockOnUs = o.FCLock && o.FCTarget == g.Ship.ID
	g.intel.signal[id] = sa
	return sa, nil
}
