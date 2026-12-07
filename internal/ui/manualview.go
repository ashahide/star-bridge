package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ashahide/star-bridge/internal/manual"
)

// manualModel is the full-screen manual reader: a chapter list and a
// scrollable page.
type manualModel struct {
	chapters []manual.Chapter
	ch       int
	scroll   int
	toc      bool // showing the table of contents
	tocSel   int
}

func newManual(slug string) manualModel {
	m := manualModel{chapters: manual.Chapters(), toc: slug == ""}
	if slug != "" {
		for i, c := range m.chapters {
			if c.Slug == slug {
				m.ch = i
			}
		}
	}
	return m
}

func (m *manualModel) pageHeight(height int) int { return max(1, height-5) }

// key handles a key; it returns true when the reader should close.
func (m *manualModel) key(k tea.KeyPressMsg, height int) bool {
	n := len(m.chapters)
	if m.toc {
		switch k.String() {
		case "esc", "q":
			return true
		case "up", "k":
			m.tocSel = (m.tocSel + n - 1) % n
		case "down", "j", "tab":
			m.tocSel = (m.tocSel + 1) % n
		case "enter", "right", "space":
			m.ch, m.scroll, m.toc = m.tocSel, 0, false
		}
		return false
	}
	page := m.pageHeight(height)
	total := len(m.chapters[m.ch].Lines())
	switch k.String() {
	case "esc", "q":
		return true
	case "t", "backspace":
		m.toc, m.tocSel = true, m.ch
	case "up", "k":
		m.scroll--
	case "down", "j":
		m.scroll++
	case "pgup":
		m.scroll -= page - 1
	case "pgdown", "space":
		m.scroll += page - 1
	case "home", "g":
		m.scroll = 0
	case "right", "l", "n", "tab":
		m.ch, m.scroll = (m.ch+1)%n, 0
	case "left", "h", "p", "shift+tab":
		m.ch, m.scroll = (m.ch+n-1)%n, 0
	}
	m.scroll = max(0, min(m.scroll, total-page))
	return false
}

func (m manualModel) render(width, height int) string {
	header := styleHeader.Width(width).MaxWidth(width).Render(styleBadge.Render("◢ STAR BRIDGE ◣") +
		styleHeader.Render("  SHIP'S MANUAL"))
	h := m.pageHeight(height)
	if m.toc {
		var lines []string
		for i, c := range m.chapters {
			label := fmt.Sprintf("%2d  %-36s manual %s", i+1, c.Title, c.Slug)
			if i == m.tocSel {
				lines = append(lines, styleSelected.Render(label))
			} else {
				lines = append(lines, styleItem.Render(label))
			}
		}
		return lipgloss.JoinVertical(lipgloss.Left, header,
			panel("CONTENTS", strings.Join(lines, "\n"), width, h+1),
			styleDim.Render(" ↑↓ select · ⏎ open · Esc close"))
	}
	c := m.chapters[m.ch]
	lines := c.Lines()
	end := min(len(lines), m.scroll+h)
	var b []string
	for _, l := range lines[m.scroll:end] {
		// Upper-case lines are section headings.
		if l != "" && l == strings.ToUpper(l) && strings.ContainsAny(l, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			b = append(b, styleTitle.Render(l))
		} else {
			b = append(b, base.Render(l))
		}
	}
	pos := ""
	if len(lines) > h {
		pos = fmt.Sprintf(" · %d–%d of %d", m.scroll+1, end, len(lines))
	}
	title := fmt.Sprintf("%d/%d %s%s", m.ch+1, len(m.chapters), strings.ToUpper(c.Title), pos)
	return lipgloss.JoinVertical(lipgloss.Left, header,
		panel(title, strings.Join(b, "\n"), width, h+1),
		styleDim.Render(" ↑↓ PgUp/PgDn scroll · ←→ chapter · t contents · Esc close"))
}
