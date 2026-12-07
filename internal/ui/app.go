// Package ui is the Bubble Tea front end. Root switches between the menu,
// the bridge (Model) and the manual. The bridge shows a header, the role's
// dashboard, the bridge log and the command bar (design §7.2), and renders
// only what the game layer exposes for the player's role.
package ui

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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

	// Streaming: output lines from streamFrom on type out a few characters
	// per frame; streamed counts the characters revealed so far.
	streamFrom int
	streamed   int
	streamRate int // characters per frame
	streaming  bool

	// Change highlighting: what the dashboard and each pane showed when the
	// last command was entered. Lines that differ now are highlighted.
	dashShown, dashPrev []string
	paneShown, panePrev [shell.MaxPanes]paneText

	menu completion // the Tab completion menu

	// flipTop shows the forecast in place of the dashboard on consoles too
	// small for both (Ctrl+F).
	flipTop bool
}

// completion is the Tab menu: what can go in the word being typed.
type completion struct {
	open  bool
	head  string // input before the word being completed
	items []shell.MenuItem
	sel   int
}

const menuRows = 8 // visible items

// paneText is a pane's rendered text and the command that produced it.
type paneText struct {
	cmd   string
	lines []string
}

// streamTick advances streaming text by one frame.
type streamTick struct{}

const (
	streamFrame   = 16 * time.Millisecond
	streamMaxTime = 8 * time.Second // long output speeds up to fit
	linePause     = 12              // characters' worth of pause per line
)

func streamCmd() tea.Cmd {
	return tea.Tick(streamFrame, func(time.Time) tea.Msg { return streamTick{} })
}

// New creates the bridge screen for a game.
func New(g *game.Game) *Model {
	m := &Model{game: g, shell: shell.New(g), width: 100, height: 32}
	for _, l := range g.Briefing() {
		m.println(shell.Info, l)
	}
	m.println(shell.Info, "Type 'help' for commands, 'manual' for the manual, Tab for a menu, Esc for the menu screen.")
	if g.Role == game.Captain {
		m.println(shell.Info, "Officers only react on their own. Your XO offers numbered options at each turn of the fight: type the number,")
		m.println(shell.Info, "or give your own objectives (sens | ew find). The FORECAST shows what happens next tick.")
		for _, l := range g.XOLines() {
			m.println(shell.Info, "XO "+l)
		}
	}
	m.println(shell.Info, "Time only moves when you 'execute' (until something happens) or 'execute -n N' (N ticks).")
	for _, e := range g.DrainLog() {
		m.output = append(m.output, shell.Line{Kind: shell.Event, Level: e.Level, Text: fmt.Sprintf("T+%03d %s", e.Tick, e.Text)})
	}
	m.startStream(0) // the briefing types out; Root starts the frames
	return m
}

func (m *Model) println(k shell.Kind, s string) {
	m.output = append(m.output, shell.Line{Kind: k, Text: s})
	m.trim()
}

func (m *Model) trim() {
	if over := len(m.output) - maxOutput; over > 0 {
		m.output = m.output[over:]
		m.streamFrom = max(0, m.streamFrom-over)
	}
}

// startStream begins typing out output lines from index from.
func (m *Model) startStream(from int) tea.Cmd {
	m.finishStream()
	speed := m.shell.TextSpeed
	if speed <= 0 || from >= len(m.output) {
		return nil
	}
	m.streamFrom, m.streamed, m.streaming = from, 0, true
	total := m.streamTotal()
	frames := int(streamMaxTime / streamFrame)
	m.streamRate = max(1, speed*int(streamFrame)/int(time.Second), (total+frames-1)/frames)
	return streamCmd()
}

// finishStream reveals everything at once.
func (m *Model) finishStream() {
	m.streaming = false
	m.streamFrom = len(m.output)
}

func (m *Model) streamTotal() int {
	n := 0
	for _, l := range m.output[min(m.streamFrom, len(m.output)):] {
		n += len([]rune(l.Text)) + linePause
	}
	return n
}

// visibleOutput is the log as currently revealed. While streaming, lines
// past the typing point are hidden and the line being typed is cut short.
func (m *Model) visibleOutput() []shell.Line {
	if !m.streaming {
		return m.output
	}
	out := m.output[:m.streamFrom:m.streamFrom]
	budget := m.streamed
	for _, l := range m.output[m.streamFrom:] {
		rs := []rune(l.Text)
		if budget >= len(rs)+linePause {
			out = append(out, l)
			budget -= len(rs) + linePause
			continue
		}
		l.Text = string(rs[:min(budget, len(rs))]) + "▌"
		return append(out, l)
	}
	return out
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
	case streamTick:
		if !m.streaming {
			return m, nil
		}
		m.streamed += m.streamRate
		if m.streamed >= m.streamTotal() {
			m.finishStream()
			return m, nil
		}
		return m, streamCmd()
	}
	return m, nil
}

