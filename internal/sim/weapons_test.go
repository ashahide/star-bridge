package sim

import (
	"math"
	"testing"
)

// perfectLock gives a an FC track that exactly matches b's state.
func perfectLock(w *World, a, b *Ship) {
	tr := NewTrack(b.Pos, 1, w.Time(), TrackAccel)
	tr.Vel = b.Vel
	tr.cx.vv, tr.cy.vv = 0.01, 0.01
	a.FCTrack, a.FCTarget = tr, b.ID
}

func TestRailgunPerfectTrackHits(t *testing.T) {
	w, a, b := twoShips(3, 50e3)
	b.Hull = 1e9 // keep it alive for the statistics
	perfectLock(w, a, b)
	hits := 0
	for range 100 {
		a.CapE = a.Spec.CapMax
		res, err := w.FireRailgun(a)
		if err != nil {
			t.Fatal(err)
		}
		if res.Hit {
			hits++
		}
	}
	if hits < 90 {
		t.Errorf("perfect track at 50 km hit %d/100", hits)
	}
}

func TestRailgunPkEstimateTracksReality(t *testing.T) {
	// A coarse (but unbiased) track: the estimate and the outcome should agree.
	w, a, b := twoShips(5, 80e3)
	b.Hull = 1e9
	hits, n := 0, 400
	pkSum := 0.0
	for range n {
		tr := NewTrack(w.noisy(b.Pos, 60), 60, w.Time(), TrackAccel)
		tr.Vel = b.Vel
		tr.cx.vv, tr.cy.vv = 0.01, 0.01
		a.FCTrack, a.FCTarget = tr, b.ID
		pk, _ := EstimatePk(a, tr, b.EffectiveRadius(), 0)
		pkSum += pk
		a.CapE = a.Spec.CapMax
		if res, _ := w.FireRailgun(a); res.Hit {
			hits++
		}
	}
	est, got := pkSum/float64(n), float64(hits)/float64(n)
	if math.Abs(est-got) > 0.12 {
		t.Errorf("estimated Pk %.2f vs observed %.2f", est, got)
	}
}

func TestRailgunPreconditions(t *testing.T) {
	w, a, b := twoShips(1, 50e3)
	if _, err := w.FireRailgun(a); err != ErrNoFCTrack {
		t.Errorf("want ErrNoFCTrack, got %v", err)
	}
	perfectLock(w, a, b)
	if _, err := w.FireRailgun(a); err != ErrNoCharge {
		t.Errorf("want ErrNoCharge, got %v", err)
	}
	a.CapE = a.Spec.ShotEnergy
	t0 := a.CoolantT
	if _, err := w.FireRailgun(a); err != nil {
		t.Fatal(err)
	}
	if a.CapE != 0 || a.CoolantT <= t0 {
		t.Errorf("shot should drain caps and add heat: E=%v ΔT=%v", a.CapE, a.CoolantT-t0)
	}
}

func TestEvasionLowersHitRate(t *testing.T) {
	rate := func(evasive bool) float64 {
		w, a, b := twoShips(11, 150e3)
		b.Hull, b.Evasive, b.RadiatorsDeployed = 1e9, evasive, false
		b.AllocatePower()
		perfectLock(w, a, b)
		hits := 0
		for range 300 {
			a.CapE = a.Spec.CapMax
			if res, _ := w.FireRailgun(a); res.Hit {
				hits++
			}
		}
		return float64(hits) / 300
	}
	if calm, jink := rate(false), rate(true); jink >= calm-0.1 {
		t.Errorf("evasive pattern should cut hit rate: %.2f -> %.2f", calm, jink)
	}
}

func launchAt(seed uint64, rangeM float64, pd bool, decoys int) (hit, killed, seduced bool) {
	w, a, b := twoShips(seed, rangeM)
	b.Hull = 1e9
	b.PDArmed = pd
	b.AllocatePower()
	perfectLock(w, a, b)
	if _, err := w.LaunchMissile(a); err != nil {
		panic(err)
	}
	for range decoys {
		if _, err := w.LaunchDecoy(b); err != nil {
			panic(err)
		}
	}
	for range 40 {
		w.Step()
		for _, e := range w.DrainEvents() {
			switch e.Kind {
			case EvMissileHit:
				hit = true
			case EvMissileKilled:
				killed = true
			case EvMissileSeduced:
				seduced = true
			}
		}
		if len(w.Missiles) == 0 {
			break
		}
	}
	return
}

func TestMissilesHitUndefendedTargets(t *testing.T) {
	hits := 0
	for seed := range uint64(20) {
		if hit, _, _ := launchAt(seed, 120e3, false, 0); hit {
			hits++
		}
	}
	if hits < 18 {
		t.Errorf("undefended target hit by %d/20 missiles", hits)
	}
}

func TestPointDefenseAndDecoysHelp(t *testing.T) {
	const n = 60
	var pdKills, seductions, pdHits, decoyHits int
	for seed := range uint64(n) {
		hit, killed, _ := launchAt(seed, 120e3, true, 0)
		if killed {
			pdKills++
		}
		if hit {
			pdHits++
		}
		hit, _, seduced := launchAt(seed+1000, 120e3, false, 2)
		if seduced {
			seductions++
		}
		if hit {
			decoyHits++
		}
	}
	if pdKills < n/10 || pdKills > n*9/10 {
		t.Errorf("point defense killed %d/%d: should matter but not be perfect", pdKills, n)
	}
	if seductions < n/10 || decoyHits > n*9/10 {
		t.Errorf("decoys: %d seductions, %d hits of %d", seductions, decoyHits, n)
	}
	t.Logf("PD kills %d/%d (hits %d); decoy seductions %d/%d (hits %d)", pdKills, n, pdHits, seductions, n, decoyHits)
}

func TestMissileNeedsAndUsesInventory(t *testing.T) {
	w, a, b := twoShips(1, 100e3)
	if _, err := w.LaunchMissile(a); err != ErrNoFCTrack {
		t.Errorf("want ErrNoFCTrack, got %v", err)
	}
	perfectLock(w, a, b)
	for range a.Spec.MissileCap {
		if _, err := w.LaunchMissile(a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.LaunchMissile(a); err != ErrNoMissiles {
		t.Errorf("want ErrNoMissiles, got %v", err)
	}
	if got := len(w.MissilesInbound(b.ID)); got != a.Spec.MissileCap {
		t.Errorf("inbound = %d", got)
	}
}

func TestSegmentHelpers(t *testing.T) {
	u, d := segmentCPA(V(-100, 10), V(100, 10))
	approx(t, "cpa u", u, 0.5, 1e-12)
	approx(t, "cpa d", d, 10, 1e-12)
	// Path from x=-100 to x=100 at y=0 spends 40/200 of its length within R=20.
	approx(t, "inside", timeInside(V(-100, 0), V(100, 0), 20, 1), 0.2, 1e-12)
	approx(t, "inside before cpa", timeInside(V(-100, 0), V(100, 0), 20, 0.5), 0.1, 1e-12)
	approx(t, "miss", timeInside(V(-100, 50), V(100, 50), 20, 1), 0, 1e-12)
}
