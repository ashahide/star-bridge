package shell

import (
	"slices"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// MenuItem is one entry in the completion menu.
type MenuItem struct {
	Text string // what gets inserted
	Desc string // one-line description
}

// Menu lists what can go in the word being typed, with descriptions, plus
// the text before that word (accepting an item yields head + item + " ").
func (s *Shell) Menu(input string) (head string, items []MenuItem) {
	head, cur := "", input
	if i := strings.LastIndexAny(input, " ;"); i >= 0 {
		head, cur = input[:i+1], input[i+1:]
	}
	seg := head
	if i := strings.LastIndex(seg, ";"); i >= 0 {
		seg = seg[i+1:]
	}
	words := strings.Fields(seg)
	cur = strings.ToLower(cur)
	for _, c := range s.candidates(words) {
		if strings.HasPrefix(strings.ToLower(c), cur) {
			items = append(items, MenuItem{Text: c, Desc: s.describe(words, c)})
		}
	}
	return head, items
}

// describe finds a one-line description of candidate c after words.
func (s *Shell) describe(words []string, c string) string {
	r := s.Game.Role
	if r == game.Captain && (inPipeline(words) || len(words) == 0 && slices.Contains(pipeStations, c)) {
		if c == "|" {
			return "pipe in another station"
		}
		if o, err := game.FindObjective(c); err == nil && o.Name == c {
			return "objective: " + o.Summary
		}
		if role, err := game.ParseStation(c); err == nil {
			if len(words) == 0 {
				return "start a pipeline: " + c + " | ... objective (help task)"
			}
			return "pipe in " + role.String()
		}
		return ""
	}
	if len(words) == 0 {
		if st, ok := strings.CutPrefix(c, "@"); ok {
			if role, err := game.ParseStation(st); err == nil {
				if r != game.Captain {
					return "Request something from " + role.String() + " (1 tick of yours)"
				}
				return "Relay an order to " + role.String()
			}
		}
		if exp, ok := s.Aliases[c]; ok {
			return "alias: " + exp
		}
		if cmd, err := s.Lookup(c); err == nil {
			return cmd.Summary
		}
		return ""
	}
	if w := strings.ToLower(words[0]); len(words) == 1 && (w == "link" || w == "unlink") {
		if c == "all" {
			return "remove every standing link"
		}
		if d := game.LinkSummary(c); d != "" {
			if w == "unlink" {
				return "remove: " + d
			}
			return d
		}
	}
	// Normalize "@eng x" and "order eng x" to (station, rest).
	first := strings.ToLower(words[0])
	station, rest := r, words[1:]
	if st, ok := strings.CutPrefix(first, "@"); ok {
		if role, err := game.ParseStation(st); err == nil {
			station = role
		}
	} else if first == "order" && len(words) > 1 {
		if role, err := game.ParseStation(words[1]); err == nil {
			station, rest = role, words[2:]
		}
	} else {
		rest = append([]string{first}, rest...)
	}
	verb := ""
	if len(rest) > 0 {
		verb = strings.ToLower(rest[0])
	}
	switch {
	case len(rest) == 0:
		for _, d := range game.OrderDefs() {
			if d.Role == station && d.Verb == c {
				return d.Summary
			}
		}
		if d := authorityOrder(station, c); d != nil && d.Verb == c {
			return "captain's authority: " + d.Summary
		}
	case verb == "show" && len(rest) == 1:
		if p, err := game.FindPanel(r, c); err == nil {
			return p.Summary
		}
	case (verb == "help" || verb == "doctrine" || verb == "ask" || verb == "posture" || verb == "briefing") && len(rest) == 1:
		if role, err := game.ParseStation(c); err == nil {
			return role.String()
		}
		if c == "ship" {
			return "Every station at once"
		}
		if cmd, err := s.Lookup(c); err == nil {
			return cmd.Summary
		}
	case verb == "ask" && len(rest) == 2:
		if role, err := game.ParseStation(rest[1]); err == nil {
			for _, t := range game.TopicsFor(role) {
				if t.Name == c {
					return t.Summary
				}
			}
		}
	case (verb == "posture" || verb == "doctrine") && len(rest) == 2:
		if strings.EqualFold(rest[1], "ship") {
			for _, p := range game.ShipPostures() {
				if p.Name == c {
					return p.Summary
				}
			}
		} else if role, err := game.ParseStation(rest[1]); err == nil {
			for _, p := range game.PosturesFor(role) {
				if p.Name == c {
					return p.Summary
				}
			}
		}
	case verb == "pane" && len(rest) == 2:
		switch c {
		case "back":
			return "Step back in this pane's history"
		case "fwd":
			return "Step forward toward the present"
		case "live":
			return "Back to the present"
		case "prev":
			return "Restore the previous command"
		case "close":
			return "Close the pane"
		}
		if cmd, err := s.Lookup(c); err == nil {
			return cmd.Summary
		}
	}
	return ""
}

// pipeStations are the station words that start or continue a pipeline.
var pipeStations = []string{"helm", "tac", "eng", "sens", "ew"}

// inPipeline reports whether the words so far are a pipeline: they contain
// a "|", or are a single bare station name.
func inPipeline(words []string) bool {
	if len(words) == 1 && slices.Contains(pipeStations, strings.ToLower(words[0])) {
		return true
	}
	for _, w := range words {
		if strings.Contains(w, "|") {
			return true
		}
	}
	return false
}

// pipelineCandidates: after a "|" comes a station; after a station, another
// "|" or the objective.
func pipelineCandidates(words []string) []string {
	last := words[len(words)-1]
	if strings.HasSuffix(last, "|") {
		return slices.Clone(pipeStations)
	}
	if slices.Contains(pipeStations, strings.ToLower(last)) {
		out := []string{"|"}
		for _, o := range game.Objectives() {
			out = append(out, o.Name)
		}
		return out
	}
	return nil
}
