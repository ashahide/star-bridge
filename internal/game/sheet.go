package game

import (
	"fmt"
	"strings"
)

// Reference sheets: the canonical description of what each station can do,
// generated from the order, topic and panel catalogues. Shared by in-game
// help and the manual so they never drift from the game.

const entryWidth = 34

// Entry formats "usage  cost  summary", wrapping the summary onto its own
// line when the usage is too long to keep the columns aligned.
func Entry(usage, cost, summary string) []string {
	if cost != "" {
		usage = fmt.Sprintf("%-*s %s", entryWidth-7, usage, cost)
	}
	if len([]rune(usage)) > entryWidth {
		return []string{"  " + usage, fmt.Sprintf("  %-*s %s", entryWidth, "", summary)}
	}
	return []string{fmt.Sprintf("  %-*s %s", entryWidth, usage, summary)}
}

// OrderCost is an order's base duration as shown in references.
func OrderCost(d *OrderDef) string {
	if d.Physical != nil {
		return "varies"
	}
	return fmt.Sprintf("%dt", d.Base)
}

// OrderLines lists a station's orders with cost and summary.
func OrderLines(st Role) []string {
	var out []string
	for _, d := range OrdersFor(st) {
		out = append(out, Entry(d.Usage(), OrderCost(d), d.Summary)...)
	}
	return out
}

// Neutral is a viewer value for StationSheet that addresses no one role
// (used by the manual).
const Neutral Role = -1

// StationSheet describes everything station st can do, phrased for the
// viewer's role (Captain, the station itself, another station, or Neutral).
func StationSheet(st, viewer Role) []string {
	at := strings.ToLower(st.Short())
	var out []string
	switch {
	case viewer == Captain:
		out = append(out, fmt.Sprintf("%s (%s) orders. Relay with @%s <order> (1 tick of yours, then theirs):", st, st.Short(), at))
	case viewer == Neutral:
		out = append(out, fmt.Sprintf("%s (%s) orders. Captain relays them with @%s <order>; the station types them directly:", st, st.Short(), at))
	case viewer == st:
		out = append(out, fmt.Sprintf("%s (%s) orders:", st, st.Short()))
	default:
		out = append(out, fmt.Sprintf("%s (%s) orders (not your station):", st, st.Short()))
	}
	out = append(out, OrderLines(st)...)
	if auth := AuthorityFor(st); len(auth) > 0 {
		out = append(out, fmt.Sprintf("Captain's authority over %s (@%s <order> or just <order>, captain only):", st, at))
		for _, d := range auth {
			out = append(out, Entry(d.Usage(), OrderCost(d), d.Summary)...)
		}
	}
	if viewer == Captain || viewer == Neutral {
		out = append(out, fmt.Sprintf("Questions (captain: ask %s <topic> [key=value], 1 tick):", at))
	} else {
		out = append(out, "Questions the captain can ask:")
	}
	for _, t := range TopicsFor(st) {
		out = append(out, Entry(t.Name, "", t.Summary)...)
	}
	switch viewer {
	case Captain:
		out = append(out, "Console panels (only the station sees these; you get reports):")
	case Neutral:
		out = append(out, "Console panels (the station's 'show <panel>'; the captain never sees them):")
	default:
		out = append(out, "Console panels (show <panel>):")
	}
	for _, p := range PanelsFor(st) {
		out = append(out, Entry(p.Name, "", p.Summary)...)
	}
	if viewer == Captain || viewer == Neutral {
		out = append(out, fmt.Sprintf("Postures (captain: posture %s <name>; 'doctrine %s' for the rules):", at, at))
	} else {
		out = append(out, fmt.Sprintf("Postures ('doctrine %s' for the rules):", at))
	}
	for i, p := range PosturesFor(st) {
		name := p.Name
		if i == 0 {
			name += " *"
		}
		out = append(out, Entry(name, "", p.Summary)...)
	}
	return out
}

// authority maps stations to the captain-only orders that govern them, so
// "@tac roe free" works and Tactical's help lists weapons free/hold.
var authority = map[Role][]string{Tactical: {"roe"}, Engineering: {"authorize"}}

// AuthorityFor lists the captain's authority orders over station st.
func AuthorityFor(st Role) []*OrderDef {
	var out []*OrderDef
	for _, verb := range authority[st] {
		for _, d := range OrdersFor(Captain) {
			if d.Verb == verb {
				out = append(out, d)
			}
		}
	}
	return out
}
