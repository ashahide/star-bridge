package sim

import (
	"math"
	"math/rand/v2"
)

// Subsystem is a damageable part of the ship. Integrity (0..1) scales its
// performance.
type Subsystem int

const (
	SysReactor Subsystem = iota
	SysDrive
	SysRadiators
	SysSensors
	SysWeapons
	SysEW
	SysLifeSupport
	NumSubsystems
)

var subsystemNames = [NumSubsystems]string{"Reactor", "Drive", "Radiators", "Sensors", "Weapons", "EW", "Life Support"}

func (s Subsystem) String() string { return subsystemNames[s] }

// Load is an electrical consumer group on the power bus (design §5.2).
type Load int

const (
	LoadLifeSupport Load = iota
	LoadDrive
	LoadSensors
	LoadWeapons
	LoadEW
	NumLoads
)

var loadNames = [NumLoads]string{"Life Support", "Drive", "Sensors", "Weapons", "EW"}

func (l Load) String() string { return loadNames[l] }

// Spec holds a ship class's constants. Units are SI.
type Spec struct {
	DryMass, FuelMax float64 // kg
	MaxThrust        float64 // N
	Isp              float64 // s
	TurnRate         float64 // rad/s
	LateralFrac      float64 // lateral (jink) thrust as a fraction of MaxThrust

	MaxPe      float64 // W electric at 100% reactor
	ReactorEff float64 // electric / thermal
	ReactorTau float64 // s, first-order lag time constant

	HeatCap         float64 // J/K, coolant loop
	RadAreaDeployed float64 // m^2
	RadAreaStowed   float64 // m^2
	Emissivity      float64
	DriveWaste      float64 // W of heat at full thrust
	PlumeIR         float64 // W-equivalent IR signature at full thrust
	FlushDrop       float64 // K removed by an emergency coolant flush
	FlushFlare      float64 // W-equivalent IR flare from a flush

	CapMax, CapLeak float64 // J; fraction lost per second
	ChargePower     float64 // W drawn while charging
	ShotEnergy      float64 // J per railgun slug
	ShotHeat        float64 // fraction of shot energy dumped into the coolant
	SlugSpeed       float64 // m/s
	SlugDamage      float64 // hull points
	Dispersion      float64 // rad, 1-sigma per axis at full weapons integrity

	Radius        float64 // m, hull cross-section radius
	RadiatorBloat float64 // radius multiplier with radiators deployed

	MissileCap, DecoyCap, Flushes int
	Missile                       MissileSpec
	Decoy                         DecoySpec
	PDRange, PDKillRate           float64 // m; kills per second inside range (Poisson rate)
	FCCueSigma                    float64 // m; FC radar needs a track at least this good to acquire
}

// MissileSpec describes a ship's missiles.
type MissileSpec struct {
	Accel       float64 // m/s^2
	Burn        float64 // s of thrust available
	Seeker      float64 // m, terminal seeker acquisition range
	Reserve     float64 // fraction of burn held back for terminal homing
	Damage      float64 // hull points
	LaunchSpeed float64 // m/s added along the launcher's heading
	Life        float64 // s before self-destruct
}

// DecoySpec describes a ship's decoys.
type DecoySpec struct {
	IR, EM     float64 // signatures
	Life       float64 // s
	EjectSpeed float64 // m/s
}

// DefaultSpec is the player's frigate class. Numbers follow design §5 and are
// tuned in playtesting.
func DefaultSpec() Spec {
	return Spec{
		DryMass: 2.0e6, FuelMax: 1.5e5, MaxThrust: 4.0e6, Isp: 3000,
		TurnRate: 3 * math.Pi / 180, LateralFrac: 0.35,
		MaxPe: 500e6, ReactorEff: 0.35, ReactorTau: 20,
		HeatCap: 2.5e8, RadAreaDeployed: 20000, RadAreaStowed: 1500, Emissivity: 0.9,
		DriveWaste: 200e6, PlumeIR: 5e9, FlushDrop: 250, FlushFlare: 4e9,
		CapMax: 2.0e9, CapLeak: 1e-4, ChargePower: 60e6, ShotEnergy: 5e8, ShotHeat: 0.3,
		SlugSpeed: 8000, SlugDamage: 12, Dispersion: 2e-4,
		Radius: 60, RadiatorBloat: 1.8,
		MissileCap: 6, DecoyCap: 4, Flushes: 3,
		Missile: MissileSpec{Accel: 250, Burn: 60, Seeker: 40e3, Reserve: 0.4, Damage: 30, LaunchSpeed: 100, Life: 400},
		Decoy:   DecoySpec{IR: 3e9, EM: 1e8, Life: 120, EjectSpeed: 200},
		PDRange: 15e3, PDKillRate: 0.25,
		FCCueSigma: 20e3,
	}
}

