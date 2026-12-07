package sim

import (
	"math"
	"testing"
)

// newShip returns a default ship added to a fresh world with no bodies.
func newShip(t *testing.T) (*World, *Ship) {
	t.Helper()
	w := NewWorld(42)
	return w, w.AddShip(NewShip("Test", DefaultSpec()))
}

func approx(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.6g, want %.6g ± %.3g", name, got, want, tol)
	}
}

// --- Thermal (design §5.1 calibration targets) ---

func TestThermalEquilibriumRadiatorsDeployed(t *testing.T) {
	w, s := newShip(t)
	for range 400 {
		w.Step()
	}
	// Q_in = 0.4·500 MW / 0.35; T⁴ = Q_in / (εσA)  ⇒  ≈ 865 K.
	qin := 0.4 * s.Spec.MaxPe / s.Spec.ReactorEff
	want := math.Pow(qin/(s.Spec.Emissivity*StefanBoltzmann*s.Spec.RadAreaDeployed), 0.25)
	approx(t, "equilibrium T", s.CoolantT, want, 2)
	approx(t, "design target", s.CoolantT, 865, 10)
}

func TestThermalRunningDarkHasAClock(t *testing.T) {
	w, s := newShip(t)
	s.RadiatorsDeployed = false
	ticks := 0
	for s.CoolantT < TempDamage && ticks < 200 {
		w.Step()
		ticks++
	}
	if ticks < 25 || ticks > 45 {
		t.Errorf("stowed radiators at 40%% reactor reached %v K in %d ticks; want 25–45", TempDamage, ticks)
	}
}

func TestThermalExplicitStepIsStable(t *testing.T) {
	// Hot ship, reactor off, radiators out: temperature must fall monotonically
	// toward equilibrium without overshoot or oscillation.
	w, s := newShip(t)
	s.CoolantT, s.ReactorSet, s.ReactorPe, s.Override = 1650, 0, 0, true
	prev := s.CoolantT
	for i := range 300 {
		w.Step()
		if s.CoolantT > prev+1e-9 || s.CoolantT < SpaceTemp {
			t.Fatalf("tick %d: T went %.2f -> %.2f", i, prev, s.CoolantT)
		}
		prev = s.CoolantT
	}
}

func TestScramAndContainment(t *testing.T) {
	w, s := newShip(t)
	s.RadiatorsDeployed, s.ReactorSet = false, 1
	for range 100 {
		w.Step()
	}
	if !s.Scrammed || s.Destroyed {
		t.Fatalf("expected SCRAM to save the ship: scrammed=%v destroyed=%v T=%.0f", s.Scrammed, s.Destroyed, s.CoolantT)
	}

	w, s = newShip(t)
	s.RadiatorsDeployed, s.ReactorSet, s.Override = false, 1.2, true
	for range 200 {
		w.Step()
	}
	if !s.Destroyed || s.Cause != "reactor containment failure" {
		t.Fatalf("override at 120%% with radiators stowed should end in containment failure; destroyed=%v cause=%q", s.Destroyed, s.Cause)
	}
}

func TestCoolantFlush(t *testing.T) {
	_, s := newShip(t)
	s.CoolantT = 1200
	for range s.Spec.Flushes {
		if !s.FlushCoolant() {
			t.Fatal("flush refused while charges remain")
		}
	}
	if s.FlushCoolant() {
		t.Fatal("flush allowed with no charges")
	}
	if s.CoolantT != 450 || s.IRTransient == 0 {
		t.Errorf("after 3 flushes T=%.0f (want 450) flare=%.3g", s.CoolantT, s.IRTransient)
	}
}

// --- Reactor and power ---

func TestReactorLag(t *testing.T) {
	w, s := newShip(t)
	s.ReactorSet = 1
	w.Step()
	w.Step()
	alpha := 1 - math.Exp(-Dt/s.Spec.ReactorTau)
	want := s.Spec.MaxPe * (1 - 0.6*(1-alpha)*(1-alpha))
	approx(t, "Pe after 2 ticks", s.ReactorPe, want, 1)
}

func TestPowerBusPriority(t *testing.T) {
	_, s := newShip(t)
	s.ReactorPe = 100e6 // 100 MW available
	s.Charging, s.PDArmed, s.Jamming, s.SensorsActive, s.Throttle = true, true, true, true, 1
	s.Priority = [NumLoads]Load{LoadLifeSupport, LoadEW, LoadSensors, LoadWeapons, LoadDrive}
	s.AllocatePower()
	// Life support 15 → EW 80 (fully fed) → sensors get the remaining 5 of 60.
	approx(t, "life support", s.Satisfaction[LoadLifeSupport], 1, 1e-12)
	approx(t, "EW", s.Satisfaction[LoadEW], 1, 1e-12)
	approx(t, "sensors", s.Satisfaction[LoadSensors], 5.0/60, 1e-12)
	approx(t, "weapons", s.Satisfaction[LoadWeapons], 0, 1e-12)
	approx(t, "drive", s.Satisfaction[LoadDrive], 0, 1e-12)
}

