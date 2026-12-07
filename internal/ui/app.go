// Package ui is the Bubble Tea front end. Root switches between the menu,
// the bridge (Model) and the manual. The bridge shows a header, the role's
// dashboard, the bridge log and the command bar (design §7.2), and renders
// only what the game layer exposes for the player's role.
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
	commandLines   = 2    // inner height of the command bar (prompt + hint)
	maxOutput      = 2000 // scrollback limit
	minWidth       = 70
	minHeight      = 20
)

// Model is the bridge screen: one game in progress.
type Model struct {
	game   *game.Game
	shell  *shell.Shell
	input  lineEditor
	output []shell.Line
	scroll int    // lines scrolled up from the bottom
	hint   string // completion candidates etc.
	width  int
	height int

	// request is set when the player asks for another screen ("menu",
	// "manual", "manual:<slug>"); Root consumes it.
	request string
}

// New creates the bridge screen for a game.
func New(g *game.Game) *Model {
	m := &Model{game: g, shell: shell.New(g), width: 100, height: 32}
	for _, l := range g.Briefing() {
		m.println(shell.Info, l)
	}
	m.println(shell.Info, "Type 'help' for commands, 'manual' for the manual, Esc for the menu.")
	m.println(shell.Info, "Time only moves when you 'execute' (until something happens) or 'execute -n N' (N ticks).")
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
	return fmt.Sprintf("%s T+%03d ⟫ ", m.game.Role.Short(), m.game.Tick)
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model (used directly in tests; Root wraps it).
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
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.request = "menu"
		return nil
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
	m.request = res.Open
	if res.Quit {
		return tea.Quit
	}
	return nil
}

// layout is where everything goes on the bridge screen.
type layout struct {
	mainW int // width of the dashboard and log column
	logH  int // inner height of the log
	panes []int
	side  bool // panes in a column to the right (else a row above the log)
	paneW []int
	paneH []int // outer heights (side) or one shared row height
	rowH  int   // outer height of the pane row (row layout)
	bodyH int   // height between header and command bar
}

// wideLayout is the console width at which panes move beside the log.
const wideLayout = 120

// Layout: header(1) + body + command bar(inner+2). The body is the dashboard
// (inner+2) and the log, plus panes beside the log or in a row above it.
func (m *Model) layout() layout {
	l := layout{mainW: m.width, panes: m.shell.OpenPanes()}
	l.bodyH = m.height - 1 - (commandLines + 2)
	logOuter := l.bodyH - (dashboardLines + 2)
	// Panes need room: at least 3 rows each beside the log, or a 4-row strip
	// above a 3-row log. Without it they wait (still open) for a bigger console.
	if m.width >= wideLayout {
		l.panes = l.panes[:min(len(l.panes), l.bodyH/3)]
	} else if logOuter-4 < 3 {
		l.panes = nil
	}
	n := len(l.panes)
	switch {
	case n == 0:
	case m.width >= wideLayout:
		l.side = true
		pw := max(40, min(80, m.width*45/100))
		l.mainW = m.width - pw
		for i := range n {
			l.paneW = append(l.paneW, pw)
			h := l.bodyH / n
			if i == n-1 {
				h = l.bodyH - h*(n-1)
			}
			l.paneH = append(l.paneH, h)
		}
	default:
		l.rowH = min(17, logOuter/2+1, logOuter-3)
		logOuter -= l.rowH
		for i := range n {
			w := m.width / n
			if i == n-1 {
				w = m.width - w*(n-1)
			}
			l.paneW = append(l.paneW, w)
		}
	}
	l.logH = max(1, logOuter-2)
	return l
}

func (m *Model) outputHeight() int { return m.layout().logH }

// View implements tea.Model.
func (m *Model) View() tea.View { return screenView(m.render()) }

func (m *Model) render() string {
	if m.width < minWidth || m.height < minHeight {
		return fmt.Sprintf("Console too small (%dx%d). Star Bridge needs at least %dx%d.",
			m.width, m.height, minWidth, minHeight)
	}
	l := m.layout()
	main := []string{m.viewDashboard(l.mainW)}
	if len(l.panes) > 0 && !l.side {
		var row []string
		for i, p := range l.panes {
			row = append(row, m.viewPane(p, l.paneW[i], l.rowH))
		}
		main = append(main, lipgloss.JoinHorizontal(lipgloss.Top, row...))
	}
	main = append(main, m.viewOutput(l.mainW, l.logH))
	body := lipgloss.JoinVertical(lipgloss.Left, main...)
	if l.side {
		var col []string
		for i, p := range l.panes {
			col = append(col, m.viewPane(p, l.paneW[i], l.paneH[i]))
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, body, lipgloss.JoinVertical(lipgloss.Left, col...))
	}
	return lipgloss.JoinVertical(lipgloss.Left,
		m.viewHeader(),
		body,
		m.viewCommand(),
	)
}