// Ship is one vessel's true state. Only the sim and the game's knowledge layer
// read it; the UI never sees it directly.
type Ship struct {
	ID   int
	Name string
	Spec Spec

	// Motion
	Pos, Vel      Vec2
	Heading       float64 // rad
	TargetHeading float64 // rad, where helm is turning to
	Fuel          float64 // kg
	Throttle      float64 // 0..1
	Evasive       bool
	Jink          float64 // -1..1 lateral command this tick (set by the world when evasive)

	// Reactor and heat
	ReactorSet        float64 // 0..1 (up to 1.2 with Override)
	ReactorPe         float64 // W electric actually produced
	Scrammed          bool
	Override          bool
	CoolantT          float64 // K
	RadiatorsDeployed bool
	Flushes           int
	IRTransient       float64 // W-equivalent, decays by half each tick

	// Weapons and countermeasures
	CapE     float64 // J
	Charging bool
	Missiles int
	Decoys   int
	PDArmed  bool

	// Sensors and EW
	SensorsActive bool // continuous active radar
	// SensorFusion multiplies passive sensitivity (≥1) when Sensors and EW
	// fuse their data; set by the game each tick.
	SensorFusion  float64
	ActivePulse   bool // one active pulse on the next sensing pass
	FCLock        bool // fire-control radar on FCTarget
	Jamming, ECCM bool
	EMCON         bool

	// Power bus
	ReadinessLoad float64 // W, set by the alert condition
	Priority      [NumLoads]Load
	Demand        [NumLoads]float64
	Satisfaction  [NumLoads]float64

	// Condition
	Hull      float64 // 0..100
	Integrity [NumSubsystems]float64
	Destroyed bool
	Cause     string

	// Knowledge held by this ship's stations
	Tracks   map[int]*Track // sensor tracks by ship ID
	FCTrack  *Track         // tactical's fire-control track
	FCTarget int            // ship ID the FC track refers to

	// Last-tick diagnostics (truth; consoles read them through the game layer)
	ThrustFrac float64 // main thrust delivered / MaxThrust
	Accel      Vec2    // mean thrust acceleration over the last tick
	HeatIn     float64 // W
	HeatOut    float64 // W
}

// NewShip returns a ship at rest, reactor at 40%, radiators deployed.
func NewShip(name string, spec Spec) *Ship {
	s := &Ship{
		Name: name, Spec: spec,
		Fuel: spec.FuelMax, ReactorSet: 0.4, ReactorPe: 0.4 * spec.MaxPe,
		CoolantT: 650, RadiatorsDeployed: true, Flushes: spec.Flushes,
		Missiles: spec.MissileCap, Decoys: spec.DecoyCap,
		Hull:     100,
		Priority: [NumLoads]Load{LoadLifeSupport, LoadSensors, LoadWeapons, LoadEW, LoadDrive},
		Tracks:   map[int]*Track{},
		FCTarget: -1,
	}
	for i := range s.Integrity {
		s.Integrity[i] = 1
	}
	s.AllocatePower()
	return s
}

// Alive reports whether the ship is still in the fight.
func (s *Ship) Alive() bool { return !s.Destroyed }

// Mass is the current total mass.
func (s *Ship) Mass() float64 { return s.Spec.DryMass + s.Fuel }

// DeltaV is the remaining velocity change at full tank usage (rocket equation).
func (s *Ship) DeltaV() float64 { return s.Spec.Isp * G0 * math.Log(s.Mass()/s.Spec.DryMass) }

// MaxAccel is the main-drive acceleration at full throttle right now.
func (s *Ship) MaxAccel() float64 {
	return s.Spec.MaxThrust * s.Integrity[SysDrive] / s.Mass()
}

// TurnRate is the current maximum turn rate (thrusters degrade with the drive,
// but never below 30%).
func (s *Ship) TurnRate() float64 {
	return s.Spec.TurnRate * (0.3 + 0.7*s.Integrity[SysDrive])
}

// RadiatorArea is the effective radiating area now.
func (s *Ship) RadiatorArea() float64 {
	if s.RadiatorsDeployed {
		return s.Spec.RadAreaStowed + (s.Spec.RadAreaDeployed-s.Spec.RadAreaStowed)*s.Integrity[SysRadiators]
	}
	return s.Spec.RadAreaStowed
}

