package game

// TickSeconds is the simulated time per tick.
const TickSeconds = 10

// Game is the top-level game state. In M0 it is only a mission clock and the
// player's role; the simulation, stations, orders and reports arrive in
// M1–M3 (see docs/DESIGN.md §10).
type Game struct {
	Role      Role
	Seed      uint64
	ShipName  string
	Scenario  string
	Tick      int
	TickLimit int
}

// New creates a game for the given role and seed.
func New(role Role, seed uint64) *Game {
	return &Game{
		Role:      role,
		Seed:      seed,
		ShipName:  "ISV Meridian",
		Scenario:  "PICKET DUTY",
		TickLimit: 90,
	}
}

// Advance moves the clock forward n ticks and returns how many ticks actually
// elapsed (the clock stops at the scenario's limit).
func (g *Game) Advance(n int) int {
	done := 0
	for ; done < n && !g.Over(); done++ {
		g.Tick++
	}
	return done
}

// Over reports whether the mission has ended.
func (g *Game) Over() bool { return g.Tick >= g.TickLimit }
