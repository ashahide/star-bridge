package shell

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/manual"
)

// maxWait caps a single wait so a typo can't skip the whole mission.
const maxWait = 30

func registerGlobals(s *Shell) {
	s.Register(&Command{Name: "help", Aliases: []string{"?"}, Usage: "help [command]",
		Summary: "Commands available at your station, or help on one", Run: cmdHelp,
		Complete: func(s *Shell, _ []string, i int) []string {
			if i == 0 {
				return s.candidates(nil)
			}
			return nil
		}})
	s.Register(&Command{View: true, Name: "whoami", Usage: "whoami", Summary: "Your role, ship and order state", Run: cmdWhoami})
	s.Register(&Command{View: true, Name: "status", Usage: "status", Summary: "Your station's summary (captain: the report board)", Run: cmdStatus})
	s.Register(&Command{View: true, Name: "show", Usage: "show <panel>", Summary: "Show one of your station's panels", Run: cmdShow,
		Complete: func(s *Shell, _ []string, i int) []string {
			if i > 0 {
				return nil
			}
			var out []string
			for _, p := range game.PanelsFor(s.Game.Role) {
				out = append(out, p.Name)
			}
			return out
		}})
	s.Register(&Command{View: true, Name: "log", Usage: "log [station] [-n N] [--level=caution|warning|critical]", Summary: "Filter the ship's log", Run: cmdLog})
	s.Register(&Command{Name: "history", Usage: "history", Summary: "Commands you have entered", Run: cmdHistory})
	s.Register(&Command{View: true, Name: "queue", Usage: "queue", Summary: "Your current order and queue (captain: every station)", Run: cmdQueue})
	s.Register(&Command{Name: "cancel", Usage: "cancel [all]", Summary: "Cancel your current order (all: and the queue)", Run: cmdCancel})
	s.Register(&Command{Name: "execute", Aliases: []string{"exec", "x"}, Usage: fmt.Sprintf("execute [-n 1-%d]", maxWait),
		Summary: "Run the clock: until something needs you (max 10 ticks), or exactly N ticks with -n N", Run: cmdExecute})
	s.Register(&Command{Name: "alias", Usage: "alias [name = commands]", Summary: "Define or list command macros", Run: cmdAlias})
	s.Register(&Command{Name: "unalias", Usage: "unalias <name>", Summary: "Remove a macro", Run: cmdUnalias})
	s.Register(&Command{Name: "brief", Usage: "brief", Summary: "Re-read the mission briefing", Run: func(c *Context) error {
		for _, l := range c.Game.Briefing() {
			c.Print("%s", l)
		}
		return nil
	}})
	s.Register(&Command{View: true, Name: "doctrine", Usage: "doctrine [station|ship] [posture]",
		Summary: "Crew postures: who is on what, and the rules each officer follows", Run: cmdDoctrine,
		Complete: func(_ *Shell, words []string, i int) []string {
			if i == 0 {
				return []string{"helm", "tac", "eng", "sens", "ew", "ship"}
			}
			if i == 1 && len(words) > 0 {
				return postureNames(words[0])
			}
			return nil
		}})
	s.Register(&Command{Name: "pane", Usage: "pane [1-4] [command | back [N] | fwd [N] | live | prev | close]",
		Summary: "Pin a view to a pane that updates every tick: pane 2 show map", Run: cmdPane,
		Complete: func(sh *Shell, words []string, i int) []string {
			switch {
			case i == 0:
				return []string{"1", "2", "3", "4", "close"}
			case i == 1:
				out := []string{"close", "back", "fwd", "live", "prev"}
				for _, c := range sh.Commands() {
					if c.View {
						out = append(out, c.Name)
					}
				}
				return out
			case i == 2 && len(words) > 1:
				if c, err := sh.Lookup(words[1]); err == nil && c.Complete != nil {
					return c.Complete(sh, words[2:], 0)
				}
			}
			return nil
		}})
	s.Register(&Command{Name: "manual", Aliases: []string{"man"}, Usage: "manual [chapter]",
		Summary: "Open the manual, or a chapter: manual heat, manual ref-ship (Tab lists them)", Run: cmdManual,
		Complete: func(*Shell, []string, int) []string { return manual.Slugs() }})
	s.Register(&Command{Name: "menu", Usage: "menu", Summary: "Open the menu (also Esc)", Run: func(c *Context) error {
		c.res.Open = "menu"
		return nil
	}})
	s.Register(&Command{View: true, Name: "jobs", Usage: "jobs",
		Summary: "Running objectives: who is on which job, and what they are doing", Run: func(c *Context) error {
			for _, l := range c.Game.JobLines() {
				c.Print("%s", l)
			}
			return nil
		}})
	s.Register(&Command{View: true, Name: "links", Usage: "links",
		Summary: "Standing links between stations (link sens > tac, unlink ...)", Run: func(c *Context) error {
			for _, l := range c.Game.LinkLines() {
				c.Print("%s", l)
			}
			return nil
		}})
	s.Register(&Command{View: true, Name: "xo", Usage: "xo",
		Summary: "The XO's read: phase, situation, and your options (type the number to choose)", Run: func(c *Context) error {
			for _, l := range c.Game.XOLines() {
				c.Print("%s", l)
			}
			return nil
		}})
	s.Register(&Command{View: true, Name: "forecast", Aliases: []string{"fc"}, Usage: "forecast",
		Summary: "What happens at the end of the next tick: our stations (YOU/JOB/AUTO) and the contact, from our sensors", Run: func(c *Context) error {
			c.Print("End of tick T+%03d (from our sensors and orders):", c.Game.Tick+1)
			for _, l := range c.Game.ForecastLines() {
				c.Print("%s", l)
			}
			return nil
		}})
	s.Register(&Command{Name: "textspeed", Usage: "textspeed [slow|normal|fast|instant]",
		Summary: "How fast new text types out in the log (Enter on an empty line shows it all)", Run: cmdTextSpeed,
		Complete: func(*Shell, []string, int) []string { return []string{"slow", "normal", "fast", "instant"} }})
	s.Register(&Command{Name: "chatter", Usage: "chatter [on|off]",
		Summary: "Show officers' routine doctrine actions in the log (off: only what matters)", Run: func(c *Context) error {
			if len(c.Args) > 0 {
				c.Shell.Chatter = strings.EqualFold(c.Args[0], "on")
			}
			c.Print("Crew chatter %s. Routine actions are always in 'log' and 'show crew'.", map[bool]string{true: "on", false: "off"}[c.Shell.Chatter])
			return nil
		}, Complete: func(*Shell, []string, int) []string { return []string{"on", "off"} }})
	s.Register(&Command{Name: "clear", Usage: "clear", Summary: "Clear the output pane", Run: func(c *Context) error { c.res.Clear = true; return nil }})
	s.Register(&Command{Name: "quit", Aliases: []string{"exit"}, Usage: "quit", Summary: "Leave the game", Run: func(c *Context) error { c.res.Quit = true; return nil }})

	s.Register(&Command{Name: "order", Usage: "order <station> <command> [args] (or @station ...)",
		Summary: "Relay an order (captain) or a request (stations) to a station: 1 tick of your time, then theirs",
		Run:     cmdOrder, Complete: completeOrder})
}

