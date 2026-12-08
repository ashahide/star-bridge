package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Standing links (design §4.10). The captain wires stations together with
// `link sens > tac`. A link persists until unlinked and works whatever the
// stations are doing: DATA links change what a station knows (fire control
// fed every tick, sensors fused); CUE links add rules the receiving officer
// follows ahead of their posture (Helm jinks when EW warns).
//
// Each station can feed one other station and listen to one, so links are
// choices: EW can feed Sensors or Helm; Helm listens to EW (jink) or to
// Tactical (hold steady), never both.

// LinkKind is one possible link.
type LinkKind struct {
	From, To Role
	Summary  string
	Rules    []Rule // cue rules for the receiving station (nil: data link)
}

// Name is "sens>tac".
func (k *LinkKind) Name() string {
	return strings.ToLower(k.From.Short()) + ">" + strings.ToLower(k.To.Short())
}

var linkKinds = []*LinkKind{
	{From: Sensors, To: Tactical, Summary: "fire control gets Sensors' track every tick (no hand-offs, never stale)"},
	{From: EW, To: Sensors, Summary: "EW's emitter bearings fused into Sensors' picture: passive sensitivity ×2"},
	{From: EW, To: Helm, Summary: "Helm jinks when EW warns of a threat, and stops when it passes",
		Rules: []Rule{
			{If: "threat !evasive", Do: "evasive on", Why: "EW warns of a threat", Tell: "helm:threat, jink"},
			{If: "!threat evasive", Do: "evasive off", Why: "EW says clear", Tell: "helm:clear"},
		}},
	{From: Tactical, To: Helm, Summary: "Helm cuts the drive and stops jinking when Tactical is about to fire",
		Rules: []Rule{
			{If: "tac-wants tac-ready evasive", Do: "evasive off", Why: "steady for Tactical's shot", Tell: "helm:shot ready, hold steady"},
			{If: "tac-wants tac-ready throttle>0", Do: "throttle 0", Why: "drive off for Tactical's shot", Tell: "helm:shot ready, drive off"},
		}},
	{From: Engineering, To: Tactical, Summary: "weapons first on the power bus; reactor covers their demand",
		Rules: nil},
}

// engTacRules are what the eng>tac link asks of Engineering: the link's
// cues act on the FEEDING station here (Engineering serves Tactical).
var engTacRules = []Rule{
	{If: "!weapons-first", Do: "priority weapons", Why: "Tactical's guns first (link)"},
	{If: "charging deficit>0 coolant<950 reactor-short", Do: "reactor {reactor-needed}", Why: "power for Tactical (link)"},
}

// LinkKinds lists every possible link.
func LinkKinds() []*LinkKind { return linkKinds }

// parseLink reads "sens>tac" (also "sens > tac", "sens-tac").
func parseLink(s string) (*LinkKind, error) {
	s = strings.ToLower(strings.ReplaceAll(s, " ", ""))
	from, to, ok := strings.Cut(s, ">")
	if !ok {
		from, to, ok = strings.Cut(s, "-")
	}
	if !ok {
		return nil, errors.New("write a link as from > to, e.g. link sens > tac")
	}
	f, err1 := ParseStation(from)
	t, err2 := ParseStation(to)
	if err1 != nil || err2 != nil || f == Captain || t == Captain {
		return nil, fmt.Errorf("%q: name two stations (helm, tac, eng, sens, ew)", s)
	}
	for _, k := range linkKinds {
		if k.From == f && k.To == t {
			return k, nil
		}
	}
	var names []string
	for _, k := range linkKinds {
		names = append(names, k.Name())
	}
	return nil, fmt.Errorf("no link from %s to %s (links: %s)", f.Short(), t.Short(), strings.Join(names, ", "))
}

// Links lists the standing links.
func (g *Game) Links() []*LinkKind { return g.links }

func (g *Game) linked(from, to Role) bool {
	return slices.ContainsFunc(g.links, func(k *LinkKind) bool { return k.From == from && k.To == to })
}

// addLink wires a link, replacing any link it clashes with (one feed out
// and one in per station). It returns what was replaced.
func (g *Game) addLink(k *LinkKind) []string {
	var gone []string
	g.links = slices.DeleteFunc(g.links, func(o *LinkKind) bool {
		if o == k {
			return true
		}
		if o.From == k.From || o.To == k.To {
			gone = append(gone, o.Name())
			return true
		}
		return false
	})
	g.links = append(g.links, k)
	g.cancelAuto(k.To)
	return gone
}

// linkRules are the cue rules station r follows because of standing links,
// ahead of its posture (not while it works a job).
func (g *Game) linkRules(r Role) (rules []Rule, names []string) {
	for _, k := range g.links {
		switch {
		case k.To == r && k.Rules != nil:
			rules = append(rules, k.Rules...)
			names = append(names, k.Name())
		case k.From == r && k.From == Engineering && k.To == Tactical:
			rules = append(rules, engTacRules...)
			names = append(names, k.Name())
		}
	}
	return rules, names
}

