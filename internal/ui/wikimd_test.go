package ui

// Converts the manual's plain-text conventions to Markdown for the wiki:
//
//	ALL CAPS LINE            a section heading (a lower-case "(note)" may follow)
//	unindented lines         a paragraph (hard-wrapped in the game; rejoined)
//	"see  manual xo ."       a command set off by two spaces: inline code
//	"only REACT"             a word in caps for emphasis: bold
//	aligned columns          a table; lines indented to a column continue
//	                         the row above
//	anything else indented   a sample (a screen, a formula): a code block

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/shell"
)

// acronyms stay in capitals: in headings put in sentence case, and in
// prose where caps would otherwise read as emphasis.
var acronyms = map[string]bool{
	"XO": true, "EW": true, "FC": true, "PD": true, "IR": true, "EM": true, "AI": true,
	"ECCM": true, "EMCON": true, "ROE": true, "SCRAM": true, "CPA": true, "TCA": true,
	"SNR": true, "HELM": true, "TAC": true, "ENG": true, "SENS": true, "CAPT": true,
	"MSL": true, "UEN": true, "GJ": true, "MW": true, "MJ": true, "K": true, "OK": true, "I": true,
}

// properNouns keep their capital in a heading put in sentence case.
var properNouns = map[string]bool{"UNITED": true, "EARTH": true, "NAVY": true, "HIVE": true, "LATIN": true, "KESSEL": true}

// tags are the forecast's and log's labels: kept as written in prose, but
// not in headings.
var tags = map[string]bool{"YOU": true, "JOB": true, "AUTO": true}

var (
	cmdOnce  sync.Once
	cmdNames map[string]bool
	multiGap = regexp.MustCompile(`\s{2,}`)
)

// isCommandWord reports whether w is something a player types first: a
// command, alias or station name.
func isCommandWord(w string) bool {
	cmdOnce.Do(func() {
		cmdNames = map[string]bool{"x": true}
		for _, c := range shell.New(game.New(game.Captain, 1)).Commands() {
			cmdNames[c.Name] = true
			for _, a := range c.Aliases {
				cmdNames[a] = true
			}
		}
		for _, st := range []string{"sens", "tac", "helm", "eng", "ew"} {
			cmdNames[st] = true
		}
	})
	return cmdNames[strings.TrimPrefix(w, "@")]
}

// looksLikeCommand: text that is typed, not read.
func looksLikeCommand(s string) bool {
	f := strings.Fields(s)
	if len(f) == 0 {
		return false
	}
	return isCommandWord(f[0]) || strings.HasPrefix(f[0], "@") || strings.Contains(s, "⟫")
}

// heading recognises a section heading: capitals, optionally followed by a
// lower-case note in brackets. It returns the heading in sentence case.
func heading(l string) (string, bool) {
	if l == "" || l[0] == ' ' {
		return "", false
	}
	head, note := l, ""
	if i := strings.Index(l, " ("); i > 0 && strings.HasSuffix(l, ")") {
		head, note = l[:i], l[i:]
	}
	if !isHeading(head) || !strings.ContainsFunc(head, unicode.IsLetter) {
		return "", false
	}
	words := strings.Fields(head)
	for i, w := range words {
		core := strings.Trim(w, ".,:;()!?\"'")
		if acronyms[core] || strings.ContainsAny(core, "0123456789") {
			continue
		}
		w = strings.ToLower(w)
		if i == 0 || properNouns[strings.ToUpper(core)] {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			w = string(r)
		}
		words[i] = w
	}
	return strings.Join(words, " ") + note, true
}

var capsRun = regexp.MustCompile(`\b[A-Z][A-Z'-]{2,}(?:\s+[A-Z][A-Z'-]{1,})*\b`)

func emphasis(s string) string {
	return capsRun.ReplaceAllStringFunc(s, func(m string) string {
		for _, w := range strings.Fields(m) {
			if !acronyms[w] && !tags[w] {
				return "**" + strings.ToLower(m) + "**"
			}
		}
		return m
	})
}

