package game

import (
	"fmt"
	"math"
	"strings"

	"github.com/ashahide/star-bridge/internal/sim"
)

// Formatting helpers shared by reports, panels and answers. All take SI.

func fmtDist(m float64) string {
	switch {
	case math.IsInf(m, 0):
		return "∞"
	case math.Abs(m) >= 10e3:
		return fmt.Sprintf("%.0f km", m/1e3)
	case math.Abs(m) >= 1e3:
		return fmt.Sprintf("%.1f km", m/1e3)
	default:
		return fmt.Sprintf("%.0f m", m)
	}
}

func fmtSpeed(v float64) string {
	if math.Abs(v) >= 1000 {
		return fmt.Sprintf("%.2f km/s", v/1e3)
	}
	return fmt.Sprintf("%.0f m/s", v)
}

func fmtPower(w float64) string {
	if math.Abs(w) >= 1e9 {
		return fmt.Sprintf("%.2f GW", w/1e9)
	}
	return fmt.Sprintf("%.0f MW", w/1e6)
}

func fmtEnergy(j float64) string { return fmt.Sprintf("%.2f GJ", j/1e9) }

func fmtBearing(theta float64) string {
	return fmt.Sprintf("%03.0f", math.Mod(math.Round(sim.CompassDeg(theta)), 360))
}

func fmtPct(f float64) string { return fmt.Sprintf("%.0f%%", f*100) }

func fmtTicks(n int) string {
	if n == 1 {
		return "1 tick"
	}
	return fmt.Sprintf("%d ticks", n)
}

// bar renders a text gauge of width w for v in [0, max].
func bar(v, max float64, w int) string {
	if max <= 0 {
		return strings.Repeat("░", w)
	}
	n := int(math.Round(sim.Clamp(v/max, 0, 1) * float64(w)))
	return strings.Repeat("█", n) + strings.Repeat("░", w-n)
}

// signedRate formats a per-tick change like "+18 K/t".
func signedRate(v float64, unit string) string { return fmt.Sprintf("%+.0f %s/t", v, unit) }