// HeatRejection is the radiated power at coolant temperature T.
func (s *Ship) HeatRejection(T float64) float64 {
	return s.Spec.Emissivity * StefanBoltzmann * s.RadiatorArea() * (math.Pow(T, 4) - math.Pow(SpaceTemp, 4))
}

// EffectiveRadius is the hit radius; deployed radiators make a bigger target.
func (s *Ship) EffectiveRadius() float64 {
	if s.RadiatorsDeployed {
		return s.Spec.Radius * s.Spec.RadiatorBloat
	}
	return s.Spec.Radius
}

// ReactorLimit is the highest permitted setpoint.
func (s *Ship) ReactorLimit() float64 {
	if s.Override {
		return 1.2
	}
	return 1.0
}

// IRSignature is the infrared output seen by other sensors (W-equivalent).
func (s *Ship) IRSignature() float64 {
	return s.HeatRejection(s.CoolantT) + s.ThrustFrac*s.Spec.PlumeIR + s.IRTransient
}

// EMSignature is the electromagnetic emission seen by other sensors.
func (s *Ship) EMSignature() float64 {
	em := 1e5
	if s.EMCON {
		return 2e3
	}
	if s.SensorsActive || s.ActivePulse {
		em += 1e8
	}
	if s.FCLock {
		em += 1e8
	}
	if s.Jamming {
		em += 1e9 * s.ewEff()
	}
	return em
}

func (s *Ship) ewEff() float64 { return s.Integrity[SysEW] * s.Satisfaction[LoadEW] }

// computeDemand sets each load's demand from current settings.
func (s *Ship) computeDemand() {
	d := &s.Demand
	d[LoadLifeSupport] = 15e6 + s.ReadinessLoad
	thr := s.Throttle
	if s.Evasive {
		thr = math.Max(thr, s.Spec.LateralFrac)
	}
	d[LoadDrive] = 60e6 * thr
	d[LoadSensors] = 10e6
	if (s.SensorsActive || s.ActivePulse) && !s.EMCON {
		d[LoadSensors] += 50e6
	}
	d[LoadWeapons] = 0
	if s.Charging && s.CapE < s.Spec.CapMax {
		d[LoadWeapons] += s.Spec.ChargePower
	}
	if s.PDArmed {
		d[LoadWeapons] += 25e6
	}
	if s.FCLock && !s.EMCON {
		d[LoadWeapons] += 40e6
	}
	d[LoadEW] = 0
	if s.Jamming && !s.EMCON {
		d[LoadEW] += 80e6
	}
	if s.ECCM {
		d[LoadEW] += 30e6
	}
}

// AllocatePower distributes ReactorPe over the loads in priority order.
func (s *Ship) AllocatePower() {
	s.computeDemand()
	avail := s.ReactorPe
	for _, l := range s.Priority {
		d := s.Demand[l]
		if d <= 0 {
			s.Satisfaction[l] = 1
			continue
		}
		a := math.Min(d, avail)
		avail -= a
		s.Satisfaction[l] = a / d
	}
}

// TotalDemand is the sum of all load demands.
func (s *Ship) TotalDemand() float64 {
	t := 0.0
	for _, d := range s.Demand {
		t += d
	}
	return t
}

// step advances the ship by one tick (design §5.1, steps 1–9). grav is the
// gravitational acceleration at the ship's position at the start of the tick.
func (s *Ship) step(grav Vec2) {
	sp := &s.Spec

	// 1. Power for this tick.
	s.AllocatePower()

	// 2. Rate-limited turn.
	maxTurn := s.TurnRate() * Dt
	s.Heading = WrapAngle(s.Heading + Clamp(WrapAngle(s.TargetHeading-s.Heading), -maxTurn, maxTurn))

	// 3–4. Propellant and thrust (exact rocket equation over the tick).
	driveEff := s.Integrity[SysDrive] * s.Satisfaction[LoadDrive]
	main := sp.MaxThrust * Clamp(s.Throttle, 0, 1) * driveEff
	lat := 0.0
	if s.Evasive {
		lat = sp.LateralFrac * sp.MaxThrust * driveEff * Clamp(s.Jink, -1, 1)
	}
	var dvThrust Vec2
	s.ThrustFrac = 0
	if f := math.Hypot(main, lat); f > 0 && s.Fuel > 0 {
		m0 := s.Mass()
		burn := math.Min(s.Fuel, f*Dt/(sp.Isp*G0))
		s.Fuel -= burn
		dv := sp.Isp * G0 * math.Log(m0/s.Mass())
		fwd := FromAngle(s.Heading)
		dir := fwd.Scale(main).Add(fwd.Perp().Scale(lat)).Scale(1 / f)
		dvThrust = dir.Scale(dv)
		s.ThrustFrac = main / sp.MaxThrust * (burn / (f * Dt / (sp.Isp * G0)))
	}
	s.Accel = dvThrust.Scale(1 / Dt)

	// 5–6. Velocity, then position (semi-implicit Euler).
	s.Vel = s.Vel.Add(dvThrust).Add(grav.Scale(Dt))
	s.Pos = s.Pos.Add(s.Vel.Scale(Dt))

	// 7–8. Reactor lag and coolant loop.
	s.reactorAndHeat()

	// 9. Capacitor bank.
	charge := 0.0
	if s.Charging {
		charge = sp.ChargePower * s.Satisfaction[LoadWeapons] * s.Integrity[SysWeapons]
	}
	s.CapE = math.Min(sp.CapMax, (1-sp.CapLeak*Dt)*s.CapE+charge*Dt)

	s.IRTransient /= 2
}

