package game

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// MaxQueue is the most orders a station (or the captain) can have waiting
// behind its current order (decision D11).
const MaxQueue = 3

// Arg describes one positional argument of an order or command. An arg is
// either an enum (Enum non-empty) or a number in [Min, Max].
type Arg struct {
	Name     string
	Enum     []string
	Min, Max float64
	Unit     string // accepted suffix, shown in hints: "%", "deg", "km"
	Int      bool   // whole numbers only
	Free     bool   // any single word (validated by the order's Check)
	Rest     bool   // the rest of the line, joined with spaces (last arg only)
	Optional bool
	Default  string
}

// Hint is a short usage form, e.g. "<0-100%>" or "<deploy|stow>".
func (a Arg) Hint() string {
	var s string
	if a.Free || a.Rest {
		s = a.Name
		if a.Rest {
			s += "..."
		}
	} else if len(a.Enum) > 0 {
		s = strings.Join(a.Enum, "|")
	} else {
		s = fmt.Sprintf("%s %g-%g%s", a.Name, a.Min, a.Max, a.Unit)
	}
	if a.Optional {
		return "[" + s + "]"
	}
	return "<" + s + ">"
}

// Value is a parsed argument. S is canonical text (the full enum word, or the
// number as typed); N is the numeric value for numeric args.
type Value struct {
	S string
	N float64
}

// ParseArgs parses words against specs. Enum words accept unique prefixes;
// numbers accept their unit suffix ("60%", "50km", "090deg").
func ParseArgs(specs []Arg, words []string) ([]Value, error) {
	if n := len(specs); n > 0 && specs[n-1].Rest && len(words) > n {
		words = append(words[:n-1:n-1], strings.Join(words[n-1:], " "))
	}
	if len(words) > len(specs) {
		return nil, fmt.Errorf("too many arguments: %q", strings.Join(words[len(specs):], " "))
	}
	out := make([]Value, len(specs))
	for i, a := range specs {
		w := a.Default
		if i < len(words) {
			w = words[i]
		} else if !a.Optional {
			return nil, fmt.Errorf("missing %s %s", a.Name, a.Hint())
		}
		if w == "" {
			continue
		}
		v, err := parseArg(a, w)
		if err != nil {
			return nil, err
		}
		out[i] = v
	}
	return out, nil
}

func parseArg(a Arg, w string) (Value, error) {
	lw := strings.ToLower(w)
	if a.Free || a.Rest {
		return Value{S: lw}, nil
	}
	if len(a.Enum) > 0 {
		var match string
		for _, e := range a.Enum {
			if lw == e {
				return Value{S: e}, nil
			}
			if strings.HasPrefix(e, lw) {
				if match != "" {
					return Value{}, fmt.Errorf("%q is ambiguous for %s %s", w, a.Name, a.Hint())
				}
				match = e
			}
		}
		if match == "" {
			return Value{}, fmt.Errorf("bad %s %q, expected %s", a.Name, w, a.Hint())
		}
		return Value{S: match}, nil
	}
	num := strings.TrimSuffix(lw, strings.ToLower(a.Unit))
	num = strings.TrimSuffix(num, "°")
	n, err := strconv.ParseFloat(num, 64)
	if err != nil || math.IsNaN(n) {
		return Value{}, fmt.Errorf("bad %s %q, expected a number %s", a.Name, w, a.Hint())
	}
	if a.Int && n != math.Trunc(n) {
		return Value{}, fmt.Errorf("%s must be a whole number", a.Name)
	}
	if n < a.Min || n > a.Max {
		return Value{}, fmt.Errorf("%s %g out of range %s", a.Name, n, a.Hint())
	}
	return Value{S: w, N: n}, nil
}

// OrderDef defines one thing a station can be ordered to do (design §4).
type OrderDef struct {
	Verb    string
	Role    Role
	Summary string
	Args    []Arg
	// Base is the crew-bound duration in ticks. It is scaled by the alert
	// condition and can be lengthened by fatigue.
	Base int
	// Physical, if set, gives a duration set by physics (e.g. a turn). It is
	// not scaled by alert or fatigue.
	Physical func(g *Game, v []Value) int
	// Check validates preconditions without side effects.
	Check func(g *Game, v []Value) error
	// Start runs when the order begins; Complete when it finishes.
	Start    func(g *Game, o *Order)
	Complete func(g *Game, o *Order)
	// Describe renders the order for acknowledgements and logs.
	Describe func(v []Value) string
	// Captain marks captain-only orders that are not relayed.
	Captain bool
}

