package ui

import "charm.land/lipgloss/v2"

// Bridge console theme. The view sets the terminal background to colBg and
// every screen is framed, so the game reads as a ship's console rather than
// the system terminal. Status colors follow design §7.8: nominal / caution /
// warning / critical. Keep all colors here so themes are a one-file change.
var (
	colBg       = lipgloss.Color("#0a0f1e") // console background
	colFg       = lipgloss.Color("#c8d3f5")
	colDim      = lipgloss.Color("#4f5b85")
	colFrame    = lipgloss.Color("#2f6f8f")
	colAccent   = lipgloss.Color("#5fd7ff")
	colAmber    = lipgloss.Color("#ffb454")
	colNominal  = lipgloss.Color("#8bd17c")
	colCaution  = lipgloss.Color("#e0af68")
	colCritical = lipgloss.Color("#ff6e6e")
	colHeaderBg = lipgloss.Color("#13203d")
	colChanged  = lipgloss.Color("#1f3358") // lines that changed since the last command
)

var (
	base = lipgloss.NewStyle().Foreground(colFg)

	styleHeader = lipgloss.NewStyle().Foreground(colAccent).Background(colHeaderBg).Bold(true)
	styleBadge  = lipgloss.NewStyle().Foreground(colBg).Background(colAccent).Bold(true).Padding(0, 1)
	stylePanel  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colFrame).Padding(0, 1)
	styleTitle  = lipgloss.NewStyle().Foreground(colAmber).Bold(true)
	styleFrame  = lipgloss.NewStyle().Foreground(colFrame)
	styleDim    = lipgloss.NewStyle().Foreground(colDim)
	styleInfo   = lipgloss.NewStyle().Foreground(colFg)
	styleEcho   = lipgloss.NewStyle().Foreground(colAccent)
	styleError  = lipgloss.NewStyle().Foreground(colCritical)
	styleEvent  = lipgloss.NewStyle().Foreground(colCaution)
	styleLog    = lipgloss.NewStyle().Foreground(colNominal)
	stylePrompt = lipgloss.NewStyle().Foreground(colAmber).Bold(true)
	styleCursor = lipgloss.NewStyle().Foreground(colBg).Background(colAmber)

	styleCritical = lipgloss.NewStyle().Foreground(colCritical).Bold(true).Reverse(true)

	// Menu and manual.
	styleLogo     = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleSelected = lipgloss.NewStyle().Foreground(colBg).Background(colAmber).Bold(true).Padding(0, 1)
	styleItem     = lipgloss.NewStyle().Foreground(colFg).Padding(0, 1)
)

// alertStyle colors the alert badge by condition.
func alertStyle(cond string) lipgloss.Style {
	switch cond {
	case "GREEN":
		return styleBadge.Background(colNominal)
	case "YELLOW":
		return styleBadge.Background(colCaution)
	case "RED":
		return styleBadge.Background(colCritical)
	}
	return styleBadge
}