func cmdHelp(c *Context) error {
	r := c.Game.Role
	if len(c.Args) > 0 {
		// Objectives and pipelines: "help task", "help attack", "help pipe".
		w := strings.ToLower(c.Args[0])
		if o, err := game.FindObjective(w); err == nil && len(w) >= 3 {
			for _, l := range game.ObjectiveLines(o, true) {
				c.Print("%s", l)
			}
			return nil
		}
		if w == "task" || w == "link" || w == "links" || w == "unlink" || w == "pipe" || w == "pipeline" || w == "jobs" || w == "objective" || w == "objectives" || w == "|" {
			objectiveHelp(c)
			return nil
		}
		// Any mention of a station shows its sheet: "help helm", "help @helm",
		// "help ask helm", "help order helm", "help briefing helm"...
		for _, a := range c.Args {
			if st, ok := stationWord(strings.TrimPrefix(a, "@")); ok {
				stationHelp(c, st)
				return nil
			}
		}
		cmd, err := c.Shell.Lookup(c.Args[0])
		if err != nil {
			// Help on another station's command is still useful.
			others := c.Shell.byName(strings.ToLower(c.Args[0]))
			if len(others) == 0 {
				return err
			}
			for _, o := range others {
				c.Print("%s  (%s)", o.Usage, o.owner())
				c.Print("  %s", o.Summary)
			}
			if r == game.Captain {
				c.Print("  As captain: @%s %s", strings.ToLower(others[0].owner().Short()), others[0].Name)
			}
			return nil
		}
		c.Print("%s", cmd.Usage)
		c.Print("  %s", cmd.Summary)
		if len(cmd.Aliases) > 0 {
			c.Print("  aliases: %s", strings.Join(cmd.Aliases, ", "))
		}
		if d := cmd.Order; d != nil {
			if d.Physical != nil {
				c.Print("  takes: depends on the maneuver")
			} else {
				c.Print("  takes: %d tick(s) at alert YELLOW", d.Base)
			}
		}
		switch cmd.Name {
		case "ask":
			c.Print("Topics by station:")
			for st := game.Helm; st < game.NumRoles; st++ {
				for _, t := range game.TopicsFor(st) {
					printEntry(c, fmt.Sprintf("ask %s %s", strings.ToLower(st.Short()), t.Name), "", t.Summary)
				}
			}
		case "order", "briefing", "crosscheck":
		default:
			return nil
		}
		c.Print("For everything one station can do: help helm | tac | eng | sens | ew")
		return nil
	}
	var global, station []*Command
	for _, cmd := range c.Shell.Commands() {
		switch {
		case cmd.Global():
			global = append(global, cmd)
		case cmd.Allows(r):
			station = append(station, cmd)
		}
	}
	c.Print("Global commands (free unless noted):")
	for _, cmd := range global {
		printEntry(c, cmd.Usage, "", cmd.Summary)
	}
	c.Print("%s commands (each takes time):", r)
	for _, cmd := range station {
		printEntry(c, cmd.Usage, "", cmd.Summary)
	}
	c.Print("Stations (what each can do, what you can ask, their panels):")
	for st := game.Helm; st < game.NumRoles; st++ {
		c.Print("  help %-5s %s", strings.ToLower(st.Short()), st)
	}
	if r == game.Captain {
		c.Print("Relay station orders with @station: @eng reactor 60, @helm heading 090.")
		c.Print("Ask questions with ask <station> <topic>; 'ask eng' alone lists Engineering's topics.")
	}
	c.Print("Append ? to preview cost without acting (fire 2 ?). Separate commands with ';'. Tab completes.")
	return nil
}

