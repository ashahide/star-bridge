package shell

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ashahide/star-bridge/internal/game"
)

func newTest(role game.Role) *Shell { return New(game.New(role, 1)) }

func text(res Result) string {
	var b strings.Builder
	for _, l := range res.Lines {
		b.WriteString(l.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

func firstError(res Result) string {
	for _, l := range res.Lines {
		if l.Kind == Error {
			return l.Text
		}
	}
	return ""
}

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

func TestLookupIsRoleScoped(t *testing.T) {
	eng := newTest(game.Engineering)
	for in, want := range map[string]string{"execute": "execute", "x": "execute", "exe": "execute", "rea": "reactor", "rad": "radiators", "exit": "quit"} {
		c, err := eng.Lookup(in)
		if err != nil || c.Name != want {
			t.Errorf("ENG Lookup(%q) = %v, %v; want %s", in, c, err, want)
		}
	}
	// "analyze" exists for Sensors and EW: each resolves its own.
	sens, ew := newTest(game.Sensors), newTest(game.EW)
	cs, _ := sens.Lookup("analyze")
	ce, _ := ew.Lookup("analyze")
	if cs == nil || ce == nil || cs.Order.Role != game.Sensors || ce.Order.Role != game.EW {
		t.Fatal("analyze should resolve per role")
	}
	if _, err := eng.Lookup("exectue"); err == nil || !strings.Contains(err.Error(), `"execute"`) {
		t.Errorf("expected did-you-mean, got %v", err)
	}
}

func TestAuthorityMessages(t *testing.T) {
	capt := newTest(game.Captain)
	if e := firstError(capt.Exec("reactor 60")); !strings.Contains(e, "@eng reactor") {
		t.Errorf("captain should be pointed to @eng, got %q", e)
	}
	if e := firstError(capt.Exec("analyze")); !strings.Contains(e, "Sensors or Electronic Warfare") {
		t.Errorf("shared verb should name both owners, got %q", e)
	}
	helm := newTest(game.Helm)
	if e := firstError(helm.Exec("reactor 60")); !strings.Contains(e, "not your station") {
		t.Errorf("helm should be refused, got %q", e)
	}
	// Stations can REQUEST things of other stations (1 tick of their time).
	out := helm.Exec("@eng reactor 60")
	if e := firstError(out); e != "" {
		t.Fatalf("station request: %s", e)
	}
	if cur := helm.Game.Status(game.Helm).Current; cur == nil || cur.Relay == nil {
		t.Fatal("the request should occupy Helm for a tick")
	}
	helm.Exec("x -n 2")
	if helm.Game.Ship.ReactorSet != 0.6 {
		t.Errorf("Engineering should act on Helm's request, reactor %.2f", helm.Game.Ship.ReactorSet)
	}
	if e := firstError(helm.Exec("@helm throttle 10")); !strings.Contains(e, "your own station") {
		t.Errorf("requesting your own station: %q", e)
	}
}

func TestPipelines(t *testing.T) {
	s := newTest(game.Captain)
	if e := firstError(s.Exec("sens | tac | helm attack ?")); e != "" {
		t.Fatalf("preview: %s", e)
	}
	if e := firstError(s.Exec("sens | ew find")); e != "" {
		t.Fatal(e)
	}
	s.Exec("x -n 1")
	if j := s.Game.JobOf(game.EW); j == nil || j.Pipeline() != "sens | ew find" {
		t.Fatalf("job: %v", j)
	}
	if out := text(s.Exec("jobs")); !strings.Contains(out, "JOB 1") || !strings.Contains(out, "fused") {
		t.Errorf("jobs view:\n%s", out)
	}
	for _, bad := range []string{"sens | | find", "sens |", "helm | find", "sens | ew warp"} {
		if e := firstError(s.Exec(bad)); e == "" {
			t.Errorf("%q should be refused", bad)
		}
	}
	if out := text(s.Exec("help attack")); !strings.Contains(out, "helm + tac") {
		t.Errorf("help attack:\n%s", out)
	}
	// Completion walks the pipeline: station, |, station, objective.
	_, items := s.Menu("sens ")
	if len(items) == 0 || items[0].Text != "|" {
		t.Fatalf("after a station: %+v", items)
	}
	_, items = s.Menu("sens | ")
	if len(items) != 5 {
		t.Errorf("after |: %+v", items)
	}
	_, items = s.Menu("sens | ew f")
	if len(items) != 1 || items[0].Text != "find" || items[0].Desc == "" {
		t.Errorf("objective: %+v", items)
	}
	s.Exec("break all")
	s.Exec("x -n 1")
	if len(s.Game.Jobs()) != 0 {
		t.Error("break all")
	}
}

func TestStationOrdersRun(t *testing.T) {
	eng := newTest(game.Engineering)
	g := eng.Game
	out := text(eng.Exec("reactor 60%"))
	if g.Ship.ReactorSet != 0.6 || !strings.Contains(out, "reactor 60%") {
		t.Fatalf("reactor order: set=%v out=%q", g.Ship.ReactorSet, out)
	}
	// Busy: the next order queues.
	out = text(eng.Exec("rad stow"))
	if !strings.Contains(out, "queued") {
		t.Fatalf("expected queueing, got %q", out)
	}
	eng.Exec("x -n 1")
	if g.Status(game.Engineering).Current == nil || g.Status(game.Engineering).Current.Def.Verb != "radiators" {
		t.Fatal("queued radiators order should have started")
	}
	eng.Exec("execute -n 2")
	if g.Ship.RadiatorsDeployed {
		t.Fatal("radiators should be stowed after the 2-tick order")
	}
	if e := firstError(eng.Exec("reactor 110")); !strings.Contains(e, "override") {
		t.Errorf("expected override refusal, got %q", e)
	}
	if e := firstError(eng.Exec("reactor 200")); !strings.Contains(e, "out of range") {
		t.Errorf("expected range error, got %q", e)
	}
}

func TestCaptainRelayCostsATick(t *testing.T) {
	capt := newTest(game.Captain)
	g := capt.Game
	capt.Exec("@eng reactor 70")
	if g.Ship.ReactorSet == 0.7 {
		t.Fatal("relayed order took effect before the captain spent a tick")
	}
	if st := g.Status(game.Captain); st.Current == nil || !strings.Contains(st.Current.String(), "@eng reactor 70") {
		t.Fatalf("captain should be relaying, got %+v", st.Current)
	}
	capt.Exec("execute -n 1")
	if g.Ship.ReactorSet != 0.7 {
		t.Fatalf("after one tick ENG should have the order: set=%v", g.Ship.ReactorSet)
	}
	// Relays queue behind each other on the captain.
	capt.Exec("@helm throttle 20; @ew decoy")
	if n := len(g.Status(game.Captain).Queue); n != 1 {
		t.Fatalf("captain queue = %d, want 1", n)
	}
}

func TestPreviewDoesNotAct(t *testing.T) {
	capt := newTest(game.Captain)
	out := text(capt.Exec("@tac fire 2 ?"))
	if !strings.Contains(out, "HOLD") || capt.Game.Status(game.Captain).Current != nil {
		t.Fatalf("preview should explain and not act: %q", out)
	}
	eng := newTest(game.Engineering)
	eng.Exec("reactor 80?")
	if eng.Game.Ship.ReactorSet == 0.8 {
		t.Fatal("preview changed the reactor")
	}
}

func TestQueriesAndBriefings(t *testing.T) {
	capt := newTest(game.Captain)
	if e := firstError(capt.Exec("ask eng warp-core")); !strings.Contains(e, "ticks-to-critical") {
		t.Errorf("bad topic should list topics, got %q", e)
	}
	capt.Exec("ask eng ticks reactor=90")
	out := text(capt.Exec("execute -n 1"))
	if !strings.Contains(out, "ENG: At 90% reactor") {
		t.Errorf("expected engineering's answer after a tick, got %q", out)
	}
	capt.Exec("briefing helm")
	out = text(capt.Exec("exec 2"))
	if !strings.Contains(out, "HELM: Heading") || !strings.Contains(out, "Recommend") {
		t.Errorf("briefing missing, got %q", out)
	}
}

func TestExecuteAndClock(t *testing.T) {
	s := newTest(game.Sensors)
	s.Exec("execute -n 1; x 2; exec --steps=1")
	if s.Game.Tick != 4 {
		t.Fatalf("tick = %d, want 4", s.Game.Tick)
	}
	for _, bad := range []string{"execute -n 0", "execute -n", "execute --steps=99", "x soon"} {
		if e := firstError(s.Exec(bad)); e == "" || s.Game.Tick != 4 {
			t.Fatalf("%q should be rejected without advancing", bad)
		}
	}
	s.Exec("analyze")
	out := text(s.Exec("execute"))
	if !strings.Contains(out, "free") && !strings.Contains(out, "warning") {
		t.Errorf("execute should stop when Sensors is free: %q", out)
	}
	for _, gone := range []string{"wait", "next"} {
		if e := firstError(s.Exec(gone)); !strings.Contains(e, "execute") {
			t.Errorf("%q should point at execute, got %q", gone, e)
		}
	}
}

func TestAliasesAndCancel(t *testing.T) {
	s := newTest(game.Engineering)
	s.Exec("alias cool = reactor 30; radiators deploy")
	if _, ok := s.Aliases["cool"]; !ok {
		t.Fatal("alias not stored")
	}
	s.Exec("cool")
	if s.Game.Ship.ReactorSet != 0.3 {
		t.Fatal("alias did not run")
	}
	if e := firstError(s.Exec("alias exec = reactor 10")); !strings.Contains(e, "already a command") {
		t.Errorf("aliasing a command should fail, got %q", e)
	}
	out := text(s.Exec("cancel all"))
	if !strings.Contains(out, "cancelled") || s.Game.Status(game.Engineering).Current != nil {
		t.Errorf("cancel all: %q", out)
	}
}

func TestCompletion(t *testing.T) {
	eng := newTest(game.Engineering)
	if line, _ := eng.Complete("rea"); line != "reactor " {
		t.Errorf("verb completion = %q", line)
	}
	if line, _ := eng.Complete("radiators d"); line != "radiators deploy " {
		t.Errorf("enum completion = %q", line)
	}
	if line, _ := eng.Complete("show th"); line != "show thermal " {
		t.Errorf("panel completion = %q", line)
	}
	capt := newTest(game.Captain)
	if line, _ := capt.Complete("@eng rad"); line != "@eng radiators " {
		t.Errorf("relay completion = %q", line)
	}
	if line, _ := capt.Complete("ask sens contact"); line != "ask sens contact-class " {
		t.Errorf("topic completion = %q", line)
	}
	if _, c := eng.Complete("fi"); len(c) != 0 {
		t.Errorf("engineering should not complete tactical verbs: %v", c)
	}
	if h := capt.Hint("@eng reactor"); !strings.Contains(h, "relay 1t") {
		t.Errorf("hint = %q", h)
	}
}

func TestShowPanels(t *testing.T) {
	for r := game.Role(0); r < game.NumRoles; r++ {
		s := newTest(r)
		for _, p := range game.PanelsFor(r) {
			if e := firstError(s.Exec("show " + p.Name)); e != "" {
				t.Errorf("%s show %s: %s", r, p.Name, e)
			}
		}
	}
	capt := newTest(game.Captain)
	if e := firstError(capt.Exec("show power")); e == "" {
		t.Error("captain must not see engineering's console")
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

func TestDiscoverability(t *testing.T) {
	capt := newTest(game.Captain)
	out := text(capt.Exec("help"))
	if !strings.Contains(out, "help eng") {
		t.Error("main help should index the stations")
	}
	out = text(capt.Exec("help eng"))
	for _, want := range []string{"@eng", "reactor", "radiators", "ticks-to-critical", "thermal"} {
		if !strings.Contains(out, want) {
			t.Errorf("help eng missing %q:\n%s", want, out)
		}
	}
	if out = text(capt.Exec("ask eng")); !strings.Contains(out, "power-margin") || capt.Game.Status(game.Captain).Current != nil {
		t.Errorf("'ask eng' should list topics for free:\n%s", out)
	}
	if out = text(capt.Exec("@tac")); !strings.Contains(out, "fire") || capt.Game.Status(game.Captain).Current != nil {
		t.Errorf("'@tac' should list Tactical's orders for free:\n%s", out)
	}
	if out = text(capt.Exec("help reactor")); !strings.Contains(out, "@eng reactor") {
		t.Errorf("help on another station's command:\n%s", out)
	}
	eng := newTest(game.Engineering)
	if out = text(eng.Exec("help sens")); !strings.Contains(out, "not your station") {
		t.Errorf("station players can read other stations' help:\n%s", out)
	}
}

func TestHelpPhrasings(t *testing.T) {
	capt := newTest(game.Captain)
	for _, q := range []string{"help helm", "help @helm", "help ask helm", "help order helm", "help briefing helm"} {
		out := text(capt.Exec(q))
		if !strings.Contains(out, "Helm (HELM) orders") || !strings.Contains(out, "cpa") || !strings.Contains(out, "throttle") {
			t.Errorf("%q should show Helm's sheet:\n%s", q, out)
		}
	}
	out := text(capt.Exec("help ask"))
	if !strings.Contains(out, "ask eng ticks-to-critical") || !strings.Contains(out, "When we overheat") {
		t.Errorf("help ask should list every topic with its description:\n%s", out)
	}
}

func TestPanes(t *testing.T) {
	s := newTest(game.Captain)
	s.Exec("pane 2 show map")
	if s.Panes[1].Cmd != "show map" {
		t.Fatalf("pane 2 = %q", s.Panes[1].Cmd)
	}
	for _, bad := range []string{"pane 1 execute", "pane 1 @eng reactor 50", "pane 5 status", "pane 1 show reactor"} {
		if e := firstError(s.Exec(bad)); e == "" {
			t.Errorf("%q should be refused", bad)
		}
	}
	if s.Panes[0].Cmd != "" {
		t.Fatal("a refused pane command must not be stored")
	}
	// Rendering a pane costs no time and leaves the log for the bridge.
	tick, before := s.Game.Tick, len(s.Game.Log())
	s.Game.Advance(3)
	unread := len(s.Game.Log()) - before
	lines := s.RenderView(s.Panes[1].Cmd, 40, 12)
	if len(lines) == 0 || len(lines) > 12 || s.Game.Tick != tick+3 {
		t.Fatalf("pane render: %d lines, tick %d", len(lines), s.Game.Tick)
	}
	if out := s.Exec("status"); len(out.Lines) < unread {
		t.Error("pane rendering drained the ship's log")
	}
	s.Exec("pane 2 close")
	if len(s.OpenPanes()) != 0 {
		t.Fatal("pane should close")
	}
	s.Exec("pane 1 status; pane 3 log; pane close all")
	if len(s.OpenPanes()) != 0 {
		t.Fatal("close all")
	}
	if line, _ := s.Complete("pane 1 show m"); line != "pane 1 show map " {
		t.Errorf("pane completion: %q", line)
	}
}

func TestPaneHistory(t *testing.T) {
	s := newTest(game.Captain)
	if e := firstError(s.Exec("pane 1 back")); e == "" {
		t.Error("back on a closed pane should be refused")
	}
	s.Exec("pane 1 whoami")
	if e := firstError(s.Exec("pane 1 back")); e == "" {
		t.Error("back with no history should say so")
	}
	start := s.Game.Tick
	s.Exec("execute -n 5")
	if n := len(s.Panes[0].frames); n != 6 {
		t.Fatalf("want 6 frames (open + 5 ticks), got %d", n)
	}
	s.Exec("pane 1 back 2")
	_, _, tick := s.PaneView(0, 40, 10)
	if tick != start+3 {
		t.Fatalf("back 2 shows T+%d, want T+%d", tick, start+3)
	}
	// Time passing keeps the pane on the same moment.
	s.Exec("execute -n 1")
	if _, _, tick2 := s.PaneView(0, 40, 10); tick2 != tick {
		t.Errorf("history drifted from T+%d to T+%d", tick, tick2)
	}
	s.Exec("pane 1 back 99")
	if _, _, tick := s.PaneView(0, 40, 10); tick != start {
		t.Errorf("back past the start should stop at the oldest frame, got T+%d", tick)
	}
	s.Exec("pane 1 fwd")
	if _, _, tick := s.PaneView(0, 40, 10); tick != start+1 {
		t.Errorf("fwd: T+%d", tick)
	}
	s.Exec("pane 1 live")
	if _, _, tick := s.PaneView(0, 40, 10); tick != -1 {
		t.Error("live should show the present")
	}
	// prev swaps back to the earlier command.
	s.Exec("pane 1 show map")
	s.Exec("pane 1 prev")
	if s.Panes[0].Cmd != "whoami" || s.Panes[0].Prev != "show map" {
		t.Errorf("prev: cmd %q prev %q", s.Panes[0].Cmd, s.Panes[0].Prev)
	}
	s.Exec("pane 1 close; pane 1 prev")
	if s.Panes[0].Cmd != "whoami" {
		t.Errorf("prev after close should reopen, got %q", s.Panes[0].Cmd)
	}
}

func TestTextSpeed(t *testing.T) {
	s := newTest(game.Captain)
	s.Exec("textspeed fast")
	if s.TextSpeed != textSpeeds["fast"] {
		t.Fatal("textspeed fast")
	}
	s.Exec("textspeed inst")
	if s.TextSpeed != 0 {
		t.Fatal("textspeed instant")
	}
	if e := firstError(s.Exec("textspeed warp")); e == "" {
		t.Error("unknown speed should be refused")
	}
}

func TestROEUnderTactical(t *testing.T) {
	s := newTest(game.Captain)
	if out := text(s.Exec("help tac")); !strings.Contains(out, "roe <hold|free>") {
		t.Errorf("help tac should list roe:\n%s", out)
	}
	_, items := s.Menu("@tac r")
	found := false
	for _, it := range items {
		if it.Text == "roe" && strings.Contains(it.Desc, "authority") {
			found = true
		}
	}
	if !found {
		t.Errorf("Tab under @tac should offer roe: %+v", items)
	}
	if _, items := s.Menu("@tac roe "); len(items) != 2 {
		t.Errorf("roe values: %+v", items)
	}
	if e := firstError(s.Exec("@tac roe free")); e != "" {
		t.Fatal(e)
	}
	s.Exec("x -n 1")
	if !s.Game.WeaponsFree {
		t.Error("@tac roe free should free weapons")
	}
	tac := newTest(game.Tactical)
	if e := firstError(tac.Exec("@tac roe free")); e == "" {
		e = firstError(tac.Exec("@eng authorize on"))
		if e == "" {
			t.Error("only the captain sets ROE and overrides")
		}
	}
}

func TestXOOptionsFromShell(t *testing.T) {
	s := newTest(game.Captain)
	out := text(s.Exec("xo"))
	if !strings.Contains(out, "PHASE") || !strings.Contains(out, "1 ") {
		t.Fatalf("xo:\n%s", out)
	}
	first := s.Game.XOOptions()[0]
	out = text(s.Exec("1"))
	if !strings.Contains(out, first.Commands) || !strings.Contains(out, "Expect") {
		t.Errorf("choosing 1 should echo and run %q:\n%s", first.Commands, out)
	}
	if e := firstError(s.Exec("8")); e == "" {
		t.Error("option 8 should be refused")
	}
	if out := text(s.Exec("forecast")); !strings.Contains(out, "End of tick") {
		t.Errorf("forecast:\n%s", out)
	}
}

func TestStandingLinksFromShell(t *testing.T) {
	s := newTest(game.Captain)
	if e := firstError(s.Exec("link sensors > tactical")); e != "" {
		t.Fatalf("link with spaces: %s", e)
	}
	s.Exec("x")
	if out := text(s.Exec("links")); !strings.Contains(out, "sens > tac") {
		t.Errorf("links:\n%s", out)
	}
	if e := firstError(s.Exec("link tac > sens")); e == "" {
		t.Error("no such link should be refused")
	}
	if out := text(s.Exec("help link")); !strings.Contains(out, "STANDING LINKS") {
		t.Errorf("help link:\n%s", out)
	}
	if e := firstError(s.Exec("unlink sens > tac")); e != "" {
		t.Errorf("unlink: %s", e)
	}
}

// An alias body may contain ; without quotes.
func TestAliasWithSemicolons(t *testing.T) {
	s := newTest(game.Captain)
	s.Exec("alias dark = @eng radiators stow; @ew emcon on")
	if exp := s.Aliases["dark"]; !strings.Contains(exp, "@ew emcon on") {
		t.Fatalf("alias body: %q", exp)
	}
	if q := s.Game.Status(game.Captain); q.Current != nil {
		t.Errorf("defining an alias should not run it")
	}
	if e := firstError(s.Exec("reactor 60")); !strings.Contains(e, "an Engineering command") {
		t.Errorf("article: %s", e)
	}
}
