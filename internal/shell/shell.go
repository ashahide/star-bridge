// Package shell implements the bridge command language: parsing, a command
// registry, role-based authority checks, completion and history.
//
// The shell never touches the simulation directly. Commands act on the game
// layer, which decides what each role is allowed to know and do. See
// docs/DESIGN.md §7.
package shell

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// Kind classifies an output line so the UI can style it.
type Kind int

const (
	Info  Kind = iota // normal command output
	Echo              // the command the player typed
	Error             // a rejected or failed command
	Event             // something that happened in the world
)

// Line is one line of shell output.
type Line struct {
	Kind Kind
	Text string
}

// Result is the outcome of executing a line.
type Result struct {
	Lines []Line
	Clear bool // clear the output pane
	Quit  bool // leave the game
}

// Context is what a command gets to work with.
type Context struct {
	Game  *game.Game
	Shell *Shell
	Args  []string
	res   *Result
}

// Print adds an info line to the result.
func (c *Context) Print(format string, a ...any) {
	c.res.Lines = append(c.res.Lines, Line{Info, fmt.Sprintf(format, a...)})
}

// Event adds an event line to the result.
func (c *Context) Event(format string, a ...any) {
	c.res.Lines = append(c.res.Lines, Line{Event, fmt.Sprintf(format, a...)})
}

// Command is one verb in the bridge language.
type Command struct {
	Name    string
	Aliases []string
	Usage   string // e.g. "wait [ticks]"
	Summary string // one line
	Help    string // optional longer help
	// Roles that may use the command. Nil means every role (a global command).
	Roles []game.Role
	// Owner is the station named in "not your station" messages. Defaults to
	// the first entry in Roles.
	Owner game.Role
	Run   func(c *Context) error
}

// Global reports whether every role may use the command.
func (c *Command) Global() bool { return c.Roles == nil }

// Allows reports whether role r may use the command.
func (c *Command) Allows(r game.Role) bool { return c.Global() || slices.Contains(c.Roles, r) }

// Shell holds the registry and command history.
type Shell struct {
	Game    *game.Game
	History []string
	cmds    []*Command
}

// New creates a shell for g with the global commands registered.
func New(g *game.Game) *Shell {
	s := &Shell{Game: g}
	registerGlobals(s)
	return s
}

// Register adds a command. It panics on a duplicate name or alias, which is a
// programming error.
func (s *Shell) Register(c *Command) {
	for _, n := range append([]string{c.Name}, c.Aliases...) {
		if s.exact(n) != nil {
			panic("shell: duplicate command name " + n)
		}
	}
	if c.Roles != nil && c.Owner == 0 {
		c.Owner = c.Roles[0]
	}
	s.cmds = append(s.cmds, c)
}

// Commands returns the registered commands sorted by name.
func (s *Shell) Commands() []*Command {
	out := slices.Clone(s.cmds)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *Shell) exact(word string) *Command {
	for _, c := range s.cmds {
		if c.Name == word || slices.Contains(c.Aliases, word) {
			return c
		}
	}
	return nil
}

// Lookup resolves a verb by exact name or alias, then by unique prefix.
func (s *Shell) Lookup(word string) (*Command, error) {
	word = strings.ToLower(word)
	if c := s.exact(word); c != nil {
		return c, nil
	}
	var matches []*Command
	for _, c := range s.cmds {
		for _, n := range append([]string{c.Name}, c.Aliases...) {
			if strings.HasPrefix(n, word) {
				if !slices.Contains(matches, c) {
					matches = append(matches, c)
				}
				break
			}
		}
	}
	switch len(matches) {
	case 1:
		return matches[0], nil
	case 0:
		return nil, s.unknown(word)
	default:
		names := make([]string, len(matches))
		for i, m := range matches {
			names[i] = m.Name
		}
		sort.Strings(names)
		return nil, fmt.Errorf("%q is ambiguous: %s", word, strings.Join(names, ", "))
	}
}

func (s *Shell) unknown(word string) error {
	best, bestD := "", 3
	for _, c := range s.cmds {
		for _, n := range append([]string{c.Name}, c.Aliases...) {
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

// authorize checks the player's role against the command (design §7.6).
func (s *Shell) authorize(c *Command) error {
	r := s.Game.Role
	if c.Allows(r) {
		return nil
	}
	if r == game.Captain {
		return fmt.Errorf("'%s' is a %s command. As captain: @%s %s ...",
			c.Name, c.Owner, strings.ToLower(c.Owner.Short()), c.Name)
	}
	return fmt.Errorf("not your station: %s owns '%s'", c.Owner, c.Name)
}

// Exec runs a full input line (possibly several ';'-separated commands).
// Later commands still run if an earlier one fails, matching a real
// console where each instruction is acknowledged separately.
func (s *Shell) Exec(line string) Result {
	var res Result
	line = strings.TrimSpace(line)
	if line == "" {
		return res
	}
	s.History = append(s.History, line)
	for _, seg := range SplitCommands(line) {
		if err := s.run(seg, &res); err != nil {
			res.Lines = append(res.Lines, Line{Error, err.Error()})
		}
		if res.Quit {
			break
		}
	}
	return res
}

func (s *Shell) run(seg string, res *Result) error {
	words, err := Tokenize(seg)
	if err != nil || len(words) == 0 {
		return err
	}
	c, err := s.Lookup(words[0])
	if err != nil {
		return err
	}
	if err := s.authorize(c); err != nil {
		return err
	}
	return c.Run(&Context{Game: s.Game, Shell: s, Args: words[1:], res: res})
}

// Complete returns the completion candidates for the verb being typed, and
// the input with the longest common prefix filled in. Only the first word is
// completed for now; argument completion arrives with role commands.
func (s *Shell) Complete(input string) (string, []string) {
	if strings.ContainsAny(input, " ;") {
		return input, nil
	}
	word := strings.ToLower(input)
	var cands []string
	for _, c := range s.Commands() {
		if c.Allows(s.Game.Role) && strings.HasPrefix(c.Name, word) {
			cands = append(cands, c.Name)
		}
	}
	if len(cands) == 0 {
		return input, nil
	}
	prefix := cands[0]
	for _, c := range cands[1:] {
		for !strings.HasPrefix(c, prefix) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	if len(cands) == 1 {
		prefix += " "
	}
	return prefix, cands
}