func (m *Model) handleKey(k tea.KeyPressMsg) tea.Cmd {
	hist := m.shell.History
	switch k.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		if m.menu.open {
			m.menu.open = false
			return nil
		}
		m.request = "menu"
		return nil
	case "enter":
		if m.menu.open {
			m.acceptMenu()
			return nil
		}
		return m.submit()
	case "tab":
		if m.menu.open {
			m.moveMenu(1)
		} else {
			m.openMenu()
		}
		return nil
	case "shift+tab":
		if m.menu.open {
			m.moveMenu(-1)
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
		if m.menu.open {
			m.moveMenu(-1)
			return nil
		}
		m.input.HistoryPrev(hist)
	case "down":
		if m.menu.open {
			m.moveMenu(1)
			return nil
		}
		m.input.HistoryNext(hist)
	case "pgup":
		m.scroll += m.outputHeight() / 2
	case "pgdown":
		m.scroll = max(0, m.scroll-m.outputHeight()/2)
	case "ctrl+l":
		m.output = nil
	case "ctrl+f":
		m.flipTop = !m.flipTop
	default:
		if k.Text != "" {
			m.input.Insert(k.Text)
		}
	}
	m.hint = ""
	if m.menu.open {
		m.refreshMenu()
	}
	return nil
}

// openMenu completes the word being typed: a single match is filled in
// directly; several open the menu.
func (m *Model) openMenu() {
	head, items := m.shell.Menu(m.input.String())
	switch len(items) {
	case 0:
		m.hint = "nothing to complete here"
	case 1:
		m.input.Set(head + items[0].Text + " ")
	default:
		m.menu = completion{open: true, head: head, items: items}
	}
}

// refreshMenu re-filters the open menu as the player types.
func (m *Model) refreshMenu() {
	head, items := m.shell.Menu(m.input.String())
	if len(items) == 0 {
		m.menu.open = false
		return
	}
	m.menu.head, m.menu.items = head, items
	m.menu.sel = min(m.menu.sel, len(items)-1)
}

func (m *Model) moveMenu(d int) {
	n := len(m.menu.items)
	m.menu.sel = (m.menu.sel + d + n) % n
}

// acceptMenu puts the selected item in the command line and, if the next
// word has choices too, opens the menu for it.
func (m *Model) acceptMenu() {
	it := m.menu.items[m.menu.sel]
	m.input.Set(m.menu.head + it.Text + " ")
	m.menu.open = false
	if head, items := m.shell.Menu(m.input.String()); len(items) > 1 {
		m.menu = completion{open: true, head: head, items: items}
	}
}

// viewMenu draws the completion menu box.
func (m *Model) viewMenu() (box string, w, h int) {
	items := m.menu.items
	first := max(0, min(m.menu.sel-menuRows/2, len(items)-menuRows))
	last := min(len(items), first+menuRows)
	textW := 0
	for _, it := range items {
		textW = max(textW, lipgloss.Width(it.Text))
	}
	w = min(m.width-2, max(40, textW+60))
	inner := w - 4
	var lines []string
	for i := first; i < last; i++ {
		it := items[i]
		name := fmt.Sprintf(" %-*s  ", textW, it.Text)
		desc := ansi.Truncate(it.Desc, max(0, inner-lipgloss.Width(name)), "…")
		if i == m.menu.sel {
			row := name + desc
			row += strings.Repeat(" ", max(0, inner-lipgloss.Width(row)))
			lines = append(lines, styleSelected.UnsetPadding().Render(row))
		} else {
			lines = append(lines, base.Bold(true).Render(name)+styleDim.Render(desc))
		}
	}
	title := fmt.Sprintf("COMPLETE · %d/%d · Tab/↑↓ move · ⏎ pick · Esc close", m.menu.sel+1, len(items))
	if lipgloss.Width(title)+6 > w {
		title = fmt.Sprintf("%d/%d", m.menu.sel+1, len(items))
	}
	h = len(lines) + 2
	return panel(title, strings.Join(lines, "\n"), w, len(lines)), w, h
}

