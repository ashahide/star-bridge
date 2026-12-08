// Package shell implements the bridge command language: parsing, a command
// registry, role-based authority checks, routing, previews, completion and
// aliases (design §7).
//
// The shell never touches the simulation. Global commands read game views;
// station commands are generated from the game's order catalogue, so the
// role you play defines exactly what you can type.
package shell

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// Kind classifies an output line so the UI can style it.
type Kind int

const (
	Info  Kind = iota // command output
	Echo              // the command the player typed
	Error             // a rejected or failed command
	Event             // a ship's log entry (see Level)
)

// Line is one line of shell output.
type Line struct {
	Kind  Kind
	Level game.Level // for Event lines
	Text  string
}

// Result is the outcome of executing a line.
type Result struct {
	Lines []Line
	Clear bool
	Quit  bool
	// Open asks the UI to switch screens: "menu", or "manual" / "manual:<slug>".
	Open string
}

// Context is what a command runs with.
type Context struct {
	Game  *game.Game
	Shell *Shell
	Cmd   *Command
	Args  []string
	// InPane is set when the command is rendering into a pane.
	InPane bool
	Rows   int // pane height, when InPane (0: unknown)
	res    *Result
}

// Print adds an info line.
func (c *Context) Print(format string, a ...any) {
	c.res.Lines = append(c.res.Lines, Line{Kind: Info, Text: fmt.Sprintf(format, a...)})
}

// Command is one verb. Order commands carry their game definition; their Run
// is generic.
type Command struct {
	Name    string
	Aliases []string
	Usage   string
	Summary string
	// Roles that may use it; nil = every role.
	Roles []game.Role
	Order *game.OrderDef
	Run   func(c *Context) error
	// Complete returns candidates for argument i given the words so far.
	Complete func(s *Shell, words []string, i int) []string
	// View marks read-only commands that can run in a pane.
	View bool
}

// Global reports whether every role may use the command.
func (c *Command) Global() bool { return c.Roles == nil }

// Allows reports whether role r may use the command.
func (c *Command) Allows(r game.Role) bool { return c.Global() || slices.Contains(c.Roles, r) }

func (c *Command) owner() game.Role {
	if len(c.Roles) > 0 {
		return c.Roles[0]
	}
	return game.Captain
}

func (c *Command) names() []string { return append([]string{c.Name}, c.Aliases...) }

// Shell holds the registry, history and aliases.
type Shell struct {
	Game    *game.Game
	History []string
	Aliases map[string]string
	// Panes are the pinned views; Panes[i].Cmd == "" means closed.
	Panes [MaxPanes]Pane

	// TextSpeed is how fast new log text types out, in characters per
	// second (0: instantly). The UI reads it; textspeed sets it.
	TextSpeed int

	// Chatter shows officers' routine doctrine actions in the bridge log.
	Chatter bool
	cmds    []*Command
}

// New creates a shell for g with global and station commands registered.
func New(g *game.Game) *Shell {
	s := &Shell{Game: g, Aliases: map[string]string{}, TextSpeed: textSpeeds["normal"]}
	g.OnTick = s.snapshotPanes
	registerGlobals(s)
	for _, d := range game.OrderDefs() {
		s.Register(orderCommand(d))
	}
	return s
}

// Register adds a command. A name may be shared only by commands for
// different roles (e.g. Sensors' and EW's "analyze"); anything else panics.
func (s *Shell) Register(c *Command) {
	for _, n := range c.names() {
		for _, o := range s.cmds {
			if !slices.Contains(o.names(), n) {
				continue
			}
			if o.Global() || c.Global() || slices.ContainsFunc(c.Roles, o.Allows) {
				panic("shell: duplicate command name " + n)
			}
		}
	}
	s.cmds = append(s.cmds, c)
}