// reactorAndHeat applies steps 7 and 8 of the per-tick update. Heat uses the
// reactor output at the start of the tick.
func (s *Ship) reactorAndHeat() {
	sp := &s.Spec
	peK := s.ReactorPe

	// 7. Reactor lag toward the setpoint.
	set := Clamp(s.ReactorSet, 0, s.ReactorLimit())
	if s.Scrammed {
		set = 0
	}
	s.ReactorPe += lagAlpha(sp.ReactorTau) * (set*sp.MaxPe*s.Integrity[SysReactor] - s.ReactorPe)

	// 8. Coolant loop: explicit step of C·ΔT = Δt·(Q_in − Q_out).
	s.HeatIn = peK/sp.ReactorEff + sp.DriveWaste*s.ThrustFrac
	s.HeatOut = s.HeatRejection(s.CoolantT)
	s.CoolantT = math.Max(SpaceTemp, s.CoolantT+Dt*(s.HeatIn-s.HeatOut)/sp.HeatCap)
}

// ProjectThermal predicts coolant temperature for the next n ticks if the
// reactor were set to set and the radiators were deployed or not, assuming
// the current drive burn continues. It runs the same update rule as the real
// tick (including the SCRAM interlock) on a copy of the ship.
func (s *Ship) ProjectThermal(set float64, deployed bool, n int) []float64 {
	c := *s
	c.ReactorSet, c.RadiatorsDeployed = set, deployed
	out := make([]float64, n)
	for i := range out {
		c.reactorAndHeat()
		if c.CoolantT >= TempScram && !c.Override {
			c.Scrammed = true
		}
		out[i] = c.CoolantT
	}
	return out
}

// AddHeat dumps energy (J) into the coolant loop.
func (s *Ship) AddHeat(j float64) { s.CoolantT += j / s.Spec.HeatCap }

// FlushCoolant vents hot coolant: an instant temperature drop and a bright IR
// flare. It reports false if no flushes remain.
func (s *Ship) FlushCoolant() bool {
	if s.Flushes <= 0 {
		return false
	}
	s.Flushes--
	s.CoolantT = math.Max(400, s.CoolantT-s.Spec.FlushDrop)
	s.IRTransient += s.Spec.FlushFlare
	return true
}

// Repair restores up to amount of a subsystem's integrity.
func (s *Ship) Repair(sys Subsystem, amount float64) {
	s.Integrity[sys] = math.Min(1, s.Integrity[sys]+amount)
}

// takeDamage removes hull points and degrades a random subsystem (deployed
// radiators are twice as likely to be hit). It returns the subsystem hit and
// the integrity lost.
func (s *Ship) takeDamage(rng *rand.Rand, hull float64) (Subsystem, float64) {
	s.Hull = math.Max(0, s.Hull-hull)
	weights := [NumSubsystems]float64{}
	total := 0.0
	for i := range weights {
		weights[i] = 1
		if Subsystem(i) == SysRadiators && s.RadiatorsDeployed {
			weights[i] = 2
		}
		total += weights[i]
	}
	pick, sys := rng.Float64()*total, Subsystem(0)
	for i, w := range weights {
		if pick < w {
			sys = Subsystem(i)
			break
		}
		pick -= w
	}
	loss := math.Min(s.Integrity[sys], 0.15+0.25*rng.Float64())
	s.Integrity[sys] -= loss
	return sys, loss
}
