package sim

import "math"

// Dt is the length of one tick in seconds. Every update rule in this package
// advances state by exactly one Dt.
const Dt = 10.0

// Physical constants (SI).
const (
	G0              = 9.80665     // standard gravity, m/s^2
	StefanBoltzmann = 5.670374e-8 // W/(m^2 K^4)
	SpaceTemp       = 3.0         // background temperature, K
)

// Coolant temperature thresholds (K). See design §5.1.
const (
	TempWarning     = 1100.0 // reports turn amber
	TempDamage      = 1300.0 // components start to degrade
	TempScram       = 1450.0 // reactor safety interlock (unless overridden)
	TempContainment = 1700.0 // containment failure: ship lost
)

// lagAlpha is the exact per-tick factor of a first-order lag with time
// constant tau: x[k+1] = x[k] + alpha*(target - x[k]).
func lagAlpha(tau float64) float64 { return 1 - math.Exp(-Dt/tau) }
