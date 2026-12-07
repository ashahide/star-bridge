package game

// historyLen is how many ticks of history are kept for trends and sparklines.
const historyLen = 120

// Snapshot is the per-tick record of own-ship readings stations keep.
type Snapshot struct {
	Tick      int
	CoolantT  float64
	ReactorPe float64
	Fuel      float64
	Hull      float64
	CapE      float64
}

// History is a bounded series of snapshots.
type History struct{ snaps []Snapshot }

func (h *History) record(g *Game) {
	s := g.Ship
	h.snaps = append(h.snaps, Snapshot{
		Tick: g.Tick, CoolantT: s.CoolantT, ReactorPe: s.ReactorPe,
		Fuel: s.Fuel, Hull: s.Hull, CapE: s.CapE,
	})
	if over := len(h.snaps) - historyLen; over > 0 {
		h.snaps = h.snaps[over:]
	}
}

// last returns the most recent snapshot, or nil. During a tick's processing,
// before the new snapshot is recorded, that is the previous tick.
func (h *History) last() *Snapshot {
	if len(h.snaps) < 1 {
		return nil
	}
	return &h.snaps[len(h.snaps)-1]
}

// Series returns the last n values of a field.
func (h *History) Series(n int, f func(Snapshot) float64) []float64 {
	start := max(0, len(h.snaps)-n)
	out := make([]float64, 0, len(h.snaps)-start)
	for _, s := range h.snaps[start:] {
		out = append(out, f(s))
	}
	return out
}

// trend is the average per-tick change of a field over the last n ticks.
func (h *History) trend(n int, f func(Snapshot) float64) float64 {
	s := h.Series(n+1, f)
	if len(s) < 2 {
		return 0
	}
	return (s[len(s)-1] - s[0]) / float64(len(s)-1)
}

// peakCoolant is the highest coolant temperature recorded.
func (h *History) peakCoolant() float64 {
	peak := 0.0
	for _, s := range h.snaps {
		peak = max(peak, s.CoolantT)
	}
	return peak
}
