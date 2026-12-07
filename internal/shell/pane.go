package shell

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxPanes is how many panes the bridge screen can show.
const MaxPanes = 4

// Panes pin a read-only view (show, status, log, queue, doctrine, whoami) to
// a numbered pane. The UI re-renders each pane whenever it draws, so panes
// always reflect the current tick. Viewing is free: panes never cost time.

func cmdPane(c *Context) error {
	sh := c.Shell
	if len(c.Args) == 0 {
		open := false
		for i, p := range sh.Panes {
			if p != "" {
				c.Print("pane %d: %s", i+1, p)
				open = true
			}
		}
		if !open {
			c.Print("No panes open. Try: pane 1 show map, pane 2 status, pane 3 log --level=caution")
		}
		return nil
	}
	if strings.EqualFold(c.Args[0], "close") {
		if len(c.Args) == 2 && strings.EqualFold(c.Args[1], "all") || len(c.Args) == 1 {
			sh.Panes = [MaxPanes]string{}
			c.Print("All panes closed.")
			return nil
		}
		c.Args = []string{c.Args[1], "close"}
	}
	n, err := strconv.Atoi(c.Args[0])
	if err != nil || n < 1 || n > MaxPanes {
		return fmt.Errorf("usage: pane <1-%d> <command>, pane <n> close, pane close all", MaxPanes)
	}
	if len(c.Args) == 1 {
		if sh.Panes[n-1] == "" {
			c.Print("pane %d is closed.", n)
		} else {
			c.Print("pane %d: %s", n, sh.Panes[n-1])
		}
		return nil
	}
	if len(c.Args) == 2 && strings.EqualFold(c.Args[1], "close") {
		sh.Panes[n-1] = ""
		c.Print("pane %d closed.", n)
		return nil
	}
	line := strings.Join(c.Args[1:], " ")
	if err := sh.checkView(line); err != nil {
		return err
	}
	sh.Panes[n-1] = line
	c.Print("pane %d: %s", n, line)
	return nil
}

// checkView verifies a pane command is a read-only view this role can run,
// and that it runs cleanly now.
func (s *Shell) checkView(line string) error {
	words, err := Tokenize(line)
	if err != nil {
		return err
	}
	if exp, ok := s.Aliases[strings.ToLower(words[0])]; ok {
		return fmt.Errorf("panes run one view command, not aliases (%s = %s)", words[0], exp)
	}
	c, err := s.Lookup(words[0])
	if err != nil {
		return err
	}
	if !c.View {
		return fmt.Errorf("'%s' can't go in a pane: panes show views (%s)", c.Name, strings.Join(s.viewNames(), ", "))
	}
	for _, l := range s.RenderView(line, 0, 0) {
		if l.Kind == Error {
			return fmt.Errorf("%s", l.Text)
		}
	}
	return nil
}

func (s *Shell) viewNames() []string {
	var out []string
	for _, c := range s.Commands() {
		if c.View {
			out = append(out, c.Name)
		}
	}
	return out
}

// RenderView runs a read-only view command for a pane of the given inner
// size (0: default sizes). It records no history and leaves the ship's log
// untouched.
func (s *Shell) RenderView(line string, cols, rows int) []Line {
	var res Result
	words, err := Tokenize(line)
	if err == nil && len(words) > 0 {
		var c *Command
		if c, err = s.Lookup(words[0]); err == nil {
			if !c.View {
				err = fmt.Errorf("'%s' is not a view", c.Name)
			} else {
				s.Game.SetViewSize(cols, rows)
				err = c.Run(&Context{Game: s.Game, Shell: s, Cmd: c, Args: words[1:], InPane: true, Rows: rows, res: &res})
				s.Game.SetViewSize(0, 0)
			}
		}
	}
	if err != nil {
		res.Lines = append(res.Lines, Line{Kind: Error, Text: err.Error()})
	}
	return res.Lines
}

// OpenPanes lists the indexes (0-based) of open panes.
func (s *Shell) OpenPanes() []int {
	var out []int
	for i, p := range s.Panes {
		if p != "" {
			out = append(out, i)
		}
	}
	return out
}