// Commands returns commands sorted by name.
func (s *Shell) Commands() []*Command {
	out := slices.Clone(s.cmds)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// lookupFor resolves a verb for role r: exact name or alias first, then a
// unique prefix among the commands r may use.
func (s *Shell) lookupFor(word string, r game.Role) (*Command, error) {
	word = strings.ToLower(word)
	var prefix []*Command
	for _, c := range s.Commands() {
		if !c.Allows(r) {
			continue
		}
		if slices.Contains(c.names(), word) {
			return c, nil
		}
		for _, n := range c.names() {
			if strings.HasPrefix(n, word) {
				prefix = append(prefix, c)
				break
			}
		}
	}
	switch len(prefix) {
	case 1:
		return prefix[0], nil
	case 0:
		return nil, s.notFound(word, r)
	}
	names := make([]string, len(prefix))
	for i, c := range prefix {
		names[i] = c.Name
	}
	return nil, fmt.Errorf("%q is ambiguous: %s", word, strings.Join(names, ", "))
}

// byName returns every command (any role) with exactly this name or alias.
func (s *Shell) byName(word string) []*Command {
	var out []*Command
	for _, c := range s.Commands() {
		if slices.Contains(c.names(), word) {
			out = append(out, c)
		}
	}
	return out
}

// Lookup resolves a verb for the player's role.
func (s *Shell) Lookup(word string) (*Command, error) { return s.lookupFor(word, s.Game.Role) }

// notFound explains why word is not available to r (design §7.6): it belongs
// to another station, or it does not exist (with a suggestion).
// renamed maps retired command names to their replacements.
var renamed = map[string]string{
	"wait": "execute -n N", "w": "execute -n N", "next": "execute", "n": "execute",
}

func (s *Shell) notFound(word string, r game.Role) error {
	if to, ok := renamed[word]; ok {
		return fmt.Errorf("'%s' is now '%s' (x for short): execute runs until something happens, execute -n N runs N ticks", word, to)
	}
	var owners []*Command
	for _, c := range s.cmds {
		if slices.Contains(c.names(), word) {
			owners = append(owners, c)
		}
	}
	if len(owners) > 0 {
		var who []string
		for _, c := range owners {
			who = append(who, c.owner().String())
		}
		if r == game.Captain {
			at := strings.ToLower(owners[0].owner().Short())
			return fmt.Errorf("'%s' is %s command. As captain: @%s %s <args>", word, article(strings.Join(who, " or ")), at, word)
		}
		return fmt.Errorf("not your station: %s owns '%s'", strings.Join(who, " and "), word)
	}
	best, bestD := "", 3
	for _, c := range s.cmds {
		if !c.Allows(r) {
			continue
		}
		for _, n := range c.names() {
			if d := levenshtein(word, n); d < bestD {
				best, bestD = n, d
			}
		}
	}
	if best != "" {
		return fmt.Errorf("unknown command %q. Did you mean %q?", word, best)
	}
	return fmt.Errorf("unknown command %q. Type 'help' for a list", word)
}

// maxAliasDepth stops alias loops.
const maxAliasDepth = 4

// Exec runs a full input line. Later commands still run if one fails, as each
// instruction on a real bridge is acknowledged separately.
func (s *Shell) Exec(line string) Result {
	var res Result
	line = strings.TrimSpace(line)
	if line == "" {
		return res
	}
	s.History = append(s.History, line)
	s.execLine(line, &res, 0)
	for _, e := range s.Game.DrainLog() {
		if e.Routine && !s.Chatter {
			continue
		}
		res.Lines = append(res.Lines, Line{Kind: Event, Level: e.Level, Text: fmt.Sprintf("T+%03d %s", e.Tick, e.Text)})
	}
	return res
}

func (s *Shell) execLine(line string, res *Result, depth int) {
	segs := SplitCommands(line)
	// "alias dark = @eng radiators stow; @ew emcon on" defines one alias
	// with both commands, not an alias and a command.
	if f := strings.Fields(line); len(f) > 2 && strings.EqualFold(f[0], "alias") && strings.Contains(line, "=") {
		segs = []string{line}
	}
	for _, seg := range segs {
		if res.Quit {
			return
		}
		words, err := Tokenize(seg)
		if err == nil && len(words) > 0 {
			if exp, ok := s.Aliases[strings.ToLower(words[0])]; ok {
				if depth >= maxAliasDepth {
					err = fmt.Errorf("alias %q nests too deeply", words[0])
				} else {
					s.execLine(exp+" "+strings.Join(words[1:], " "), res, depth+1)
					continue
				}
			}
		}
		if err == nil {
			err = s.run(words, res)
		}
		if err != nil {
			res.Lines = append(res.Lines, Line{Kind: Error, Text: err.Error()})
		}
	}
}

// pipelineWords rewrites a pipeline, "sens | tac | helm attack [?]", as the
// captain's task order.
func pipelineWords(words []string) ([]string, error) {
	usage := errors.New("usage: station | station ... objective   e.g. sens | ew find, sens | tac | helm attack")
	parts := strings.Split(strings.Join(words, " "), "|")
	var stations []string
	for _, p := range parts[:len(parts)-1] {
		f := strings.Fields(p)
		if len(f) != 1 {
			return nil, usage
		}
		stations = append(stations, f[0])
	}
	last := strings.Fields(parts[len(parts)-1])
	if len(last) < 2 {
		return nil, usage
	}
	stations = append(stations, last[0])
	out := []string{"task", last[1], strings.Join(stations, "|")}
	return append(out, last[2:]...), nil
}

func (s *Shell) run(words []string, res *Result) error {
	if len(words) == 0 {
		return nil
	}
	// "2" picks the XO's option 2.
	if len(words) == 1 && len(words[0]) == 1 && words[0][0] >= '1' && words[0][0] <= '9' {
		if s.Game.Role != game.Captain {
			return fmt.Errorf("the XO's options are the captain's; type a command")
		}
		cmds, err := s.Game.ChooseOption(int(words[0][0] - '0'))
		if err != nil {
			return err
		}
		res.Lines = append(res.Lines, Line{Kind: Echo, Text: "  ⟫ " + cmds})
		s.execLine(cmds, res, 1)
		return nil
	}
	// "sens | tac | helm attack" is "task attack sens|tac|helm".
	if strings.Contains(strings.Join(words, " "), "|") {
		var err error
		if words, err = pipelineWords(words); err != nil {
			return err
		}
	}
	// "link sens > tac" is one argument, "sens>tac".
	if (words[0] == "link" || words[0] == "unlink") && len(words) >= 2 {
		words = []string{words[0], game.CanonLink(strings.Join(words[1:], ""))}
	}
	// "@eng reactor 60" is "order eng reactor 60".
	if st, ok := strings.CutPrefix(words[0], "@"); ok {
		if st == "" {
			return fmt.Errorf("usage: @station command ...  (stations: helm, tac, eng, sens, ew)")
		}
		words = append([]string{"order", st}, words[1:]...)
	}
	c, err := s.Lookup(words[0])
	if err != nil {
		return err
	}
	return c.Run(&Context{Game: s.Game, Shell: s, Cmd: c, Args: words[1:], res: res})
}

// --- Order commands -------------------------------------------------------

func orderCommand(d *game.OrderDef) *Command {
	return &Command{
		Name: d.Verb, Usage: d.Usage(), Summary: d.Summary,
		Roles: []game.Role{d.Role}, Order: d,
		Run: func(c *Context) error {
			if d.Verb == "ask" && len(c.Args) == 1 {
				if r, err := game.ParseStation(c.Args[0]); err == nil {
					c.Print("%s can answer (ask %s <topic> [key=value]):", r, strings.ToLower(r.Short()))
					for _, t := range game.TopicsFor(r) {
						c.Print("  %-20s %s", t.Name, t.Summary)
					}
					return nil
				}
			}
			args, preview := splitPreview(c.Args)
			v, err := game.ParseArgs(d.Args, args)
			if err != nil {
				return fmt.Errorf("%s: %v (usage: %s)", d.Verb, err, d.Usage())
			}
			if preview {
				for _, l := range c.Game.Preview(d, v, false) {
					c.Print("%s", l)
				}
				return nil
			}
			ack, err := c.Game.Issue(d, v)
			if err != nil {
				return fmt.Errorf("%s: %v", d.Role.Short(), err)
			}
			c.Print("%s", ack)
			return nil
		},
		Complete: func(s *Shell, words []string, i int) []string { return argCandidates(s, d, words, i) },
	}
}

// splitPreview removes a trailing "?" (or "x?") and reports whether it was there.
func splitPreview(args []string) ([]string, bool) {
	if n := len(args); n > 0 {
		last := args[n-1]
		if last == "?" {
			return args[:n-1], true
		}
		if strings.HasSuffix(last, "?") {
			return append(args[:n-1:n-1], strings.TrimSuffix(last, "?")), true
		}
	}
	return args, false
}

// argCandidates completes argument i of an order.
func argCandidates(s *Shell, d *game.OrderDef, words []string, i int) []string {
	if i >= len(d.Args) {
		return nil
	}
	a := d.Args[i]
	if d.Verb == "ask" && i == 1 && len(words) > 0 {
		if r, err := game.ParseStation(words[0]); err == nil {
			var out []string
			for _, t := range game.TopicsFor(r) {
				out = append(out, t.Name)
			}
			return out
		}
	}
	if d.Verb == "unlink" && i == 0 {
		out := []string{"all"}
		for _, k := range s.Game.Links() {
			out = append(out, k.Name())
		}
		return out
	}
	if d.Verb == "posture" && i == 1 && len(words) > 0 {
		return postureNames(words[0])
	}
	return a.Enum
}

// postureNames lists the postures for a station word, or ship postures.
func postureNames(target string) []string {
	var out []string
	if strings.ToLower(target) == "ship" {
		for _, p := range game.ShipPostures() {
			out = append(out, p.Name)
		}
		return out
	}
	if r, err := game.ParseStation(target); err == nil {
		for _, p := range game.PosturesFor(r) {
			out = append(out, p.Name)
		}
	}
	return out
}

// --- Completion and hints -------------------------------------------------

// Complete returns the input with the word under the cursor (the last word)
// completed as far as it is unambiguous, plus the candidates.
func (s *Shell) Complete(input string) (string, []string) {
	head, cur := input, ""
	if i := strings.LastIndexAny(input, " ;"); i >= 0 {
		head, cur = input[:i+1], input[i+1:]
	} else {
		head = ""
		cur = input
	}
	seg := head
	if i := strings.LastIndex(seg, ";"); i >= 0 {
		seg = seg[i+1:]
	}
	words := strings.Fields(seg)
	cands := s.candidates(words)
	var match []string
	for _, c := range cands {
		if strings.HasPrefix(c, strings.ToLower(cur)) {
			match = append(match, c)
		}
	}
	if len(match) == 0 {
		return input, nil
	}
	prefix := match[0]
	for _, m := range match[1:] {
		for !strings.HasPrefix(m, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	if len(match) == 1 {
		prefix += " "
	}
	return head + prefix, match
}

// candidates lists completions for the next word after words.
func (s *Shell) candidates(words []string) []string {
	r := s.Game.Role
	if r == game.Captain && inPipeline(words) {
		return pipelineCandidates(words)
	}
	if len(words) == 0 {
		var out []string
		for _, c := range s.Commands() {
			if c.Allows(r) {
				out = append(out, c.Name)
			}
		}
		for a := range s.Aliases {
			out = append(out, a)
		}
		for _, st := range []string{"@helm", "@tac", "@eng", "@sens", "@ew"} {
			if st != "@"+strings.ToLower(r.Short()) {
				out = append(out, st)
			}
		}
		if r == game.Captain {
			out = append(out, pipeStations...)
		}
		sort.Strings(out)
		return out
	}
	if st, ok := strings.CutPrefix(words[0], "@"); ok {
		words = append([]string{"order", st}, words[1:]...)
	}
	c, err := s.Lookup(words[0])
	if err != nil || c.Complete == nil {
		return nil
	}
	return c.Complete(s, words[1:], len(words)-1)
}

// Hint describes the command being typed: usage and, for orders, cost.
func (s *Shell) Hint(input string) string {
	seg := input
	if i := strings.LastIndex(seg, ";"); i >= 0 {
		seg = seg[i+1:]
	}
	words := strings.Fields(seg)
	if len(words) == 0 {
		return ""
	}
	if st, ok := strings.CutPrefix(words[0], "@"); ok {
		r, err := game.ParseStation(st)
		if err != nil || len(words) < 2 {
			return "@station command ...  (relay an order: 1 tick of your time)"
		}
		c, err := s.lookupFor(words[1], r)
		if err != nil || c.Order == nil {
			return ""
		}
		return fmt.Sprintf("@%s %s  · relay 1t + %s at %s", st, c.Usage, orderCost(c.Order), r.Short())
	}
	c, err := s.Lookup(words[0])
	if err != nil {
		return ""
	}
	if c.Order != nil {
		return fmt.Sprintf("%s  · %s", c.Usage, orderCost(c.Order))
	}
	return c.Usage + "  · free"
}

func orderCost(d *game.OrderDef) string {
	if d.Physical != nil {
		return "time depends on the maneuver"
	}
	return fmt.Sprintf("%dt", d.Base)
}

// article prefixes "a" or "an": "an Engineering", "an EW", "a Helm".
func article(w string) string {
	if w != "" && strings.ContainsRune("AEIOUaeiou", rune(w[0])) {
		return "an " + w
	}
	return "a " + w
}
