package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ashahide/star-bridge/internal/game"
)

func TestLineEditor(t *testing.T) {
	var e lineEditor
	e.Insert("wat")
	e.Left()
	e.Insert("i") // "wait"
	e.End()
	e.Insert(" 3")
	if e.String() != "wait 3" {
		t.Fatalf("got %q", e.String())
	}
	e.Backspace()
	e.Home()
	e.Delete()
	if e.String() != "ait " {
		t.Fatalf("got %q", e.String())
	}

	h := []string{"help", "wait 2"}
	e.Reset(len(h))
	e.Insert("dra")
	e.HistoryPrev(h)
	e.HistoryPrev(h)
	e.HistoryPrev(h) // stays at oldest
	if e.String() != "help" {
		t.Fatalf("history prev = %q", e.String())
	}
	e.HistoryNext(h)
	e.HistoryNext(h)
	if e.String() != "dra" {
		t.Fatalf("draft not restored: %q", e.String())
	}
}

func typeLine(m *Model, s string) {
	for _, r := range s {
		m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
}

func TestViewFitsTerminal(t *testing.T) {
	m := New(game.New(game.Captain, 1))
	m.Update(tea.WindowSizeMsg{Width: 100, Height: 32})
	typeLine(m, "execute -n 2")
	typeLine(m, "help")

	if m.game.Tick != 2 {
		t.Fatalf("tick = %d after typing 'execute -n 2'", m.game.Tick)
	}
	content := m.View().Content
	lines := strings.Split(content, "\n")
	if len(lines) != 32 {
		t.Errorf("view is %d lines, want 32", len(lines))
	}
	for i, l := range lines {
		if w := lipgloss.Width(l); w > 100 {
			t.Errorf("line %d is %d wide", i, w)
		}
	}
	if !strings.Contains(content, "CAPT T+002 ⟫") {
		t.Error("prompt should show role and clock")
	}
}

func TestTooSmall(t *testing.T) {
	m := New(game.New(game.Helm, 1))
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 10})
	if !strings.Contains(m.View().Content, "too small") {
		t.Error("expected a too-small message")
	}
}

func press(r *Root, keys ...string) {
	for _, k := range keys {
		switch k {
		case "enter":
			r.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			r.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		case "down":
			r.Update(tea.KeyPressMsg{Code: tea.KeyDown})
		case "right":
			r.Update(tea.KeyPressMsg{Code: tea.KeyRight})
		default:
			for _, c := range k {
				r.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
			}
		}
	}
}

