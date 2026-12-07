package game

import "fmt"

// stats are tallies for the end-of-mission debrief.
type stats struct {
	SlugsFired, SlugHits       int
	MissilesFired, MissileHits int
	HitsTaken                  int
	MissilesStopped            int // shot down or decoyed
}

// Debrief summarizes the mission once it is over.
func (g *Game) Debrief() []string {
	s, st := g.Ship, g.stats
	fuelUsed := 1 - s.Fuel/s.Spec.FuelMax
	out := []string{
		fmt.Sprintf("DEBRIEF: %s after %s (%s).", map[Outcome]string{Victory: "VICTORY", Defeat: "DEFEAT", Ongoing: "IN PROGRESS"}[g.Outcome], fmtTicks(g.Tick), fmtMinutes(g.Tick)),
		fmt.Sprintf("  Hull %.0f%%, fuel used %s, coolant peak %.0f K.", s.Hull, fmtPct(fuelUsed), g.history.peakCoolant()),
		fmt.Sprintf("  Slugs: %d fired, %d hits. Missiles: %d launched, %d hits.", st.SlugsFired, st.SlugHits, st.MissilesFired, st.MissileHits),
		fmt.Sprintf("  Hits taken: %d. Inbound missiles defeated: %d.", st.HitsTaken, st.MissilesStopped),
	}
	return out
}

func fmtMinutes(ticks int) string {
	sec := ticks * TickSeconds
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}
