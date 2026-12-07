package shell

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// maxWait caps a single wait so a typo can't skip the whole mission.
const maxWait = 30

func registerGlobals(s *Shell) {
	s.Register(&Command{
		Name:    "help",
		Aliases: []string{"?"},
		Usage:   "help [command]",
		Summary: "List commands available at your station, or describe one",
		Run:     cmdHelp,
	})
	s.Register(&Command{
		Name:    "whoami",
		Usage:   "whoami",
		Summary: "Show your role and ship",
		Run: func(c *Context) error {
			g := c.Game
			c.Print("%s aboard %s. Mission %s, T+%03d of %03d.", g.Role, g.ShipName, g.Scenario, g.Tick, g.TickLimit)
			return nil
		},
	})
	s.Register(&Command{
		Name:    "wait",
		Aliases: []string{"w"},
		Usage:   fmt.Sprintf("wait [ticks 1-%d]", maxWait),
		Summary: "Advance the mission clock (default 1 tick = 10 s)",
		Run:     cmdWait,
	})
	s.Register(&Command{
		Name:    "history",
		Usage:   "history",
		Summary: "Show commands you have entered",
		Run: func(c *Context) error {
			h := c.Shell.History
			start := max(0, len(h)-20)
			for i := start; i < len(h); i++ {
				c.Print("%4d  %s", i+1, h[i])
			}
			return nil
		},
	})
	s.Register(&Command{
		Name:    "clear",
		Usage:   "clear",
		Summary: "Clear the output pane",
		Run:     func(c *Context) error { c.res.Clear = true; return nil },
	})
	s.Register(&Command{
		Name:    "quit",
		Aliases: []string{"exit"},
		Usage:   "quit",
		Summary: "Leave the game",
		Run:     func(c *Context) error { c.res.Quit = true; return nil },
	})
}

func cmdHelp(c *Context) error {
	if len(c.Args) > 0 {
		cmd, err := c.Shell.Lookup(c.Args[0])
		if err != nil {
			return err
		}
		c.Print("%s: %s", cmd.Usage, cmd.Summary)
		if len(cmd.Aliases) > 0 {
			c.Print("  aliases: %s", strings.Join(cmd.Aliases, ", "))
		}
		if !cmd.Global() {
			c.Print("  station: %s", cmd.Owner)
		}
		if cmd.Help != "" {
			c.Print("%s", cmd.Help)
		}
		return nil
	}
	var global, station []*Command
	for _, cmd := range c.Shell.Commands() {
		switch {
		case cmd.Global():
			global = append(global, cmd)
		case cmd.Allows(c.Game.Role):
			station = append(station, cmd)
		}
	}
	c.Print("Global commands:")
	for _, cmd := range global {
		c.Print("  %-22s %s", cmd.Usage, cmd.Summary)
	}
	if len(station) > 0 {
		c.Print("%s commands:", c.Game.Role)
		for _, cmd := range station {
			c.Print("  %-22s %s", cmd.Usage, cmd.Summary)
		}
	}
	c.Print("Separate commands with ';'. Verbs can be abbreviated (w = wait). Tab completes.")
	return nil
}

func cmdWait(c *Context) error {
	n := 1
	if len(c.Args) > 0 {
		v, err := strconv.Atoi(c.Args[0])
		if err != nil || v < 1 || v > maxWait {
			return fmt.Errorf("wait: ticks must be a whole number from 1 to %d", maxWait)
		}
		n = v
	}
	g := c.Game
	if g.Over() {
		return fmt.Errorf("the mission is over")
	}
	done := g.Advance(n)
	c.Event("T+%03d  %d tick(s) elapse (%d s).", g.Tick, done, done*game.TickSeconds)
	if g.Over() {
		c.Event("T+%03d  Mission clock expired.", g.Tick)
	}
	return nil
}