func TestMenuFlow(t *testing.T) {
	r := NewRoot()
	r.Update(tea.WindowSizeMsg{Width: 100, Height: 32})
	if !strings.Contains(r.View().Content, "New game") {
		t.Fatal("boot should show the menu")
	}
	// New game → setup: pick Helm, seed 42, start.
	press(r, "enter")
	r.Update(tea.KeyPressMsg{Code: tea.KeyUp})
	r.Update(tea.KeyPressMsg{Code: tea.KeyUp}) // role field
	press(r, "right", "down", "42", "enter")
	if r.screen != screenBridge || r.bridge.game.Role != game.Helm || r.bridge.game.Seed != 42 {
		t.Fatalf("setup should start a Helm game with seed 42 (screen %d)", r.screen)
	}
	// Esc → pause menu with Resume; Esc again resumes.
	press(r, "esc")
	if r.screen != screenMenu || !strings.Contains(r.View().Content, "Resume") {
		t.Fatal("Esc should open the pause menu")
	}
	press(r, "esc")
	if r.screen != screenBridge {
		t.Fatal("Esc in the pause menu should resume")
	}
	// 'manual heat' opens the reader on that chapter; Esc returns.
	for _, c := range "manual heat" {
		r.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	press(r, "enter")
	if r.screen != screenManual || !strings.Contains(r.View().Content, "HEAT") {
		t.Fatalf("manual heat should open the heat chapter:\n%s", r.View().Content)
	}
	press(r, "esc")
	if r.screen != screenBridge {
		t.Fatal("closing the manual should return to the bridge")
	}
	// 'menu' command, then Quit.
	for _, c := range "menu" {
		r.Update(tea.KeyPressMsg{Code: c, Text: string(c)})
	}
	press(r, "enter")
	if r.screen != screenMenu {
		t.Fatal("'menu' should open the menu")
	}
	if _, cmd := r.Update(tea.KeyPressMsg{Code: 'q', Text: "q"}); cmd == nil {
		t.Fatal("q in the menu should quit")
	}
}

func TestManualChapters(t *testing.T) {
	r := NewRoot()
	r.Update(tea.WindowSizeMsg{Width: 100, Height: 32})
	r.openManual("", screenMenu)
	for i := 0; i < 20; i++ { // walk every chapter, scrolling, checking fit
		press(r, "enter")
		for j := 0; j < 5; j++ {
			r.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
		}
		for li, l := range strings.Split(r.View().Content, "\n") {
			if lipgloss.Width(l) > 100 {
				t.Errorf("chapter %d line %d too wide", r.man.ch, li)
			}
		}
		press(r, "t", "down")
	}
}

func TestPanesFit(t *testing.T) {
	for _, sz := range [][2]int{{100, 32}, {160, 45}, {70, 20}} {
		m := New(game.New(game.Captain, 4417))
		m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		for _, c := range []string{"pane 1 show map", "pane 2 show crew", "pane 3 log", "pane 4 status", "execute -n 5"} {
			typeLine(m, c)
		}
		lines := strings.Split(m.View().Content, "\n")
		if len(lines) != sz[1] {
			t.Errorf("%v: %d lines", sz, len(lines))
		}
		for i, l := range lines {
			if w := lipgloss.Width(l); w > sz[0] {
				t.Errorf("%v: line %d is %d wide", sz, i, w)
			}
		}
	}
}

func TestTextStreams(t *testing.T) {
	g, _ := game.NewScenario("picket", game.Captain, 7)
	m := New(g)
	m.width, m.height = 100, 30
	if !m.streaming {
		t.Fatal("the briefing should type out")
	}
	m.Update(streamTick{})
	if got, all := len(m.visibleOutput()), len(m.output); got >= all {
		t.Fatalf("after one frame %d of %d lines visible", got, all)
	}
	for i := 0; m.streaming && i < 1000; i++ {
		m.Update(streamTick{})
	}
	if m.streaming || len(m.visibleOutput()) != len(m.output) {
		t.Fatal("streaming should finish")
	}
	// Long output never takes longer than streamMaxTime.
	m.input.Set("help")
	cmd := m.submit()
	if cmd == nil || !m.streaming {
		t.Fatal("new output should stream")
	}
	frames := 0
	for ; m.streaming; frames++ {
		m.Update(streamTick{})
	}
	if limit := int(streamMaxTime/streamFrame) + 1; frames > limit {
		t.Errorf("took %d frames, limit %d", frames, limit)
	}
	// Enter on an empty line shows everything at once.
	m.input.Set("status")
	m.submit()
	m.input.Set("")
	m.submit()
	if m.streaming {
		t.Error("empty Enter should finish streaming")
	}
	m.shell.TextSpeed = 0
	m.input.Set("status")
	if m.submit(); m.streaming {
		t.Error("instant text should not stream")
	}
}

func TestChangedLinesHighlight(t *testing.T) {
	g, _ := game.NewScenario("picket", game.Engineering, 7)
	m := New(g)
	m.width, m.height = 100, 30
	m.render()
	m.input.Set("x -n 3")
	m.submit()
	m.render()
	n := 0
	for j, l := range m.dashShown {
		if changed(m.dashPrev, j, l) {
			n++
		}
	}
	if n == 0 {
		t.Error("three ticks should change some dashboard line")
	}
}

func TestCompletionMenu(t *testing.T) {
	g, _ := game.NewScenario("picket", game.Captain, 7)
	m := New(g)
	m.width, m.height = 100, 30
	key := func(k tea.KeyPressMsg) { m.handleKey(k) }
	m.input.Set("@eng ")
	key(tea.KeyPressMsg{Code: tea.KeyTab})
	if !m.menu.open || len(m.menu.items) < 5 {
		t.Fatalf("menu should list Engineering's orders: %+v", m.menu)
	}
	if m.menu.items[0].Desc == "" {
		t.Error("menu items need descriptions")
	}
	key(tea.KeyPressMsg{Code: tea.KeyDown})
	key(tea.KeyPressMsg{Code: tea.KeyEnter})
	if got := m.input.String(); got != "@eng "+m.shell.Panes[0].Cmd+"radiators " && got != "@eng radiators " {
		t.Errorf("accepted %q", got)
	}
	// radiators has choices, so the menu reopens for them.
	if !m.menu.open || m.menu.items[0].Text != "deploy" {
		t.Fatalf("menu for radiators values: %+v", m.menu)
	}
	key(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.menu.open || m.request != "" {
		t.Error("Esc closes the menu, not the game")
	}
	// Typing filters; a single match completes without a menu.
	m.input.Set("stat")
	key(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.menu.open || m.input.String() != "status " {
		t.Errorf("single match: %q open=%v", m.input.String(), m.menu.open)
	}
	if !strings.Contains(m.render(), "") {
		t.Fatal()
	}
}