// Usage is "verb <arg> [arg]".
func (d *OrderDef) Usage() string {
	parts := []string{d.Verb}
	for _, a := range d.Args {
		parts = append(parts, a.Hint())
	}
	return strings.Join(parts, " ")
}

func (d *OrderDef) describe(v []Value) string {
	if d.Describe != nil {
		return d.Describe(v)
	}
	parts := []string{d.Verb}
	for _, x := range v {
		if x.S != "" {
			parts = append(parts, x.S)
		}
	}
	return strings.Join(parts, " ")
}

// Order is an issued instance of an OrderDef.
type Order struct {
	Def     *OrderDef
	Args    []Value
	Job     int  // job that issued it (Auto orders), 0 if none
	Link    bool // issued because of a standing link
	Station Role // who carries it out
	Issued  int  // tick issued
	Started int  // tick started (-1 while queued)
	Due     int  // tick it completes
	// For captain relay orders: the station order to hand over on completion.
	Relay *Order
	// Text is filled by orders that produce an answer (queries).
	Text []string
	// Auto marks orders an officer issued under doctrine.
	Auto bool
}

func (o *Order) String() string {
	if o.Relay != nil {
		return fmt.Sprintf("@%s %s", strings.ToLower(o.Relay.Station.Short()), o.Relay)
	}
	return o.Def.describe(o.Args)
}

// Remaining is the ticks left on a started order.
func (o *Order) Remaining(now int) int { return max(0, o.Due-now) }

// station holds one position's order state.
type station struct {
	current *Order
	queue   []*Order

	posture string          // doctrine posture name
	blocked string          // what doctrine wants but may not do
	held    map[string]bool // settings fixed by direct order
	cue     string          // last job cue given to a player manning it
	linkCue string          // last standing-link cue given to that player
}

// duration computes an order's length in ticks at the current alert level.
func (g *Game) duration(d *OrderDef, v []Value) int {
	if d.Physical != nil {
		return max(1, d.Physical(g, v))
	}
	n := int(math.Round(float64(d.Base) * g.Alert.durationScale()))
	return max(1, n)
}

// ErrBusy is returned when a station's queue is full.
var ErrBusy = errors.New("queue full")

// Check validates an order for role without issuing it.
func (g *Game) Check(d *OrderDef, v []Value) error {
	if g.Over() {
		return errors.New("the mission is over")
	}
	if d.Check != nil {
		return d.Check(g, v)
	}
	return nil
}

// Preview describes what an order would cost and whether it would be
// accepted now (the '?' suffix, design §7.3).
func (g *Game) Preview(d *OrderDef, v []Value, relayed bool) []string {
	n := g.duration(d, v)
	cost := fmtTicks(n)
	if relayed {
		cost = "1 tick (captain relays) + " + cost + " at " + d.Role.Short()
	}
	lines := []string{fmt.Sprintf("%s: %s", d.describe(v), cost)}
	if d.Physical == nil && g.Alert != Yellow {
		lines = append(lines, fmt.Sprintf("  duration adjusted for alert %s", g.Alert))
	}
	st := g.stations[d.Role]
	if st.current != nil {
		lines = append(lines, fmt.Sprintf("  %s is busy: %s (%s left), %d queued", d.Role.Short(), st.current, fmtTicks(st.current.Remaining(g.Tick)), len(st.queue)))
	}
	if err := g.Check(d, v); err != nil {
		lines = append(lines, "  would be refused now: "+err.Error())
	} else {
		lines = append(lines, "  checks pass")
	}
	return lines
}

// Issue gives an order to its station: it starts now if the station is idle,
// otherwise it is queued. The returned text is the station's acknowledgement.
func (g *Game) Issue(d *OrderDef, v []Value) (string, error) {
	if err := g.Check(d, v); err != nil {
		return "", err
	}
	return g.enqueue(&Order{Def: d, Args: v, Station: d.Role, Issued: g.Tick, Started: -1})
}

// Relay is the captain ordering a station: the captain spends a tick passing
// the order, then the station receives it (design §4.1). A player manning a
// station relays REQUESTS the same way: a tick of their station's time.
func (g *Game) Relay(d *OrderDef, v []Value) (string, error) {
	if d.Role == g.Role {
		return "", fmt.Errorf("that is your own station: type it directly (%s)", d.Verb)
	}
	if err := g.Check(d, v); err != nil {
		return "", fmt.Errorf("%s reports: %v", d.Role.Short(), err)
	}
	inner := &Order{Def: d, Args: v, Station: d.Role, Started: -1}
	return g.enqueue(&Order{Def: relayDef, Station: g.Role, Issued: g.Tick, Started: -1, Relay: inner})
}