// stationWord recognizes a station name for help: helm, tac, eng, sens, ew,
// or the full names. Only whole words, so "help e" stays a command prefix.
func stationWord(w string) (game.Role, bool) {
	w = strings.ToLower(w)
	for st := game.Helm; st < game.NumRoles; st++ {
		if w == strings.ToLower(st.Short()) || w == strings.ToLower(st.String()) ||
			(st == game.Tactical && w == "weapons") || (st == game.Helm && w == "nav") {
			return st, true
		}
	}
	return 0, false
}

func cmdDoctrine(c *Context) error {
	g := c.Game
	if len(c.Args) == 0 {
		c.Print("Crew postures (doctrine runs whenever an officer is idle):")
		for r := game.Helm; r < game.NumRoles; r++ {
			cur := g.PostureOf(r)
			var names []string
			for _, p := range game.PosturesFor(r) {
				n := p.Name
				if n == cur {
					n = "[" + strings.ToUpper(n) + "]"
				}
				names = append(names, n)
			}
			line := strings.Join(names, "  ")
			if cur == "" {
				line = "manned by you"
			}
			c.Print("  %-5s %s", strings.ToLower(r.Short()), line)
			if b := g.Blocked(r); b != "" {
				c.Print("        blocked: %s", b)
			}
		}
		var ship []string
		for _, p := range game.ShipPostures() {
			ship = append(ship, p.Name)
		}
		c.Print("  ship  %s", strings.Join(ship, "  "))
		c.Print("'doctrine eng' shows Engineering's rules; 'doctrine eng cold' a posture's rules; 'doctrine ship'.")
		if g.Role == game.Captain {
			c.Print("Change with: posture <station> <name> (1 tick), posture ship <name> (2 ticks).")
		}
		return nil
	}
	if strings.ToLower(c.Args[0]) == "ship" {
		for _, p := range game.ShipPostures() {
			var set []string
			for r := game.Helm; r < game.NumRoles; r++ {
				set = append(set, strings.ToLower(r.Short())+"="+p.Set[r])
			}
			c.Print("%-11s %s", p.Name, p.Summary)
			c.Print("            %s", strings.Join(set, " "))
		}
		return nil
	}
	r, err := game.ParseStation(c.Args[0])
	if err != nil {
		return err
	}
	if len(c.Args) == 1 {
		for _, l := range g.DoctrineLines(r) {
			c.Print("%s", l)
		}
		c.Print("Other postures:")
		for _, p := range game.PosturesFor(r) {
			if p.Name != g.PostureOf(r) {
				c.Print("  %-15s %s", p.Name, p.Summary)
			}
		}
		return nil
	}
	p, err := game.FindPosture(r, strings.ToLower(c.Args[1]))
	if err != nil {
		return err
	}
	for _, l := range game.PostureLines(r, p) {
		c.Print("%s", l)
	}
	return nil
}

