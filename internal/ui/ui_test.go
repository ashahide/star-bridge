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
	typeLine(m, "wait 2")
	typeLine(m, "help")

	if m.game.Tick != 2 {
		t.Fatalf("tick = %d after typing 'wait 2'", m.game.Tick)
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
	if !strings.Contains(content, "CAPT T+002>") {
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
