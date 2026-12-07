package shell

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ashahide/star-bridge/internal/game"
)

func newTest(role game.Role) *Shell { return New(game.New(role, 1)) }

func TestSplitAndTokenize(t *testing.T) {
	got := SplitCommands(` wait 2 ; ask eng "a;b" ;; help `)
	want := []string{"wait 2", `ask eng "a;b"`, "help"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SplitCommands = %q, want %q", got, want)
	}
	words, err := Tokenize(`ask eng "ticks to critical"  reactor=80`)
	if err != nil || !reflect.DeepEqual(words, []string{"ask", "eng", "ticks to critical", "reactor=80"}) {
		t.Fatalf("Tokenize = %q, %v", words, err)
	}
	if _, err := Tokenize(`say "oops`); err == nil {
		t.Fatal("expected unterminated quote error")
	}
}

func TestLookup(t *testing.T) {
	s := newTest(game.Captain)
	for in, want := range map[string]string{"wait": "wait", "w": "wait", "wa": "wait", "exit": "quit", "HELP": "help", "hi": "history"} {
		c, err := s.Lookup(in)
		if err != nil || c.Name != want {
			t.Errorf("Lookup(%q) = %v, %v; want %s", in, c, err, want)
		}
	}
	if _, err := s.Lookup("h"); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("Lookup(h) should be ambiguous, got %v", err)
	}
	if _, err := s.Lookup("wiat"); err == nil || !strings.Contains(err.Error(), `"wait"`) {
		t.Errorf("Lookup(wiat) should suggest wait, got %v", err)
	}
}

func TestWaitAdvancesClock(t *testing.T) {
	s := newTest(game.Captain)
	s.Exec("wait; wait 3")
	if s.Game.Tick != 4 {
		t.Fatalf("tick = %d, want 4", s.Game.Tick)
	}
	res := s.Exec("wait 0")
	if len(res.Lines) == 0 || res.Lines[0].Kind != Error {
		t.Fatalf("wait 0 should error, got %+v", res.Lines)
	}
	if s.Game.Tick != 4 {
		t.Fatal("a rejected wait must not advance time")
	}
}

func TestErrorsDoNotStopLaterCommands(t *testing.T) {
	s := newTest(game.Captain)
	res := s.Exec("bogus; wait")
	if s.Game.Tick != 1 {
		t.Fatal("wait after a bad command should still run")
	}
	if res.Lines[0].Kind != Error {
		t.Fatalf("first line should be an error: %+v", res.Lines)
	}
}

func TestRoleAuthority(t *testing.T) {
	reactor := &Command{Name: "reactor", Usage: "reactor <pct>", Roles: []game.Role{game.Engineering}, Run: func(c *Context) error {
		c.Print("ok")
		return nil
	}}

	capt := newTest(game.Captain)
	capt.Register(reactor)
	res := capt.Exec("reactor 60")
	if res.Lines[0].Kind != Error || !strings.Contains(res.Lines[0].Text, "@eng reactor") {
		t.Errorf("captain should be told to route via @eng, got %q", res.Lines[0].Text)
	}

	helm := newTest(game.Helm)
	helm.Register(&Command{Name: "reactor", Roles: []game.Role{game.Engineering}, Run: reactor.Run})
	res = helm.Exec("reactor 60")
	if res.Lines[0].Kind != Error || !strings.Contains(res.Lines[0].Text, "not your station") {
		t.Errorf("helm should be refused, got %q", res.Lines[0].Text)
	}

	eng := newTest(game.Engineering)
	eng.Register(&Command{Name: "reactor", Roles: []game.Role{game.Engineering}, Run: reactor.Run})
	if res = eng.Exec("reactor 60"); res.Lines[0].Text != "ok" {
		t.Errorf("engineering should run reactor, got %+v", res.Lines)
	}
	// Completion only offers commands the role may use.
	if _, cands := helm.Complete("re"); len(cands) != 0 {
		t.Errorf("helm completion offered %v", cands)
	}
	if line, _ := eng.Complete("rea"); line != "reactor " {
		t.Errorf("engineering completion = %q", line)
	}
}

func TestQuitAndClear(t *testing.T) {
	s := newTest(game.Sensors)
	if res := s.Exec("clear"); !res.Clear {
		t.Error("clear did not set Clear")
	}
	if res := s.Exec("exit; wait"); !res.Quit || s.Game.Tick != 0 {
		t.Error("quit should stop processing the rest of the line")
	}
}

func TestParseRole(t *testing.T) {
	for in, want := range map[string]game.Role{"captain": game.Captain, "CAPT": game.Captain, "eng": game.Engineering, "ew": game.EW, "tac": game.Tactical, "sens": game.Sensors} {
		if got, err := game.ParseRole(in); err != nil || got != want {
			t.Errorf("ParseRole(%q) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "e", "janitor"} {
		if _, err := game.ParseRole(bad); err == nil {
			t.Errorf("ParseRole(%q) should fail", bad)
		}
	}
}