func cmdManual(c *Context) error {
	if len(c.Args) == 0 {
		c.res.Open = "manual"
		return nil
	}
	ch, ok := manual.Find(c.Args[0])
	if !ok {
		return fmt.Errorf("manual chapters: %s", strings.Join(manual.Slugs(), ", "))
	}
	c.res.Open = "manual:" + ch.Slug
	return nil
}

// stationHelp lists everything a station can do: orders (with cost), the
// questions it answers and its console panels.
func stationHelp(c *Context, st game.Role) {
	for _, l := range game.StationSheet(st, c.Game.Role) {
		c.Print("%s", l)
	}
}

func listOrders(c *Context, st game.Role) {
	for _, l := range game.OrderLines(st) {
		c.Print("%s", l)
	}
}

func cmdWhoami(c *Context) error {
	g := c.Game
	c.Print("%s aboard %s. Mission %s, T+%03d of %03d. Alert %s, weapons %s.", g.Role, g.ShipName, g.Scenario,
		g.Tick, g.TickLimit, g.Alert, map[bool]string{true: "FREE", false: "HOLD"}[g.WeaponsFree])
	return cmdQueueFor(c, g.Role)
}

func cmdStatus(c *Context) error {
	for _, l := range c.Game.Dashboard(c.Game.Role) {
		c.Print("%s", l)
	}
	return nil
}

func cmdShow(c *Context) error {
	if len(c.Args) != 1 {
		var names []string
		for _, p := range game.PanelsFor(c.Game.Role) {
			names = append(names, p.Name)
		}
		return fmt.Errorf("usage: show <%s>", strings.Join(names, "|"))
	}
	p, err := game.FindPanel(c.Game.Role, strings.ToLower(c.Args[0]))
	if err != nil {
		return err
	}
	if !c.InPane {
		c.Print("── %s ──", strings.ToUpper(p.Name))
	}
	for _, l := range p.Render(c.Game) {
		c.Print("%s", l)
	}
	return nil
}

