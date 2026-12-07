package ui

import "charm.land/lipgloss/v2"

// Palette. Status colors follow design §7.8: nominal / caution / warning /
// critical. Keep all colors here so themes are a one-file change.
var (
	colFg       = lipgloss.Color("#c0caf5")
	colDim      = lipgloss.Color("#565f89")
	colAccent   = lipgloss.Color("#7dcfff")
	colNominal  = lipgloss.Color("#9ece6a")
	colCaution  = lipgloss.Color("#e0af68")
	colCritical = lipgloss.Color("#f7768e")
	colHeaderBg = lipgloss.Color("#1f2335")
)

var (
	styleHeader   = lipgloss.NewStyle().Foreground(colAccent).Background(colHeaderBg).Bold(true)
	stylePanel    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(colDim).Padding(0, 1)
	styleTitle    = lipgloss.NewStyle().Foreground(colAccent).Bold(true)
	styleDim      = lipgloss.NewStyle().Foreground(colDim)
	styleInfo     = lipgloss.NewStyle().Foreground(colFg)
	styleEcho     = lipgloss.NewStyle().Foreground(colAccent)
	styleError    = lipgloss.NewStyle().Foreground(colCritical)
	styleEvent    = lipgloss.NewStyle().Foreground(colCaution)
	styleLog      = lipgloss.NewStyle().Foreground(colNominal)
	styleCritical = lipgloss.NewStyle().Foreground(colCritical).Bold(true).Reverse(true)
	stylePrompt   = lipgloss.NewStyle().Foreground(colNominal).Bold(true)
	styleCursor   = lipgloss.NewStyle().Reverse(true)
)
