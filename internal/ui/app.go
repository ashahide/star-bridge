// Package ui is the Bubble Tea front end: header, role dashboard, output
// scrollback and the command prompt (design §7.2). It renders only what the
// game layer exposes for the player's role.
package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/shell"
)

const (
	dashboardLines = 6    // inner height of the dashboard panel
	maxOutput      = 2000 // scrollback limit
	minWidth       = 60
	minHeight      = 16
)

// Model is the top-level Bubble Tea model.
type Model struct {
	game   *game.Game
	shell  *shell.Shell
	input  lineEditor
	output []shell.Line
	scroll int    // lines scrolled up from the bottom
	hint   string // completion candidates etc.
	width  int
	height int
}

// New creates the UI for a game.
func New(g *game.Game) *Model {
	m := &Model{game: g, shell: shell.New(g), width: 100, height: 32}
	for _, l := range g.Briefing() {
		m.println(shell.Info, l)
	}
	m.println(shell.Info, "Type 'help' for commands. Time only moves when you 'wait' or 'next'.")
	for _, e := range g.DrainLog() {
		m.output = append(m.output, shell.Line{Kind: shell.Event, Level: e.Level, Text: fmt.Sprintf("T+%03d %s", e.Tick, e.Text)})
	}
	return m
}

func (m *Model) println(k shell.Kind, s string) {
	m.output = append(m.output, shell.Line{Kind: k, Text: s})
	m.trim()
}

func (m *Model) trim() {
	if over := len(m.output) - maxOutput; over > 0 {
		m.output = m.output[over:]
	}
}

func (m *Model) prompt() string {
	return fmt.Sprintf("%s T+%03d> ", m.game.Role.Short(), m.game.Tick)
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m, m.handleKey(msg)
	}
	return m, nil
}

func (m *Model) handleKey(k tea.KeyPressMsg) tea.Cmd {
	hist := m.shell.History
	switch k.String() {
	case "ctrl+c", "ctrl+d":
		return tea.Quit
	case "enter":
		return m.submit()
	case "tab":
		line, cands := m.shell.Complete(m.input.String())
		m.input.Set(line)
		if len(cands) > 1 {
			m.hint = strings.Join(cands, "  ")
		} else {
			m.hint = ""
		}
		return nil
	case "backspace":
		m.input.Backspace()
	case "delete":
		m.input.Delete()
	case "left":
		m.input.Left()
	case "right":
		m.input.Right()
	case "home", "ctrl+a":
		m.input.Home()
	case "end", "ctrl+e":
		m.input.End()
	case "ctrl+u":
		m.input.KillLine()
	case "up":
		m.input.HistoryPrev(hist)
	case "down":
		m.input.HistoryNext(hist)
	case "pgup":
		m.scroll += m.outputHeight() / 2
	case "pgdown":
		m.scroll = max(0, m.scroll-m.outputHeight()/2)
	case "ctrl+l":
		m.output = nil
	default:
		if k.Text != "" {
			m.input.Insert(k.Text)
		}
	}
	m.hint = ""
	return nil
}

func (m *Model) submit() tea.Cmd {
	line := strings.TrimSpace(m.input.String())
	if line == "" {
		return nil
	}
	m.println(shell.Echo, m.prompt()+line)
	res := m.shell.Exec(line)
	if res.Clear {
		m.output = nil
	}
	m.output = append(m.output, res.Lines...)
	m.trim()
	m.input.Reset(len(m.shell.History))
	m.scroll, m.hint = 0, ""
	if res.Quit {
		return tea.Quit
	}
	return nil
}

// Layout: header(1) + dashboard(inner+2) + output(inner+2) + prompt(1) + hint(1).
func (m *Model) outputHeight() int {
	return max(1, m.height-1-(dashboardLines+2)-2-2)
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	var v tea.View
	v.AltScreen = true
	v.WindowTitle = "Star Bridge"
	if m.width < minWidth || m.height < minHeight {
		v.SetContent(fmt.Sprintf("Terminal too small (%dx%d). Star Bridge needs at least %dx%d.",
			m.width, m.height, minWidth, minHeight))
		return v
	}
	v.SetContent(lipgloss.JoinVertical(lipgloss.Left,
		m.viewHeader(),
		m.viewDashboard(),
		m.viewOutput(),
		m.viewPrompt(),
		m.viewHint(),
	))
	return v
}