func cmdLog(c *Context) error {
	if c.InPane && c.Rows > 0 && !slices.Contains(c.Args, "-n") {
		c.Args = append(c.Args, "-n", strconv.Itoa(c.Rows))
	}
	n, minLevel, src := 15, game.Info, game.Role(-1)
	for i := 0; i < len(c.Args); i++ {
		a := strings.ToLower(c.Args[i])
		switch {
		case a == "-n" && i+1 < len(c.Args):
			v, err := strconv.Atoi(c.Args[i+1])
			if err != nil || v < 1 {
				return fmt.Errorf("log: -n needs a positive number")
			}
			n, i = v, i+1
		case strings.HasPrefix(a, "--level="):
			lv := map[string]game.Level{"info": game.Info, "caution": game.Caution, "warning": game.Warning, "warn": game.Warning, "critical": game.Critical}
			l, ok := lv[strings.TrimPrefix(a, "--level=")]
			if !ok {
				return fmt.Errorf("log: level must be info, caution, warning or critical")
			}
			minLevel = l
		default:
			r, err := game.ParseRole(a)
			if err != nil {
				return fmt.Errorf("log: %v", err)
			}
			src = r
		}
	}
	var out []game.LogEntry
	for _, e := range c.Game.Log() {
		if e.Level >= minLevel && (src < 0 || e.Source == src) {
			out = append(out, e)
		}
	}
	if len(out) > n {
		out = out[len(out)-n:]
	}
	if len(out) == 0 {
		c.Print("(no matching log entries)")
	}
	for _, e := range out {
		c.res.Lines = append(c.res.Lines, Line{Kind: Event, Level: e.Level, Text: fmt.Sprintf("T+%03d %s", e.Tick, e.Text)})
	}
	return nil
}

func cmdHistory(c *Context) error {
	h := c.Shell.History
	for i := max(0, len(h)-20); i < len(h); i++ {
		c.Print("%4d  %s", i+1, h[i])
	}
	return nil
}

func cmdQueue(c *Context) error {
	if c.Game.Role == game.Captain {
		for r := game.Role(0); r < game.NumRoles; r++ {
			if err := cmdQueueFor(c, r); err != nil {
				return err
			}
		}
		return nil
	}
	return cmdQueueFor(c, c.Game.Role)
}

func cmdQueueFor(c *Context, r game.Role) error {
	st := c.Game.Status(r)
	if st.Current == nil {
		c.Print("%-5s idle", r.Short())
		return nil
	}
	line := fmt.Sprintf("%-5s %s, %d tick(s) left", r.Short(), st.Current, st.Current.Remaining(c.Game.Tick))
	for i, o := range st.Queue {
		line += fmt.Sprintf("; %d. %s", i+1, o)
	}
	c.Print("%s", line)
	return nil
}

func cmdCancel(c *Context) error {
	all := len(c.Args) > 0 && strings.ToLower(c.Args[0]) == "all"
	if len(c.Args) > 0 && !all {
		return fmt.Errorf("usage: cancel [all]")
	}
	c.Print("%s", c.Game.Cancel(c.Game.Role, all))
	return nil
}