func (m *Model) submit() tea.Cmd {
	line := strings.TrimSpace(m.input.String())
	if line == "" {
		m.finishStream() // Enter on an empty line: show everything now
		return nil
	}
	m.finishStream()
	m.dashPrev, m.panePrev = m.dashShown, m.paneShown
	m.println(shell.Echo, m.prompt()+line)
	res := m.shell.Exec(line)
	if res.Clear {
		m.output = nil
	}
	from := len(m.output)
	m.output = append(m.output, res.Lines...)
	m.trim()
	from = min(from, len(m.output))
	m.input.Reset(len(m.shell.History))
	m.scroll, m.hint = 0, ""
	m.request = res.Open
	if res.Quit {
		return tea.Quit
	}
	return m.startStream(from)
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
	top   int   // where the forecast goes (topSide, topStack, topNone)
	bodyH int   // height between header and command bar
}

// wideLayout is the console width at which panes move beside the log.
const wideLayout = 120

// Layout: header(1) + body + command bar(inner+2). The body is the dashboard
// (inner+2) and the log, plus panes beside the log or in a row above it.
func (m *Model) layout() layout {
	l := layout{mainW: m.width, panes: m.shell.OpenPanes()}
	l.bodyH = m.height - 1 - (commandLines + 2)
	wide := m.width >= wideLayout
	// Panes need room: at least 3 rows each beside the log, or a 4-row strip
	// above a 3-row log. Without it they wait (still open) for a bigger console.
	if wide {
		l.panes = l.panes[:min(len(l.panes), l.bodyH/3)]
		if n := len(l.panes); n > 0 {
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
		}
	}
	l.top = m.topMode(l.mainW)
	logOuter := l.bodyH - m.topHeight(l.top)
	if !wide && len(l.panes) > 0 {
		if logOuter-4 < 3 {
			l.panes = nil
		} else {
			n := len(l.panes)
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
	}
	l.logH = max(1, logOuter-2)
	return l
}

// Where the forecast goes: beside the dashboard on wide consoles, under it
// on tall ones, otherwise only via the forecast command or a pane.
const (
	topSide = iota
	topStack
	topNone
)

const (
	forecastWide  = 110 // main column width for side-by-side
	forecastTall  = 32  // console height for stacking
	forecastLines = 5   // inner lines of a stacked forecast
)

func (m *Model) topMode(mainW int) int {
	switch {
	case mainW >= forecastWide:
		return topSide
	case m.height >= forecastTall:
		return topStack
	}
	return topNone
}

// topInner is the dashboard's inner height.
func (m *Model) topInner() int {
	if m.height >= 38 {
		return dashboardLines + 2
	}
	return dashboardLines
}

func (m *Model) topHeight(mode int) int {
	h := m.topInner() + 2
	if mode == topStack {
		h += forecastLines + 2
	}
	return h
}

// viewTop is the dashboard and the forecast.
func (m *Model) viewTop(width, mode int) string {
	inner := m.topInner()
	switch mode {
	case topSide:
		dw := width * 52 / 100
		return lipgloss.JoinHorizontal(lipgloss.Top, m.viewDashboard(dw, inner), m.viewForecast(width-dw, inner))
	case topStack:
		return lipgloss.JoinVertical(lipgloss.Left, m.viewDashboard(width, inner), m.viewForecast(width, forecastLines))
	}
	if m.flipTop {
		return m.viewForecast(width, inner)
	}
	return m.viewDashboard(width, inner)
}

// viewForecast shows what happens at the end of the next tick, threats
// first, each of our stations tagged YOU / JOB n / AUTO.
func (m *Model) viewForecast(width, inner int) string {
	g := m.game
	fl := g.Forecast()
	var lines []string
	for _, f := range fl {
		lines = append(lines, renderForecast(f, width-4)...)
	}
	title := fmt.Sprintf("FORECAST · end of T+%03d", g.Tick+1)
	if m.flipTop && m.layout().top == topNone {
		title += " · ^F reports"
	}
	if len(lines) > inner {
		title += fmt.Sprintf(" · +%d more (fc)", len(lines)-inner)
		lines = lines[:inner]
	}
	return panel(title, strings.Join(lines, "\n"), width, inner)
}

// renderForecast styles one forecast line, wrapped to width with the text
// column kept aligned.
func renderForecast(f game.ForecastLine, width int) []string {
	tagStyle := styleDim
	switch {
	case f.Tag == game.TagYou:
		tagStyle = lipgloss.NewStyle().Foreground(colAmber).Bold(true)
	case strings.HasPrefix(f.Tag, "JOB"):
		tagStyle = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	}
	tag := ""
	if f.Tag != "" {
		tag = f.Tag
	}
	text := styleInfo
	switch {
	case f.Level >= game.Warning:
		text = styleError
	case f.Level >= game.Caution:
		text = styleEvent
	case f.Enemy:
		text = lipgloss.NewStyle().Foreground(colCaution)
	case f.Who == "XO":
		text = lipgloss.NewStyle().Foreground(colAccent)
	}
	const indent = 12 // "JOB 12 SENS "
	parts := wrapLine(f.Text, max(10, width-indent))
	out := []string{tagStyle.Render(fmt.Sprintf("%-6s", tag)) + " " + styleDim.Render(fmt.Sprintf("%-4s", f.Who)) + " " + text.Render(parts[0])}
	for _, p := range parts[1:] {
		out = append(out, strings.Repeat(" ", indent)+text.Render(strings.TrimLeft(p, " ")))
	}
	return out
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
	main := []string{m.viewTop(l.mainW, l.top)}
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
	screen := lipgloss.JoinVertical(lipgloss.Left,
		m.viewHeader(),
		body,
		m.viewCommand(),
	)
	if !m.menu.open {
		return screen
	}
	box, _, h := m.viewMenu()
	y := lipgloss.Height(screen) - (commandLines + 2) - h
	return lipgloss.NewCompositor(
		lipgloss.NewLayer(screen),
		lipgloss.NewLayer(box).X(1).Y(max(1, y)).Z(1),
	).Render()
}

// viewPane renders pane i (0-based) at the given outer size. The command
// re-runs on every draw, so the pane always shows the current tick.
func (m *Model) viewPane(i, width, height int) string {
	inner := max(1, height-2)
	lines, cmd, tick := m.shell.PaneView(i, width-4, inner)
	live := tick < 0
	var texts []string
	for _, l := range lines {
		texts = append(texts, l.Text)
	}
	if live {
		m.paneShown[i] = paneText{cmd: cmd, lines: texts}
	}
	prev := m.panePrev[i]
	var out []string
	for j, l := range lines {
		st := styleFor(l)
		if live && prev.cmd == cmd && changed(prev.lines, j, l.Text) {
			st = st.Background(colChanged)
		}
		out = append(out, st.Render(l.Text))
	}
	if len(out) > inner {
		out = out[:inner]
	}
	title := fmt.Sprintf("%d · %s", i+1, cmd)
	short := fmt.Sprintf("%d", i+1)
	if !live {
		title += fmt.Sprintf(" · T+%03d ◂ HISTORY", tick)
		short += fmt.Sprintf(" · T+%03d ◂", tick)
	}
	if lipgloss.Width(title)+6 > width {
		title = short
	}
	return panel(title, strings.Join(out, "\n"), width, inner)
}

// changed reports whether line j differs from what was shown before the
// last command (nil prev: nothing to compare against).
func changed(prev []string, j int, text string) bool {
	if prev == nil {
		return false
	}
	return j >= len(prev) || prev[j] != text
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

func (m *Model) viewDashboard(width, inner int) string {
	g := m.game
	title := "STATION REPORTS"
	if g.Role != game.Captain {
		title = strings.ToUpper(g.Role.String()) + " CONSOLE"
	}
	if m.layout().top == topNone {
		title += " · ^F forecast"
	}
	var lines []string
	texts := g.Dashboard(g.Role)
	for j, l := range texts {
		st := styleInfo
		if changed(m.dashPrev, j, l) {
			st = st.Background(colChanged)
		}
		lines = append(lines, st.Render(l))
	}
	m.dashShown = texts
	if len(lines) > inner {
		lines = lines[:inner]
	}
	return panel(title, strings.Join(lines, "\n"), width, inner)
}

func (m *Model) viewOutput(width, h int) string {
	// Wrap from the bottom up, only as far back as the view can reach.
	vis := m.visibleOutput()
	var rev []shell.Line
	for i := len(vis) - 1; i >= 0 && len(rev) < h+m.scroll+1; i-- {
		parts := wrapLine(vis[i].Text, max(20, width-4))
		for j := len(parts) - 1; j >= 0; j-- {
			l := vis[i]
			l.Text = parts[j]
			rev = append(rev, l)
		}
	}
	output := make([]shell.Line, len(rev))
	for i, l := range rev {
		output[len(rev)-1-i] = l
	}
	end := max(0, len(output)-m.scroll)
	m.scroll = len(output) - end
	start := max(0, end-h)
	var b strings.Builder
	for i, l := range output[start:end] {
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
		hint = "⏎ execute · Tab commands & options · ↑↓ history · PgUp/PgDn log · help · manual · Esc menu"
		if m.streaming {
			hint = "⏎ on an empty line shows all the text now · textspeed changes the speed"
		}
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