func (g *Game) enqueue(o *Order) (string, error) {
	st := g.stations[o.Station]
	if c := st.current; c != nil && c.Auto && !o.Auto {
		// A direct order always takes priority over doctrine.
		if cancel, ok := cancelHooks[c.Def.Verb]; ok {
			cancel(g, c)
		}
		st.current = nil
		g.logf(o.Station, Info, "%s sets aside %s.", o.Station.Short(), c)
	}
	if st.current == nil {
		g.start(o)
		return fmt.Sprintf("%s: %s, %s.", o.Station.Short(), o, fmtTicks(o.Due-o.Started)), nil
	}
	if len(st.queue) >= MaxQueue {
		return "", fmt.Errorf("%s: %w (busy with %s, %d waiting)", o.Station.Short(), ErrBusy, st.current, len(st.queue))
	}
	st.queue = append(st.queue, o)
	return fmt.Sprintf("%s: %s queued (position %d, behind %s).", o.Station.Short(), o, len(st.queue), st.current), nil
}

func (g *Game) start(o *Order) {
	st := g.stations[o.Station]
	o.Started = g.Tick
	o.Due = g.Tick + g.duration(o.Def, o.Args)
	if o.Def.Physical == nil && g.Fatigue > 50 && g.World.Rng.Float64() < (g.Fatigue-50)/100 {
		o.Due++
		g.logf(o.Station, Caution, "%s fumbles the order (fatigue): +1 tick", o.Station.Short())
	}
	st.current = o
	if key, ok := settingKey[o.Def.Verb]; ok && !o.Auto && g.Autonomous(o.Station) {
		st.held[key] = true
	}
	if o.Def.Start != nil {
		o.Def.Start(g, o)
	}
}

// processOrders completes due orders and starts queued ones. Called once per
// tick after the world has stepped. It returns the stations that became idle.
func (g *Game) processOrders() []Role {
	var freed []Role
	for r := Role(0); r < NumRoles; r++ {
		st := g.stations[r]
		for st.current != nil && st.current.Due <= g.Tick {
			o := st.current
			st.current = nil
			if o.Def.Complete != nil {
				o.Def.Complete(g, o)
			}
			if len(st.queue) > 0 {
				next := st.queue[0]
				st.queue = st.queue[1:]
				if err := g.Check(next.Def, next.Args); err != nil {
					g.logf(r, Caution, "%s: unable to %s: %v", r.Short(), next, err)
					continue
				}
				g.start(next)
			} else if !o.Auto {
				// Doctrine finishing its own work is not news.
				freed = append(freed, r)
			}
		}
	}
	return freed
}

// Cancel stops a station's current order (and its queue if all is set).
func (g *Game) Cancel(r Role, all bool) string {
	st := g.stations[r]
	if st.current == nil && len(st.queue) == 0 {
		return fmt.Sprintf("%s: nothing to cancel.", r.Short())
	}
	var msg string
	if all {
		st.queue = nil
	}
	if o := st.current; o != nil {
		if cancel, ok := cancelHooks[o.Def.Verb]; ok {
			cancel(g, o)
		}
		st.current = nil
		msg = fmt.Sprintf("%s: %s cancelled.", r.Short(), o)
		if len(st.queue) > 0 {
			next := st.queue[0]
			st.queue = st.queue[1:]
			g.start(next)
			msg += fmt.Sprintf(" Starting %s.", next)
		}
	} else {
		msg = fmt.Sprintf("%s: queue cleared.", r.Short())
	}
	return msg
}

// cancelHooks undo partial effects of interrupted orders.
var cancelHooks = map[string]func(*Game, *Order){
	"heading": func(g *Game, _ *Order) { g.Ship.TargetHeading = g.Ship.Heading },
	"point":   func(g *Game, _ *Order) { g.Ship.TargetHeading = g.Ship.Heading },
}

// StationStatus is a read-only view of one station's orders.
type StationStatus struct {
	Current *Order
	Queue   []*Order
}

// Status returns the order state of role r.
func (g *Game) Status(r Role) StationStatus {
	st := g.stations[r]
	return StationStatus{Current: st.current, Queue: append([]*Order(nil), st.queue...)}
}