// cmdExecute is the only command that moves time.
//
//	execute            until a station is free, a warning, or 10 ticks
//	execute -n N       exactly N ticks (also: execute N, --steps=N)
func cmdExecute(c *Context) error {
	usage := fmt.Errorf("usage: execute [-n 1-%d]", maxWait)
	steps := 0
	for i := 0; i < len(c.Args); i++ {
		a, v := c.Args[i], ""
		switch {
		case a == "-n" || a == "--steps":
			if i+1 >= len(c.Args) {
				return usage
			}
			i++
			v = c.Args[i]
		case strings.HasPrefix(a, "--steps="):
			v = strings.TrimPrefix(a, "--steps=")
		case strings.HasPrefix(a, "-n") && len(a) > 2:
			v = a[2:]
		default:
			v = a
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxWait {
			return usage
		}
		steps = n
	}
	if c.Game.Over() {
		return fmt.Errorf("the mission is over")
	}
	if steps > 0 {
		done := c.Game.Advance(steps)
		c.Print("── executed %d tick(s) (%d s). T+%03d ──", done, done*game.TickSeconds, c.Game.Tick)
		return nil
	}
	done, why := c.Game.AdvanceUntilEvent(10)
	c.Print("── executed %d tick(s): %s. T+%03d ──", done, why, c.Game.Tick)
	return nil
}

func cmdAlias(c *Context) error {
	if len(c.Args) == 0 {
		if len(c.Shell.Aliases) == 0 {
			c.Print("No aliases. Example: alias quiet = @eng radiators stow; @ew emcon on")
		}
		names := make([]string, 0, len(c.Shell.Aliases))
		for n := range c.Shell.Aliases {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			c.Print("%s = %s", n, c.Shell.Aliases[n])
		}
		return nil
	}
	line := strings.Join(c.Args, " ")
	name, body, ok := strings.Cut(line, "=")
	name, body = strings.ToLower(strings.TrimSpace(name)), strings.TrimSpace(body)
	if !ok || name == "" || body == "" || strings.ContainsAny(name, " @;") {
		return fmt.Errorf("usage: alias name = commands")
	}
	for _, cmd := range c.Shell.cmds {
		for _, n := range cmd.names() {
			if n == name {
				return fmt.Errorf("%q is already a command", name)
			}
		}
	}
	c.Shell.Aliases[name] = body
	c.Print("alias %s = %s", name, body)
	return nil
}

func cmdUnalias(c *Context) error {
	if len(c.Args) != 1 {
		return fmt.Errorf("usage: unalias <name>")
	}
	if _, ok := c.Shell.Aliases[c.Args[0]]; !ok {
		return fmt.Errorf("no alias %q", c.Args[0])
	}
	delete(c.Shell.Aliases, c.Args[0])
	return nil
}

// cmdOrder relays a station command (captain only, design §4.1).
func cmdOrder(c *Context) error {
	if len(c.Args) == 1 {
		if r, err := game.ParseStation(c.Args[0]); err == nil {
			c.Print("%s orders (@%s <order>):", r, strings.ToLower(r.Short()))
			listOrders(c, r)
			return nil
		}
	}
	if len(c.Args) < 2 {
		return fmt.Errorf("usage: order <station> <command> [args], or @station command")
	}
	r, err := game.ParseStation(c.Args[0])
	if err != nil {
		return err
	}
	// "@tac roe free": the captain's authority over a station, filed under it.
	if d := authorityOrder(r, c.Args[1]); d != nil {
		if c.Game.Role != game.Captain {
			return fmt.Errorf("%s is the captain's call: ask the captain", d.Verb)
		}
		return c.Shell.run(append([]string{d.Verb}, c.Args[2:]...), c.res)
	}
	cmd, err := c.Shell.lookupFor(c.Args[1], r)
	if err != nil {
		return fmt.Errorf("%s: %v", r.Short(), err)
	}
	if cmd.Order == nil {
		return fmt.Errorf("%s: '%s' is not an order", r.Short(), cmd.Name)
	}
	args, preview := splitPreview(c.Args[2:])
	v, err := game.ParseArgs(cmd.Order.Args, args)
	if err != nil {
		return fmt.Errorf("%s: %v (usage: %s)", cmd.Name, err, cmd.Usage)
	}
	if preview {
		for _, l := range c.Game.Preview(cmd.Order, v, true) {
			c.Print("%s", l)
		}
		return nil
	}
	ack, err := c.Game.Relay(cmd.Order, v)
	if err != nil {
		return err
	}
	c.Print("%s", ack)
	return nil
}

func completeOrder(s *Shell, words []string, i int) []string {
	switch i {
	case 0:
		return []string{"helm", "tac", "eng", "sens", "ew"}
	case 1:
		r, err := game.ParseStation(words[0])
		if err != nil {
			return nil
		}
		var out []string
		for _, d := range game.OrdersFor(r) {
			out = append(out, d.Verb)
		}
		if s.Game.Role == game.Captain {
			for _, d := range game.AuthorityFor(r) {
				out = append(out, d.Verb)
			}
		}
		return out
	default:
		r, err := game.ParseStation(words[0])
		if err != nil {
			return nil
		}
		if d := authorityOrder(r, words[1]); d != nil {
			if i-2 < len(d.Args) {
				return d.Args[i-2].Enum
			}
			return nil
		}
		cmd, err := s.lookupFor(words[1], r)
		if err != nil || cmd.Complete == nil {
			return nil
		}
		return cmd.Complete(s, words[2:], i-2)
	}
}

// printEntry prints a reference line (see game.Entry).
func printEntry(c *Context, usage, cost, summary string) {
	for _, l := range game.Entry(usage, cost, summary) {
		c.Print("%s", l)
	}
}

// textSpeeds are the text streaming speeds, in characters per second.
var textSpeeds = map[string]int{"slow": 60, "normal": 150, "fast": 500, "instant": 0}

func cmdTextSpeed(c *Context) error {
	name := func(v int) string {
		for k, s := range textSpeeds {
			if s == v {
				return k
			}
		}
		return fmt.Sprintf("%d chars/s", v)
	}
	if len(c.Args) == 0 {
		c.Print("Text speed: %s. Options: slow, normal, fast, instant.", name(c.Shell.TextSpeed))
		return nil
	}
	for k, v := range textSpeeds {
		if strings.HasPrefix(k, strings.ToLower(c.Args[0])) {
			c.Shell.TextSpeed = v
			c.Print("Text speed: %s.", k)
			return nil
		}
	}
	return fmt.Errorf("textspeed: one of slow, normal, fast, instant")
}

func objectiveHelp(c *Context) {
	for _, l := range []string{
		"OBJECTIVES: the captain gives a group of stations a goal, as a pipeline:",
		"  sens | ew find              sens | tac | helm attack",
		"  ew | helm evade             eng | ew | helm | sens | tac hide",
		"The stations drop their postures and work the objective together until",
		"you  break  it (break 2, break attack, break all). Piped stations LINK:",
		"they share data and act on each other's cues. Order matters only for",
		"reading: data flows left to right. 1 tick (2 for 3+ stations).",
		"",
	} {
		c.Print("%s", l)
	}
	for _, o := range game.Objectives() {
		for _, l := range game.ObjectiveLines(o, false) {
			c.Print("%s", l)
		}
	}
	c.Print("")
	c.Print("help <objective> shows each station's rules.  jobs  shows what is running.")
	c.Print("")
	c.Print("STANDING LINKS last until removed and work with or without a job.")
	c.Print("Each station feeds one other and listens to one (1 tick to wire):")
	for _, k := range game.LinkKinds() {
		c.Print("  link %-10s %s", strings.Replace(k.Name(), ">", " > ", 1), k.Summary)
	}
	c.Print("  unlink sens > tac · unlink all · links")
}

// authorityOrder finds a captain's authority order filed under station r
// ("roe" under Tactical), by exact name or prefix.
func authorityOrder(r game.Role, word string) *game.OrderDef {
	word = strings.ToLower(word)
	for _, d := range game.AuthorityFor(r) {
		if d.Verb == word || len(word) >= 2 && strings.HasPrefix(d.Verb, word) {
			return d
		}
	}
	return nil
}