func (m *Model) viewHeader() string {
	g := m.game
	text := fmt.Sprintf(" STAR BRIDGE ◆ %s ◆ %s ◆ T+%03d/%03d ◆ ALERT %s ◆ WEAPONS %s ◆ %s ",
		g.ShipName, g.Scenario, g.Tick, g.TickLimit, g.Alert, map[bool]string{true: "FREE", false: "HOLD"}[g.WeaponsFree],
		strings.ToUpper(g.Role.String()))
	if g.Over() {
		text = fmt.Sprintf(" STAR BRIDGE ◆ MISSION OVER ◆ %s ", g.OutcomeText)
	}
	return styleHeader.Width(m.width).MaxWidth(m.width).Render(text)
}

func panel(title, body string, width, innerHeight int) string {
	lines := strings.Split(body, "\n")
	if len(lines) > innerHeight {
		lines = lines[len(lines)-innerHeight:]
	}
	for len(lines) < innerHeight {
		lines = append(lines, "")
	}
	inner := width - 4 // border + padding
	for i, l := range lines {
		lines[i] = lipgloss.NewStyle().MaxWidth(inner).Render(l)
	}
	box := stylePanel.Width(width).Render(strings.Join(lines, "\n"))
	// Overlay the title on the top border.
	if title != "" {
		first, rest, _ := strings.Cut(box, "\n")
		t := styleTitle.Render(" " + title + " ")
		if lipgloss.Width(first) > lipgloss.Width(t)+3 {
			first = styleDim.Render("╭─") + t + styleDim.Render(strings.Repeat("─", max(0, width-lipgloss.Width(t)-3))+"╮")
		}
		box = first + "\n" + rest
	}
	return box
}

func (m *Model) viewDashboard() string {
	g := m.game
	title := "REPORTS"
	if g.Role != game.Captain {
		title = strings.ToUpper(g.Role.String()) + " CONSOLE"
	}
	var lines []string
	for _, l := range g.Dashboard(g.Role) {
		lines = append(lines, styleInfo.Render(l))
	}
	if len(lines) > dashboardLines {
		lines = lines[:dashboardLines]
	}
	st := g.Status(g.Role)
	busy := "idle"
	if st.Current != nil {
		busy = fmt.Sprintf("busy: %s (%dt)", st.Current, st.Current.Remaining(g.Tick))
		if n := len(st.Queue); n > 0 {
			busy += fmt.Sprintf(" +%d queued", n)
		}
	}
	return panel(title+" · "+strings.ToUpper(g.Role.Short())+" "+busy, strings.Join(lines, "\n"), m.width, dashboardLines)
}

func (m *Model) viewOutput() string {
	h := m.outputHeight()
	end := max(0, len(m.output)-m.scroll)
	m.scroll = len(m.output) - end
	start := max(0, end-h)
	var b strings.Builder
	for i, l := range m.output[start:end] {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(styleFor(l).Render(l.Text))
	}
	title := "OUTPUT"
	if m.scroll > 0 {
		title = fmt.Sprintf("OUTPUT · scrolled %d", m.scroll)
	}
	return panel(title, b.String(), m.width, h)
}

func styleFor(l shell.Line) lipgloss.Style {
	if l.Kind == shell.Event {
		switch l.Level {
		case game.Critical:
			return styleCritical
		case game.Warning:
			return styleError
		case game.Caution:
			return styleEvent
		default:
			return styleLog
		}
	}
	switch l.Kind {
	case shell.Echo:
		return styleEcho
	case shell.Error:
		return styleError
	case shell.Event:
		return styleEvent
	default:
		return styleInfo
	}
}

func (m *Model) viewPrompt() string {
	buf := []rune(m.input.String())
	c := m.input.cursor
	before, at, after := string(buf[:c]), " ", ""
	if c < len(buf) {
		at, after = string(buf[c]), string(buf[c+1:])
	}
	line := stylePrompt.Render(m.prompt()) + before + styleCursor.Render(at) + after
	return lipgloss.NewStyle().MaxWidth(m.width).Render(line)
}

func (m *Model) viewHint() string {
	hint := m.hint
	if hint == "" {
		hint = m.shell.Hint(m.input.String())
	}
	if hint == "" {
		hint = "⏎ run · tab complete · ↑↓ history · pgup/pgdn scroll · 'help' for commands · ctrl+c quit"
	}
	return styleDim.MaxWidth(m.width).Render(hint)
}
