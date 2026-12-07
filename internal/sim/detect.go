package sim

import "math"

// Sensor model constants (design §5.3). They are calibrated so that:
//   - a cold, coasting ship (radiators stowed, ~600 K) is seen passively at ~150–200 km;
//   - a burning drive is seen at ~3,000 km;
//   - active radar works to ~300 km; jamming pushes that in to ~30 km (burn-through).
const (
	IRGain         = 1e4  // passive IR sensitivity (SNR·m² per W)
	EMGain         = 5e4  // passive EM sensitivity
	RadarK         = 1e22 // active radar: SNR·m⁴
	FCRadarGain    = 4    // fire-control radar is narrow-beam: SNR multiplier
	JamK           = 3e11 // jamming noise at the victim receiver: J·m² (relative to noise floor 1)
	ECCMFactor     = 1.0 / 3
	PassiveAngular = 0.02  // passive measurement sigma ≈ R·k/√SNR
	ActiveAngular  = 0.001 // active measurement sigma ≈ R·k/√SNR
	MinPassiveSig  = 50.0  // m
	MinActiveSig   = 3.0   // m
	TrackAccel     = 2.0   // m/s², assumed unmodelled target acceleration
	TrackDropSigma = 150e3 // m, a track this uncertain is dropped
	FCGate         = 2e3   // m, minimum range gate of the fire-control radar
)

// PassiveSNR is the signal-to-noise ratio of a passive (IR + EM) detection of a
// target with signatures ir and em at range r. eff scales receiver performance
// (integrity × power satisfaction).
func PassiveSNR(ir, em, r, eff float64) float64 {
	r = math.Max(r, 1000)
	return eff * (ir*IRGain + em*EMGain) / (r * r)
}

// ActiveSNR is the radar-equation SNR at range r against jamming noise jam
// (relative to the receiver noise floor).
func ActiveSNR(r, eff, jam float64) float64 {
	r = math.Max(r, 1000)
	return eff * RadarK / (r * r * r * r) / (1 + jam)
}

// JamNoise is the noise a self-screening jammer puts into a radar at range r.
func JamNoise(jammer *Ship, r float64) float64 {
	if !jammer.Jamming || jammer.EMCON {
		return 0
	}
	r = math.Max(r, 1000)
	return JamK * jammer.ewEff() / (r * r)
}

// DetectProb converts SNR to a per-tick detection probability.
func DetectProb(snr float64) float64 { return 1 - math.Exp(-snr/2) }

// PassiveSigma is the per-axis position error of a passive measurement.
func PassiveSigma(r, snr float64) float64 {
	return math.Max(MinPassiveSig, r*PassiveAngular/math.Sqrt(math.Max(snr, 1e-9)))
}

// ActiveSigma is the per-axis position error of a radar measurement.
func ActiveSigma(r, snr float64) float64 {
	return math.Max(MinActiveSig, r*ActiveAngular/math.Sqrt(math.Max(snr, 1e-9)))
}