// inline converts prose: a command set off by two spaces becomes code
// (it ends at two spaces, or at " ." " ," before a space or the end);
// caps emphasis becomes bold.
func inline(s string) string {
	var b strings.Builder
	for {
		i := strings.Index(s, "  ")
		if i < 0 {
			b.WriteString(emphasis(s))
			break
		}
		b.WriteString(emphasis(s[:i]) + " ")
		rest := strings.TrimLeft(s[i:], " ")
		end, tail, skip := len(rest), "", len(rest)
		if j := strings.Index(rest, "  "); j >= 0 {
			end, skip = j, j
		}
		for _, p := range []string{" .", " ,", " ;", " :", " )"} {
			for k := 0; k < end; {
				j := strings.Index(rest[k:], p)
				if j < 0 || k+j >= end {
					break
				}
				at := k + j
				if after := at + len(p); after == len(rest) || rest[after] == ' ' || p == " )" {
					end, tail, skip = at, p[1:], after
					break
				}
				k = at + 1
			}
		}
		span := strings.TrimSpace(rest[:end])
		if looksLikeCommand(span) {
			b.WriteString("`" + span + "`" + tail)
		} else {
			b.WriteString(emphasis(span) + tail)
		}
		s = strings.TrimLeft(rest[skip:], " ")
		if s == "" {
			break
		}
		if !strings.ContainsAny(s[:1], ".,;:)") {
			b.WriteString(" ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func indentOf(l string) int { return len(l) - len(strings.TrimLeft(l, " ")) }

// boundaries finds the column starts of aligned rows: positions where at
// least half the rows begin a word (at least two of them after a gap of two
// or more spaces) and hardly any run text across.
func boundaries(rows [][]rune) []int {
	width := 0
	for _, r := range rows {
		width = max(width, len(r))
	}
	var out []int
	for p := 2; p < width; p++ {
		starts, strong, crosses, reach := 0, 0, 0, 0
		for _, r := range rows {
			if len(r) <= p {
				continue
			}
			reach++
			switch {
			case r[p] != ' ' && r[p-1] == ' ':
				starts++
				if r[p-2] == ' ' {
					strong++
				}
			case r[p-1] != ' ' && r[p] != ' ':
				crosses++
			}
		}
		if reach > 0 && starts*2 >= reach && crosses*4 <= reach && strong >= min(2, len(rows)) {
			out = append(out, p)
		}
	}
	return out
}

// strongest keeps the k boundaries where the most rows start a word after
// a wide gap, in order.
func strongest(rows [][]rune, bounds []int, k int) []int {
	score := func(p int) int {
		n := 0
		for _, r := range rows {
			if len(r) > p && r[p] != ' ' && r[p-1] == ' ' && r[p-2] == ' ' {
				n++
			}
		}
		return n
	}
	keep := slices.Clone(bounds)
	slices.SortStableFunc(keep, func(a, b int) int { return score(b) - score(a) })
	keep = keep[:k]
	slices.Sort(keep)
	return keep
}

// split cuts a row at the boundaries it does not run text across.
func split(r []rune, bounds []int) []string {
	cells := make([]string, len(bounds)+1)
	from, col := 0, 0
	for i, p := range bounds {
		if p >= len(r) {
			break
		}
		if r[p-1] != ' ' {
			// Right-aligned figures start a little early: snap back to a
			// wide gap just before the column.
			q := p - 1
			for q > from+2 && q > p-3 && !(r[q-1] == ' ' && r[q-2] == ' ' && r[q] != ' ') {
				q--
			}
			if !(q > from+2 && r[q-1] == ' ' && r[q-2] == ' ' && r[q] != ' ') {
				continue // runs across: stays in the current cell
			}
			p = q
		}
		cells[col] = strings.TrimSpace(string(r[from:p]))
		from, col = p, i+1
	}
	cells[col] = strings.TrimSpace(string(r[from:]))
	return cells
}

type mdRow struct {
	cells []string
	more  []string // continuation lines (sample output)
}

func escapePipes(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

func code(s string) string { return "`" + escapePipes(strings.Join(strings.Fields(s), " ")) + "`" }

// trailerLine turns "As captain:  ask helm cpa   @helm throttle 0" into a
// line of commands; ok is false for anything else.
func trailerLine(t string) (string, bool) {
	i := strings.Index(t, ":  ")
	if i <= 0 || i > 15 || !unicode.IsUpper([]rune(t)[0]) {
		return "", false
	}
	var cmds []string
	for _, c := range multiGap.Split(t[i+1:], -1) {
		if c = strings.TrimSpace(c); c != "" {
			if !looksLikeCommand(c) {
				return "", false
			}
			cmds = append(cmds, code(c))
		}
	}
	return t[:i+1] + " " + strings.Join(cmds, " · "), len(cmds) > 0
}

// table renders aligned rows as a Markdown table, or returns "" when the
// block is not tabular. codeFirst makes the first column code (arguments
// listed under a command); glossary keeps it plain.
func table(block []string, examples, codeFirst, glossary bool) string {
	base := indentOf(block[0])
	var lines, trailer []string
	for _, l := range block {
		if t, ok := trailerLine(strings.TrimSpace(l)); ok && indentOf(l) == base {
			trailer = append(trailer, t)
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return ""
	}
	// Positions count from the block's indent. A deeper line with no
	// columns of its own continues the row above.
	rel := func(l string) []rune { return []rune(l)[min(base, indentOf(l)):] }
	isCont := func(l string) bool {
		return indentOf(l) > base+1 && !multiGap.MatchString(strings.TrimSpace(l))
	}
	// Rows for finding columns: only those with columns of their own (not
	// continuations, and not a command given alone or before its output).
	var heads [][]rune
	for _, l := range lines {
		if multiGap.MatchString(strings.TrimSpace(l)) {
			heads = append(heads, rel(l))
		}
	}
	if len(heads) == 0 {
		return ""
	}
	// A first row of labels over rows of figures is a header, centred
	// over its columns rather than aligned with them.
	var header []string
	if len(heads) > 2 && !strings.ContainsAny(string(heads[0]), "0123456789") {
		figures := 0
		for _, h := range heads[1:] {
			if strings.ContainsAny(strings.Fields(string(h))[0], "0123456789") {
				figures++
			}
		}
		if figures*2 >= len(heads)-1 {
			header = multiGap.Split(strings.TrimSpace(string(heads[0])), -1)
			heads, lines = heads[1:], lines[1:]
			// Figures may be right-aligned: measure from the leftmost.
			base = 1 << 30
			for _, l := range lines {
				base = min(base, indentOf(l))
			}
			heads = heads[:0]
			for _, l := range lines {
				heads = append(heads, rel(l))
			}
		}
	}
	bounds := boundaries(heads)
	if header != nil && len(bounds) >= len(header) {
		// Keep the columns most rows agree on.
		bounds = strongest(heads, bounds, len(header)-1)
	}
	if len(bounds) == 0 || len(bounds) > 3 || header != nil && len(header) != len(bounds)+1 {
		return ""
	}
	n := len(bounds) + 1
	var rows []*mdRow
	for _, l := range lines {
		if isCont(l) && len(rows) > 0 {
			last := rows[len(rows)-1]
			col := -1
			for i, p := range bounds {
				if indentOf(l)-base == p {
					col = i + 1
				}
			}
			if col > 0 && len(last.more) == 0 {
				// A long cell wrapped to its column.
				if last.cells[col] != "" {
					last.cells[col] += " "
				}
				last.cells[col] += strings.TrimSpace(l)
				// A first cell that ran across a short column keeps that
				// column's value at its end ("point <…> varies").
				if col == n-1 && n == 3 && last.cells[1] == "" {
					f := strings.Fields(last.cells[0])
					if w := f[len(f)-1]; len(f) > 1 && len([]rune(w)) <= 6 {
						last.cells[0] = strings.TrimSpace(strings.TrimSuffix(last.cells[0], w))
						last.cells[1] = w
					}
				}
				continue
			}
			last.more = append(last.more, strings.TrimSpace(l))
			continue
		}
		t := strings.TrimSpace(l)
		cells := split(rel(l), bounds)
		switch {
		case !multiGap.MatchString(t):
			// A command given alone: one cell, however long.
			cells = make([]string, n)
			cells[0] = t
		case n == 2 && cells[1] == "":
			// A long first cell pushed its description right.
			cells[0], cells[1], _ = strings.Cut(multiGap.ReplaceAllString(t, "\x00"), "\x00")
			cells[1] = strings.ReplaceAll(cells[1], "\x00", "  ")
		}
		rows = append(rows, &mdRow{cells: cells})
	}
	// Formulas and signal maths are samples, not tables.
	for _, r := range rows {
		for i, c := range r.cells {
			if strings.HasPrefix(c, "=") || i == 0 && strings.Contains(c, " = ") && !looksLikeCommand(c) {
				return ""
			}
		}
	}
	cmds := 0
	for _, r := range rows {
		if looksLikeCommand(r.cells[0]) {
			cmds++
		}
	}
	asCode := !glossary && (examples || codeFirst || cmds*2 > len(rows))
	head := make([]string, n)
	switch {
	case header != nil:
		for i, c := range header {
			head[i] = escapePipes(inline(c))
		}
		r := []rune(head[0])
		r[0] = unicode.ToUpper(r[0])
		head[0] = string(r)
	case asCode:
		head[0], head[n-1] = "Command", "What it does"
		if n == 3 {
			head[1] = "Time"
		}
	}
	var b strings.Builder
	b.WriteString("| " + strings.Join(head, " | ") + " |\n|" + strings.Repeat("---|", n) + "\n")
	for _, r := range rows {
		cells := make([]string, n)
		for j, c := range r.cells {
			switch {
			case c == "":
			case j == 0 && asCode:
				cells[j] = code(c)
			case j == 0 && !strings.ContainsAny(c[:1], "0123456789~-+±−"):
				cells[j] = "**" + escapePipes(c) + "**"
			default:
				cells[j] = escapePipes(inline(c))
			}
		}
		if len(r.more) > 0 {
			// Sample output, rejoined where the game wrapped it.
			last := n - 1
			if cells[last] != "" {
				cells[last] += "<br>"
			}
			cells[last] += "→ " + code(strings.Join(r.more, " "))
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	if len(trailer) > 0 {
		b.WriteString("\n" + strings.Join(trailer, "<br>\n") + "\n")
	}
	return b.String()
}

var ruleLine = regexp.MustCompile(`^\s*(\d+)\.\s+(.*)$`)

// numbered renders a block of "1. …" lines (doctrine rules, the order of a
// tick) as a numbered list; a rule's action after "→" becomes code.
func numbered(block []string) string {
	var b strings.Builder
	for _, l := range block {
		m := ruleLine.FindStringSubmatch(l)
		if m == nil {
			return ""
		}
		text := m[2]
		if cond, act, ok := strings.Cut(text, " → "); ok && strings.HasPrefix(cond, "if ") {
			text = cond + " → " + code(act)
		}
		b.WriteString(m[1] + ". " + escapePipes(text) + "\n")
	}
	return b.String()
}

func codeBlock(block []string) string {
	ind := 1 << 30
	for _, l := range block {
		if strings.TrimSpace(l) != "" {
			ind = min(ind, indentOf(l))
		}
	}
	var out []string
	for _, l := range block {
		if len(l) >= ind {
			l = l[ind:]
		}
		out = append(out, l)
	}
	return "```text\n" + strings.Join(out, "\n") + "\n```\n"
}

// toMarkdown converts a manual chapter's lines.
func toMarkdown(lines []string) string {
	var b strings.Builder
	section, lastPara := "", ""
	var para, block []string
	flushPara := func() {
		if len(para) > 0 {
			lastPara = strings.Join(para, " ")
			b.WriteString(inline(lastPara) + "\n\n")
		}
		para = nil
	}
	emit := func(seg []string, glossary bool) {
		examples := strings.HasPrefix(section, "EXAMPLE")
		// Lists of arguments under "…(captain: ask helm <topic>…):".
		codeFirst := strings.HasSuffix(lastPara, ":") && strings.Contains(lastPara, "<")
		if l := numbered(seg); l != "" {
			b.WriteString(l + "\n")
		} else if t := table(seg, examples, codeFirst, glossary); t != "" {
			b.WriteString(t + "\n")
		} else {
			b.WriteString(codeBlock(seg) + "\n")
		}
	}
	flushBlock := func() {
		// Blank lines separate tables.
		var seg []string
		for _, l := range append(block, "") {
			if strings.TrimSpace(l) != "" {
				seg = append(seg, l)
				continue
			}
			if len(seg) > 0 {
				emit(seg, false)
			}
			seg = nil
		}
		block = nil
	}
	gap := regexp.MustCompile(`\S\s{2,}\S`)
	// A run of unindented aligned rows (the glossary) is a table too.
	aligned := func(i int) bool {
		n := 0
		for j := i; j < len(lines) && strings.TrimSpace(lines[j]) != "" && indentOf(lines[j]) == 0; j++ {
			if !gap.MatchString(lines[j]) {
				return false
			}
			n++
		}
		return n >= 3
	}
	for i := 0; i < len(lines); i++ {
		l := lines[i]
		h, isHead := heading(l)
		switch {
		case strings.TrimSpace(l) == "":
			flushPara()
			if len(block) > 0 && i+1 < len(lines) && indentOf(lines[i+1]) > 0 {
				block = append(block, "")
				continue
			}
			flushBlock()
		case isHead:
			flushPara()
			flushBlock()
			section, lastPara = l, ""
			b.WriteString("## " + h + "\n\n")
		case indentOf(l) > 0:
			flushPara()
			block = append(block, l)
		case len(para) == 0 && len(block) == 0 && aligned(i):
			var seg []string
			for ; i < len(lines) && strings.TrimSpace(lines[i]) != "" && indentOf(lines[i]) == 0; i++ {
				seg = append(seg, "  "+lines[i])
			}
			i--
			emit(seg, true)
		default:
			flushBlock()
			para = append(para, strings.TrimSpace(l))
		}
	}
	flushPara()
	flushBlock()
	return b.String()
}

func TestToMarkdown(t *testing.T) {
	md := toMarkdown(strings.Split(`THE FIVE COMMANDS TO LEARN FIRST
  help                 what your role can do
  execute  (or  x )    let time run until something needs you
  manual <chapter>     this manual, e.g.  manual objectives

YOUR XO HELPS
At each turn of the fight the XO stops time
and offers options (see  manual fleets ). See  manual xo .
On their own, your officers only REACT.
  CAPT ⟫ sens | tac | helm attack ?

EQUILIBRIUM (from 650 K)
  reactor   deployed settles at   stowed: damage at / SCRAM at
    25%          ~770 K               ~63 ticks / ~122 ticks
    40%          ~865 K               ~34 ticks /  ~47 ticks
    70%          ~995 K               ~18 ticks /  ~23 ticks
   100%         ~1090 K               ~13 ticks /  ~16 ticks

THE LOOP
  T(next) = T + 10 s × (heat in − heat out) / C        C = 250 MJ/K
  heat in  = reactor electric output / 0.35  +  200 MW × thrust
  heat out = ε σ A T⁴   (ε 0.9, σ Stefan-Boltzmann, A radiator area)

REFERENCE
  heading <deg 0-359.99deg>   varies Turn to a compass heading (time depends on the turn)
  throttle <pct 0-100%>       1t     Set main drive throttle
  point <at|away|beacon|prograde|retrograde|radial-in|radial-out> varies
                                     Point the bow at/away from the contact
  evasive <on|off>            1t     Random jinks: spoils firing solutions

EXAMPLES
  ask eng ticks-to-critical reactor=30
     ENG: At 30% reactor we reach 1300 K in about ...
  briefing tac                      everything Tactical knows, 2 ticks
  crosscheck sens tac
     SENS/TAC: positions differ by 3.1 km (Sensors ±0.4 km, Tactical
     ±2.0 km, age 40 s): consistent.
  alias dark = @eng radiators stow; @ew emcon on; @sens active off
  dark                              one word, three relays
  As captain:  ask helm cpa     @helm throttle 0

RULES
  1. if reactor scrammed and coolant < 1100 K → restart
  2. if radiators stowed → radiators deploy`, "\n"))
	for _, want := range []string{
		"## The five commands to learn first",
		"## Your XO helps",
		"## Equilibrium (from 650 K)",
		"| `execute (or x )` | let time run until something needs you |",
		"| `manual <chapter>` | this manual, e.g. `manual objectives` |",
		"the XO stops time and offers options (see `manual fleets`). See `manual xo`.",
		"only **react**.",
		"```text\nCAPT ⟫ sens | tac | helm attack ?\n```",
		"| Reactor | deployed settles at | stowed: damage at / SCRAM at |",
		"| 40% | ~865 K | ~34 ticks / ~47 ticks |",
		"| 100% | ~1090 K | ~13 ticks / ~16 ticks |",
		"```text\nT(next)",
		"| `point <at\\|away\\|beacon\\|prograde\\|retrograde\\|radial-in\\|radial-out>` | varies | Point the bow at/away from the contact |",
		"| `heading <deg 0-359.99deg>` | varies | Turn to a compass heading (time depends on the turn) |",
		"| `ask eng ticks-to-critical reactor=30` | → `ENG: At 30% reactor we reach 1300 K in about ...` |",
		"As captain: `ask helm cpa` · `@helm throttle 0`",
		"| `crosscheck sens tac` | → `SENS/TAC: positions differ by 3.1 km (Sensors ±0.4 km, Tactical ±2.0 km, age 40 s): consistent.` |",
		"| `alias dark = @eng radiators stow; @ew emcon on; @sens active off` |  |",
		"1. if reactor scrammed and coolant < 1100 K → `restart`",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
}