// --- Motion ---

func TestRocketEquationExactPerTick(t *testing.T) {
	w, s := newShip(t)
	s.ReactorSet, s.ReactorPe, s.Throttle = 1, s.Spec.MaxPe, 1
	m0 := s.Mass()
	for range 20 {
		w.Step()
	}
	want := s.Spec.Isp * G0 * math.Log(m0/s.Mass())
	approx(t, "Δv", s.Vel.Len(), want, want*1e-9)
	used := m0 - s.Mass()
	approx(t, "fuel used", used, 20*Dt*s.Spec.MaxThrust/(s.Spec.Isp*G0), 1e-6)
}

func TestTurnIsRateLimited(t *testing.T) {
	w, s := newShip(t)
	s.TargetHeading = math.Pi // 180° turn at 3°/s = 6 ticks
	for i := range 5 {
		w.Step()
		if math.Abs(WrapAngle(s.TargetHeading-s.Heading)) < 1e-9 {
			t.Fatalf("turn finished early, after %d ticks", i+1)
		}
	}
	w.Step()
	approx(t, "heading after 6 ticks", math.Abs(WrapAngle(s.Heading-math.Pi)), 0, 1e-9)
}

func TestFuelRunsOut(t *testing.T) {
	w, s := newShip(t)
	s.ReactorSet, s.ReactorPe, s.Throttle = 1, s.Spec.MaxPe, 1
	for range 200 {
		w.Step()
	}
	if s.Fuel != 0 {
		t.Fatalf("fuel = %v after 2000 s at full burn", s.Fuel)
	}
	want := s.Spec.Isp * G0 * math.Log((s.Spec.DryMass+s.Spec.FuelMax)/s.Spec.DryMass)
	approx(t, "total Δv", s.Vel.Len(), want, 1e-6)
}

// --- Gravity and orbits (§5.7) ---

func moon() *Body { return &Body{Name: "Moon", GM: 4.9e12, Radius: 1.7e6} }

func TestCircularOrbitStaysBounded(t *testing.T) {
	w := NewWorld(1)
	b := moon()
	w.Bodies = []*Body{b}
	s := w.AddShip(NewShip("Orbiter", DefaultSpec()))
	const r = 2.0e6
	s.Pos, s.Vel = V(r, 0), V(0, CircularSpeed(b.GM, r))
	period := 2 * math.Pi / CircularRate(b.GM, r)
	if n := period / Dt; n < 700 || n > 900 {
		t.Fatalf("period %.0f ticks; design says ≈800", n)
	}
	minR, maxR := r, r
	for range int(period/Dt) * 3 {
		w.Step()
		d := s.Pos.Len()
		minR, maxR = math.Min(minR, d), math.Max(maxR, d)
	}
	if (maxR-minR)/r > 0.01 {
		t.Errorf("radius drifted between %.0f and %.0f over 3 orbits", minR, maxR)
	}
	o := OrbitAbout(b, s.Pos, s.Vel, w.Time())
	if o.Escape || o.Ecc > 0.01 {
		t.Errorf("orbit degraded: %+v", o)
	}
}

func TestOrbitElements(t *testing.T) {
	b := moon()
	const r = 2.5e6
	vc := CircularSpeed(b.GM, r)
	o := OrbitAbout(b, V(r, 0), V(0, vc), 0)
	approx(t, "circular e", o.Ecc, 0, 1e-12)
	approx(t, "circular rp", o.Periapsis, r, 1e-3)

	esc := OrbitAbout(b, V(r, 0), V(0, vc*1.5), 0)
	if !esc.Escape || !math.IsInf(esc.Apoapsis, 1) {
		t.Errorf("1.5×v_circ should escape: %+v", esc)
	}

	// Slow tangential speed: periapsis inside the surface → collision course.
	low := OrbitAbout(b, V(r, 0), V(0, vc*0.5), 0)
	if low.PeriapsisAltitude() >= 0 {
		t.Errorf("expected impact trajectory, periapsis altitude %.0f", low.PeriapsisAltitude())
	}
}

func TestBodyOnRails(t *testing.T) {
	b := &Body{GM: 1, Radius: 1, Center: V(0, 0), OrbitRadius: 1000, Rate: 0.01}
	approx(t, "x(0)", b.PosAt(0).X, 1000, 1e-9)
	quarter := math.Pi / 2 / 0.01
	approx(t, "y(T/4)", b.PosAt(quarter).Y, 1000, 1e-9)
	approx(t, "speed", b.VelAt(123).Len(), 10, 1e-9)
}

func TestCollisionWithBody(t *testing.T) {
	w := NewWorld(1)
	b := moon()
	w.Bodies = []*Body{b}
	s := w.AddShip(NewShip("Doomed", DefaultSpec()))
	s.Pos, s.Vel = V(b.Radius+5000, 0), V(-1000, 0)
	for range 10 {
		w.Step()
	}
	if !s.Destroyed {
		t.Fatal("ship flew into the moon and survived")
	}
}