// viewPane renders pane i (0-based) at the given outer size. The command
// re-runs on every draw, so the pane always shows the current tick.
func (m *Model) viewPane(i, width, height int) string {
	inner := max(1, height-2)
	cmd := m.shell.Panes[i]
	lines := m.shell.RenderView(cmd, width-4, inner)
	var out []string
	for _, l := range lines {
		out = append(out, styleFor(l).Render(l.Text))
	}
	if len(out) > inner {
		out = out[:inner]
	}
	title := fmt.Sprintf("%d · %s", i+1, cmd)
	if lipgloss.Width(title)+6 > width {
		title = fmt.Sprintf("%d", i+1)
	}
	return panel(title, strings.Join(out, "\n"), width, inner)
}

// screenView wraps content in the console's full-screen presentation.
func screenView(content string) tea.View {
	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "Star Bridge"
	v.BackgroundColor = colBg
	return v
}

func (m *Model) viewHeader() string {
	g := m.game
	logo := styleBadge.Render("◢ STAR BRIDGE ◣")
	if g.Over() {
		s := logo + styleHeader.Render(fmt.Sprintf("  MISSION OVER · %s  (Esc: menu)", g.OutcomeText))
		if lipgloss.Width(s) > m.width {
			s = styleHeader.Render(" MISSION OVER (Esc: menu)")
		}
		return fillLine(s, m.width)
	}
	alert := alertStyle(g.Alert.String()).Render("ALERT " + g.Alert.String())
	weapons := styleBadge.Background(colDim).Render("WEAPONS HOLD")
	if g.WeaponsFree {
		weapons = styleBadge.Background(colCritical).Render("WEAPONS FREE")
	}
	clock := fmt.Sprintf("T+%03d/%03d", g.Tick, g.TickLimit)
	// Drop detail until it fits: ship and scenario first, then the logo.
	for _, parts := range [][]string{
		{logo, styleHeader.Render(fmt.Sprintf("  %s · %s · %s  ", g.ShipName, g.Scenario, clock)), alert, styleHeader.Render(" "), weapons},
		{logo, styleHeader.Render("  " + clock + "  "), alert, styleHeader.Render(" "), weapons},
		{styleHeader.Render(" " + clock + " "), alert, styleHeader.Render(" "), weapons},
	} {
		if s := strings.Join(parts, ""); lipgloss.Width(s) <= m.width {
			return fillLine(s, m.width)
		}
	}
	return fillLine(styleHeader.Render(" "+clock+" ")+alert, m.width)
}

// fillLine pads a header line with the header background to width.
func fillLine(s string, width int) string {
	if pad := width - lipgloss.Width(s); pad > 0 {
		s += styleHeader.Render(strings.Repeat(" ", pad))
	}
	return s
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
		if lipgloss.Width(first) > lipgloss.Width(t)+4 {
			first = styleFrame.Render("╭─◆") + t + styleFrame.Render(strings.Repeat("─", max(0, width-lipgloss.Width(t)-4))+"╮")
		}
		box = first + "\n" + rest
	}
	return box
}

func (m *Model) viewDashboard(width int) string {
	g := m.game
	title := "STATION REPORTS"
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
	return panel(title, strings.Join(lines, "\n"), width, dashboardLines)
}

func (m *Model) viewOutput(width, h int) string {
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
	title := "BRIDGE LOG"
	if m.scroll > 0 {
		title = fmt.Sprintf("BRIDGE LOG · scrolled back %d", m.scroll)
	}
	return panel(title, b.String(), width, h)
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
	default:
		return styleInfo
	}
}

// viewCommand is the command bar: a framed console input with the hint
// line beneath it.
func (m *Model) viewCommand() string {
	buf := []rune(m.input.String())
	c := m.input.cursor
	before, at, after := string(buf[:c]), " ", ""
	if c < len(buf) {
		at, after = string(buf[c]), string(buf[c+1:])
	}
	line := stylePrompt.Render(m.prompt()) + base.Render(before) + styleCursor.Render(at) + base.Render(after)

	hint := m.hint
	if hint == "" {
		hint = m.shell.Hint(m.input.String())
	}
	if hint == "" {
		hint = "⏎ execute · Tab complete · ↑↓ history · PgUp/PgDn log · help · manual · Esc menu"
	}

	st := m.game.Status(m.game.Role)
	state := "standing by"
	if st.Current != nil {
		state = fmt.Sprintf("busy: %s (%dt)", st.Current, st.Current.Remaining(m.game.Tick))
		if n := len(st.Queue); n > 0 {
			state += fmt.Sprintf(" +%d queued", n)
		}
	}
	title := fmt.Sprintf("COMMAND · %s · %s", strings.ToUpper(m.game.Role.String()), state)
	return panel(title, line+"\n"+styleDim.Render(hint), m.width, commandLines)
}
