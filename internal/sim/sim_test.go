package sim

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestRK4ExponentialDecay(t *testing.T) {
	// dy/dt = -k y  =>  y(t) = exp(-k t)
	const k = 0.7
	f := func(_ float64, y, dy []float64) { dy[0] = -k * y[0] }
	var rk RK4
	y := []float64{1}
	h, tEnd := 0.1, 5.0
	for t := 0.0; t < tEnd-1e-9; t += h {
		rk.Step(f, t, h, y)
	}
	want := math.Exp(-k * tEnd)
	if err := math.Abs(y[0] - want); err > 1e-6 {
		t.Fatalf("y(5) = %.9f, want %.9f (err %.2e)", y[0], want, err)
	}
}

func TestRK4HarmonicOscillatorEnergy(t *testing.T) {
	// x'' = -x ; energy (x^2 + v^2)/2 should be nearly conserved.
	f := func(_ float64, y, dy []float64) { dy[0], dy[1] = y[1], -y[0] }
	var rk RK4
	y := []float64{1, 0}
	for i := 0; i < 10000; i++ { // ~16 periods with h = 0.01
		rk.Step(f, 0, 0.01, y)
	}
	if e := (y[0]*y[0] + y[1]*y[1]) / 2; math.Abs(e-0.5) > 1e-6 {
		t.Fatalf("energy drifted to %.9f", e)
	}
}

func TestWrapAndCompass(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{0, 0}, {math.Pi, math.Pi}, {-math.Pi, math.Pi}, {3 * math.Pi, math.Pi}, {2*math.Pi + 0.5, 0.5}, {-0.5, -0.5},
	} {
		if got := WrapAngle(tc.in); math.Abs(got-tc.want) > 1e-12 {
			t.Errorf("WrapAngle(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	// +Y is north (000), +X is east (090).
	if got := CompassDeg(math.Pi / 2); math.Abs(got) > 1e-9 {
		t.Errorf("north = %v", got)
	}
	if got := CompassDeg(0); math.Abs(got-90) > 1e-9 {
		t.Errorf("east = %v", got)
	}
	for _, deg := range []float64{0, 45, 90, 180, 270, 359} {
		if got := CompassDeg(FromCompassDeg(deg)); math.Abs(got-deg) > 1e-9 && math.Abs(got-deg) < 359.999 {
			t.Errorf("round trip %v -> %v", deg, got)
		}
	}
}

func TestClosestApproach(t *testing.T) {
	// Target 10 km east, 1 km north, closing west at 100 m/s: CPA 1 km at t=100 s.
	tc, d := ClosestApproach(V(10000, 1000), V(-100, 0))
	if math.Abs(tc-100) > 1e-9 || math.Abs(d-1000) > 1e-9 {
		t.Fatalf("got t=%v d=%v", tc, d)
	}
	// Opening: CPA is now.
	if tc, _ := ClosestApproach(V(1000, 0), V(10, 0)); tc != 0 {
		t.Fatalf("opening target CPA time %v, want 0", tc)
	}
}

func TestTrackConvergesOnConstantVelocityTarget(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	truePos, trueVel := V(100e3, -50e3), V(-1200, 300)
	const sigma, dt = 500.0, 10.0
	meas := func(p Vec2) Vec2 { return p.Add(V(rng.NormFloat64()*sigma, rng.NormFloat64()*sigma)) }

	tr := NewTrack(meas(truePos), sigma, 0, 0.5)
	for i := 1; i <= 30; i++ {
		truePos = truePos.Add(trueVel.Scale(dt))
		tr.Update(meas(truePos), sigma, float64(i)*dt)
	}
	if e := tr.Pos.Dist(truePos); e > 3*sigma {
		t.Errorf("position error %.0f m exceeds 3 sigma of a single measurement", e)
	}
	if tr.PosSigma() >= sigma {
		t.Errorf("filtered sigma %.0f should beat measurement sigma %.0f", tr.PosSigma(), sigma)
	}
	if e := tr.Vel.Dist(trueVel); e > 50 {
		t.Errorf("velocity error %.1f m/s too large", e)
	}

	// Coasting without measurements must grow uncertainty.
	before := tr.PosSigma()
	tr.PredictTo(tr.Time + 120)
	if tr.PosSigma() <= before {
		t.Errorf("sigma did not grow while coasting: %.1f -> %.1f", before, tr.PosSigma())
	}
}

func TestTrackCloneIsIndependent(t *testing.T) {
	a := NewTrack(V(0, 0), 100, 0, 1)
	b := a.Clone()
	b.Update(V(50, 50), 10, 10)
	if a.Updates != 1 || a.Pos != V(0, 0) {
		t.Fatal("updating the clone changed the original")
	}
	if (*Track)(nil).Clone() != nil {
		t.Fatal("nil clone should be nil")
	}
}