// standingData applies data links each tick (after the job links).
func (g *Game) standingData() {
	if g.linked(EW, Sensors) {
		g.Ship.SensorFusion = 2
	}
	if g.linked(Sensors, Tactical) {
		g.feedFireControl()
	}
}

// LinkLines describes the standing links for the links view.
func (g *Game) LinkLines() []string {
	if len(g.links) == 0 {
		out := []string{"No standing links. Each station can feed one other and listen to one:"}
		for _, k := range linkKinds {
			out = append(out, fmt.Sprintf("  link %-9s %s", strings.Replace(k.Name(), ">", " > ", 1), k.Summary))
		}
		return out
	}
	var out []string
	for _, k := range g.links {
		out = append(out, fmt.Sprintf("%-9s %s", strings.Replace(k.Name(), ">", " > ", 1), k.Summary))
	}
	return out
}

func linkNames() []string {
	var out []string
	for _, k := range linkKinds {
		out = append(out, k.Name())
	}
	return out
}

// linkOrders registers the captain's link and unlink orders.
func linkOrders() {
	{
		def(&OrderDef{
			Verb: "link", Role: Captain, Captain: true, Base: 1,
			Summary: "Wire a standing link between stations: link sens > tac (one feed out, one in, per station)",
			Args:    []Arg{{Name: "from>to", Enum: linkNames()}},
			Check: func(g *Game, v []Value) error {
				k, err := parseLink(v[0].S)
				if err == nil && g.linked(k.From, k.To) {
					err = fmt.Errorf("%s is already linked", k.Name())
				}
				return err
			},
			Complete: func(g *Game, o *Order) {
				k, err := parseLink(o.Args[0].S)
				if err != nil {
					return
				}
				gone := g.addLink(k)
				msg := fmt.Sprintf("Link %s: %s.", k.Name(), k.Summary)
				if len(gone) > 0 {
					msg += fmt.Sprintf(" Replaces %s.", strings.Join(gone, ", "))
				}
				g.logf(Captain, Info, "%s", msg)
			},
		})
		def(&OrderDef{
			Verb: "unlink", Role: Captain, Captain: true, Base: 1,
			Summary: "Remove a standing link: unlink sens > tac, unlink all",
			Args:    []Arg{{Name: "from>to|all", Free: true}},
			Check: func(g *Game, v []Value) error {
				if strings.EqualFold(v[0].S, "all") {
					if len(g.links) == 0 {
						return errors.New("no standing links")
					}
					return nil
				}
				k, err := parseLink(v[0].S)
				if err == nil && !g.linked(k.From, k.To) {
					err = fmt.Errorf("%s is not linked", k.Name())
				}
				return err
			},
			Complete: func(g *Game, o *Order) {
				if strings.EqualFold(o.Args[0].S, "all") {
					g.links = nil
					g.logf(Captain, Info, "All standing links removed.")
					return
				}
				k, err := parseLink(o.Args[0].S)
				if err != nil {
					return
				}
				g.links = slices.DeleteFunc(g.links, func(x *LinkKind) bool { return x == k })
				g.cancelAuto(k.To)
				g.logf(Captain, Info, "Link %s removed.", k.Name())
			},
		})
	}
}

// cueLinks tells a player manning station r what its standing links ask of
// it, once each time the ask changes.
func (g *Game) cueLinks(r Role) {
	st := g.stations[r]
	cue := ""
	for _, k := range g.links {
		rules, other := k.Rules, k.From
		if k.To != r || rules == nil {
			if k.From == r && k == linkKinds[4] { // eng>tac asks Engineering
				rules, other = engTacRules, k.To
			} else {
				continue
			}
		}
		for _, rule := range rules {
			if !rule.holds(g) {
				continue
			}
			d, v, err := resolve(g, r, rule.Do)
			if err != nil || g.Check(d, v) != nil {
				continue
			}
			say := rule.Why
			if _, msg, ok := strings.Cut(rule.Tell, ":"); ok {
				say = msg
			}
			cue = fmt.Sprintf("%s → you: %s (%s)", other.Short(), say, d.describe(v))
			break
		}
		if cue != "" {
			break
		}
	}
	if cue != "" && cue != st.linkCue {
		g.logf(r, Caution, "%s.", cue)
	}
	st.linkCue = cue
}

// CanonLink turns "sensors > tactical" into "sens>tac" (unchanged if it
// is not a link), so the shell can accept links written with spaces.
func CanonLink(s string) string {
	if k, err := parseLink(s); err == nil {
		return k.Name()
	}
	return s
}

// LinkSummary describes a link by name ("sens>tac"), or "" if none.
func LinkSummary(name string) string {
	if k, err := parseLink(name); err == nil {
		return k.Summary
	}
	return ""
}
