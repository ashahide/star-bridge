package shell

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxPanes is how many panes the bridge screen can show.
const MaxPanes = 4

// PaneHistory is how many ticks of snapshots each pane keeps.
const PaneHistory = 120

// Panes pin a read-only view (show, status, log, queue, doctrine, whoami) to
// a numbered pane. The UI re-renders a live pane whenever it draws, so it
// always reflects the current tick. At the end of every tick each open pane
// is also snapshotted, so the player can step back through what it showed.
// Viewing is free: panes never cost time.

// Pane is one pinned view.
type Pane struct {
	Cmd  string // the view command ("" = closed)
	Prev string // the command shown before the last change, for "pane N prev"

	frames     []Frame // oldest first
	back       int     // ticks into the past being shown (0 = live)
	cols, rows int     // last size the UI drew it at, for snapshots
}

// Frame is what a pane showed at the end of one tick.
type Frame struct {
	Tick  int
	Cmd   string
	Lines []Line
}

// Open reports whether the pane shows anything.
func (p *Pane) Open() bool { return p.Cmd != "" }

// Back is how many ticks into the past the pane is showing (0 = live).
func (p *Pane) Back() int { return p.back }

func (p *Pane) set(cmd string) {
	if cmd != p.Cmd {
		p.Prev = p.Cmd
	}
	p.Cmd, p.back, p.frames = cmd, 0, nil
}

func (p *Pane) close() {
	if p.Cmd != "" {
		p.Prev = p.Cmd
	}
	p.Cmd, p.back, p.frames = "", 0, nil
}

func cmdPane(c *Context) error {
	sh := c.Shell
	if len(c.Args) == 0 {
		open := false
		for i := range sh.Panes {
			if p := &sh.Panes[i]; p.Open() {
				c.Print("pane %d: %s%s", i+1, p.Cmd, sh.paneState(i))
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
			for i := range sh.Panes {
				sh.Panes[i].close()
			}
			c.Print("All panes closed.")
			return nil
		}
		c.Args = []string{c.Args[1], "close"}
	}
	n, err := strconv.Atoi(c.Args[0])
	if err != nil || n < 1 || n > MaxPanes {
		return fmt.Errorf("usage: pane <1-%d> <command>, pane <n> back|fwd|live|prev|close, pane close all", MaxPanes)
	}
	p := &sh.Panes[n-1]
	if len(c.Args) == 1 {
		if !p.Open() {
			c.Print("pane %d is closed.", n)
		} else {
			c.Print("pane %d: %s%s", n, p.Cmd, sh.paneState(n-1))
		}
		return nil
	}
	sub := strings.ToLower(c.Args[1])
	steps := 1
	if len(c.Args) == 3 && (sub == "back" || sub == "fwd" || sub == "forward") {
		if steps, err = strconv.Atoi(c.Args[2]); err != nil || steps < 1 {
			return fmt.Errorf("usage: pane %d %s [ticks]", n, sub)
		}
	}
	switch {
	case sub == "close" && len(c.Args) == 2:
		p.close()
		c.Print("pane %d closed.", n)
		return nil
	case sub == "prev" && len(c.Args) == 2:
		if p.Prev == "" {
			return fmt.Errorf("pane %d has no previous command", n)
		}
		if err := sh.checkView(p.Prev); err != nil {
			return err
		}
		p.set(p.Prev)
		sh.snapshot(n - 1)
		c.Print("pane %d: %s (previous command)", n, p.Cmd)
		return nil
	case (sub == "back" || sub == "fwd" || sub == "forward" || sub == "live") && len(c.Args) <= 3:
		if !p.Open() {
			return fmt.Errorf("pane %d is closed", n)
		}
		switch sub {
		case "back":
			if len(p.frames) < 2 {
				return fmt.Errorf("pane %d has no history yet: it records one frame per tick", n)
			}
			p.back = min(p.back+steps, len(p.frames)-1)
		case "live":
			p.back = 0
		default:
			p.back = max(0, p.back-steps)
		}
		c.Print("pane %d: %s%s", n, p.Cmd, sh.paneState(n-1))
		return nil
	}
	line := strings.Join(c.Args[1:], " ")
	if err := sh.checkView(line); err != nil {
		return err
	}
	p.set(line)
	sh.snapshot(n - 1)
	c.Print("pane %d: %s", n, line)
	return nil
}

// paneState describes where in its history pane i is.
func (s *Shell) paneState(i int) string {
	p := &s.Panes[i]
	if p.back == 0 {
		return fmt.Sprintf(" (live, %d ticks of history)", max(0, len(p.frames)-1))
	}
	f := p.frames[len(p.frames)-1-p.back]
	return fmt.Sprintf(" (T+%03d, %d ticks ago; pane %d live to return)", f.Tick, p.back, i+1)
}

// PaneView is what the UI draws for pane i at the given inner size: the
// live view, or the snapshot being looked at. tick is -1 when live.
func (s *Shell) PaneView(i, cols, rows int) (lines []Line, title string, tick int) {
	p := &s.Panes[i]
	p.cols, p.rows = cols, rows
	if p.back > 0 && p.back < len(p.frames) {
		f := p.frames[len(p.frames)-1-p.back]
		return f.Lines, f.Cmd, f.Tick
	}
	p.back = 0
	return s.RenderView(p.Cmd, cols, rows), p.Cmd, -1
}

// snapshotPanes records every open pane at the end of a tick.
func (s *Shell) snapshotPanes() {
	for i := range s.Panes {
		if s.Panes[i].Open() {
			s.snapshot(i)
		}
	}
}

func (s *Shell) snapshot(i int) {
	p := &s.Panes[i]
	f := Frame{Tick: s.Game.Tick, Cmd: p.Cmd, Lines: s.RenderView(p.Cmd, p.cols, p.rows)}
	if n := len(p.frames); n > 0 && p.frames[n-1].Tick == f.Tick {
		p.frames[n-1] = f
	} else {
		p.frames = append(p.frames, f)
		if p.back > 0 {
			p.back++ // keep looking at the same moment
		}
	}
	if over := len(p.frames) - PaneHistory; over > 0 {
		p.frames = p.frames[over:]
		p.back = min(p.back, len(p.frames)-1)
	}
}

// checkView verifies a pane command is a read-only view this role can run,
// and that it runs cleanly now.
func (s *Shell) checkView(line string) error {
	words, err := Tokenize(line)
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return fmt.Errorf("pane needs a view command, e.g. show map")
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
	for i := range s.Panes {
		if s.Panes[i].Open() {
			out = append(out, i)
		}
	}
	return out
}