func TestProjectionMatchesWorld(t *testing.T) {
	w := NewWorld(1)
	b := moon()
	w.Bodies = []*Body{b}
	s := w.AddShip(NewShip("P", DefaultSpec()))
	s.Pos, s.Vel = V(3e6, 0), V(0, 1000)
	proj := ProjectBallistic(w.Bodies, s.Pos, s.Vel, w.Time(), 50)
	for i := range 50 {
		w.Step()
		if proj[i] != s.Pos {
			t.Fatalf("tick %d: projection %v != world %v", i+1, proj[i], s.Pos)
		}
	}
}

// --- Detection (§5.3 calibration) ---

func TestDetectionCalibration(t *testing.T) {
	_, cold := newShip(t)
	cold.RadiatorsDeployed, cold.CoolantT = false, 600
	if snr := PassiveSNR(cold.IRSignature(), cold.EMSignature(), 150e3, 1); snr < 2 || snr > 20 {
		t.Errorf("cold ship at 150 km: passive SNR %.2f, want a marginal detection (2–20)", snr)
	}
	if snr := PassiveSNR(cold.IRSignature(), cold.EMSignature(), 500e3, 1); snr > 1 {
		t.Errorf("cold ship at 500 km should be hard to see, SNR %.2f", snr)
	}

	_, burner := newShip(t)
	burner.ThrustFrac = 1
	if snr := PassiveSNR(burner.IRSignature(), burner.EMSignature(), 3000e3, 1); snr < 1 {
		t.Errorf("burning drive at 3,000 km: SNR %.2f, want ≥1", snr)
	}

	if snr := ActiveSNR(300e3, 1, 0); snr < 0.5 || snr > 5 {
		t.Errorf("radar at 300 km: SNR %.2f, want edge of range", snr)
	}
	_, jammer := newShip(t)
	jammer.Jamming = true
	jammer.AllocatePower()
	jammed100 := ActiveSNR(100e3, 1, JamNoise(jammer, 100e3))
	jammed30 := ActiveSNR(30e3, 1, JamNoise(jammer, 30e3))
	if jammed100 > 0.25*ActiveSNR(100e3, 1, 0) {
		t.Errorf("jamming barely helped at 100 km: %.2f", jammed100)
	}
	if jammed30 < 10 {
		t.Errorf("no burn-through at 30 km: SNR %.2f", jammed30)
	}
}

func twoShips(seed uint64, rangeM float64) (*World, *Ship, *Ship) {
	w := NewWorld(seed)
	a := w.AddShip(NewShip("Alpha", DefaultSpec()))
	b := w.AddShip(NewShip("Bravo", DefaultSpec()))
	b.Pos = V(rangeM, 0)
	return w, a, b
}

func TestSensingBuildsATrack(t *testing.T) {
	w, a, b := twoShips(7, 120e3)
	b.Vel = V(-200, 50)
	for range 15 {
		w.Step()
	}
	tr := a.Tracks[b.ID]
	if tr == nil {
		t.Fatal("no passive track on a ship 120 km away with radiators deployed")
	}
	if e := tr.Pos.Dist(b.Pos); e > 4*tr.PosSigma()+1000 {
		t.Errorf("track error %.0f m vs sigma %.0f m", e, tr.PosSigma())
	}
	passive := tr.PosSigma()
	a.SensorsActive = true
	for range 3 {
		w.Step()
	}
	if tr.PosSigma() > passive/3 {
		t.Errorf("active radar should sharpen the track: %.0f -> %.0f m", passive, tr.PosSigma())
	}
}

func TestOcclusionBlocksSensors(t *testing.T) {
	w, a, b := twoShips(7, 6e6)
	w.Bodies = []*Body{{Name: "Moon", GM: 0, Radius: 1.7e6, Center: V(3e6, 0)}}
	b.ThrustFrac = 1 // even a bright target is invisible behind the moon
	a.SensorsActive = true
	for range 10 {
		w.Step()
	}
	if a.Tracks[b.ID] != nil {
		t.Fatal("tracked a ship through a moon")
	}
	if !Occluded(w.Bodies, a.Pos, b.Pos, 0) || Occluded(w.Bodies, a.Pos, V(0, 5e6), 0) {
		t.Fatal("occlusion geometry wrong")
	}
}

func TestDeterminism(t *testing.T) {
	run := func() []Vec2 {
		w, a, b := twoShips(99, 200e3)
		b.Evasive, b.Throttle = true, 0.5
		a.SensorsActive, b.Jamming = true, true
		var out []Vec2
		for range 40 {
			w.Step()
			if tr := a.Tracks[b.ID]; tr != nil {
				out = append(out, tr.Pos)
			}
			out = append(out, b.Pos)
		}
		return out
	}
	x, y := run(), run()
	if len(x) != len(y) {
		t.Fatal("runs diverged in length")
	}
	for i := range x {
		if x[i] != y[i] {
			t.Fatalf("runs diverged at %d: %v vs %v", i, x[i], y[i])
		}
	}
}
