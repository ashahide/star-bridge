package ui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ashahide/star-bridge/internal/game"
)

const logo = `
 ███████╗████████╗ █████╗ ██████╗     ██████╗ ██████╗ ██╗██████╗  ██████╗ ███████╗
 ██╔════╝╚══██╔══╝██╔══██╗██╔══██╗    ██╔══██╗██╔══██╗██║██╔══██╗██╔════╝ ██╔════╝
 ███████╗   ██║   ███████║██████╔╝    ██████╔╝██████╔╝██║██║  ██║██║  ███╗█████╗
 ╚════██║   ██║   ██╔══██║██╔══██╗    ██╔══██╗██╔══██╗██║██║  ██║██║   ██║██╔══╝
 ███████║   ██║   ██║  ██║██║  ██║    ██████╔╝██║  ██║██║██████╔╝╚██████╔╝███████╗
 ╚══════╝   ╚═╝   ╚═╝  ╚═╝╚═╝  ╚═╝    ╚═════╝ ╚═╝  ╚═╝╚═╝╚═════╝  ╚═════╝ ╚══════╝`

const smallLogo = "◢◤ S T A R   B R I D G E ◥◣"

// menuModel is the title / pause menu.
type menuModel struct {
	items []string
	sel   int
}

func newMenu(inGame bool) menuModel {
	if inGame {
		return menuModel{items: []string{"Resume", "New game", "Manual", "Quit"}}
	}
	return menuModel{items: []string{"New game", "Manual", "Quit"}}
}

// key returns the chosen item, "back" for Esc, or "".
func (m *menuModel) key(k tea.KeyPressMsg) string {
	switch k.String() {
	case "up", "k", "shift+tab":
		m.sel = (m.sel + len(m.items) - 1) % len(m.items)
	case "down", "j", "tab":
		m.sel = (m.sel + 1) % len(m.items)
	case "enter", "space":
		return m.items[m.sel]
	case "esc":
		return "back"
	case "q":
		return "Quit"
	default:
		// First letter selects: r, n, m.
		for i, it := range m.items {
			if k.Text != "" && strings.EqualFold(k.Text, it[:1]) {
				m.sel = i
				return it
			}
		}
	}
	return ""
}

func renderLogo(width int) string {
	if width >= 90 {
		return styleLogo.Render(strings.TrimPrefix(logo, "\n"))
	}
	return styleLogo.Render(smallLogo)
}

func (m menuModel) render(width, height int, bridge *Model) string {
	var items []string
	for i, it := range m.items {
		label := fmt.Sprintf("%-12s", it)
		if i == m.sel {
			items = append(items, styleSelected.Render("▶ "+label))
		} else {
			items = append(items, styleItem.Render("  "+label))
		}
	}
	sub := "A starship bridge in your terminal. Every order costs time."
	if bridge != nil {
		g := bridge.game
		sub = fmt.Sprintf("PAUSED · %s · %s · %s · T+%03d/%03d", g.ShipName, g.Scenario, g.Role, g.Tick, g.TickLimit)
	}
	box := stylePanel.Padding(1, 4).Render(strings.Join(items, "\n"))
	body := lipgloss.JoinVertical(lipgloss.Center,
		renderLogo(width), "",
		styleTitle.Render(sub), "",
		box, "",
		styleDim.Render("↑↓ select · ⏎ choose · Esc back · Ctrl+C quit"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, body)
}

// setupModel is the new-game screen: choose a role and an optional seed.
type setupModel struct {
	scenIdx int
	roleIdx int
	field   int // 0 scenario, 1 role, 2 seed, 3 start
	seed    string
}

const (
	fieldScenario = iota
	fieldRole
	fieldSeed
	fieldStart
	numFields
)

type setupResult int

const (
	setupNone setupResult = iota
	setupStart
	setupBack
)

var roleBlurb = map[game.Role]string{
	game.Captain:     "Command through your officers. Reports and questions only; you never see a console.",
	game.Helm:        "Fly the ship: heading, throttle, evasive jinks, orbits. Δv is life.",
	game.Tactical:    "Turn tracks into firing solutions: railgun, missiles, point defense.",
	game.Engineering: "Reactor, power and heat. Keep the ship cool enough to live.",
	game.Sensors:     "Find the enemy and keep the track: passive listening or loud radar.",
	game.EW:          "Who sees whom: jamming, EMCON, decoys and signal analysis.",
}

func newSetup() setupModel { return setupModel{field: fieldStart} }

func (s setupModel) role() game.Role { return game.Role(s.roleIdx) }

func (s setupModel) scenario() *game.Scenario { return game.Scenarios()[s.scenIdx] }

func (s setupModel) seedValue() uint64 {
	v, _ := strconv.ParseUint(s.seed, 10, 64)
	return v
}

func (s *setupModel) key(k tea.KeyPressMsg) setupResult {
	n, ns := int(game.NumRoles), len(game.Scenarios())
	switch k.String() {
	case "esc":
		return setupBack
	case "up", "shift+tab":
		s.field = (s.field + numFields - 1) % numFields
	case "down", "tab":
		s.field = (s.field + 1) % numFields
	case "left":
		switch s.field {
		case fieldRole:
			s.roleIdx = (s.roleIdx + n - 1) % n
		case fieldScenario:
			s.scenIdx = (s.scenIdx + ns - 1) % ns
		}
	case "right":
		switch s.field {
		case fieldRole:
			s.roleIdx = (s.roleIdx + 1) % n
		case fieldScenario:
			s.scenIdx = (s.scenIdx + 1) % ns
		}
	case "backspace":
		if s.field == fieldSeed && s.seed != "" {
			s.seed = s.seed[:len(s.seed)-1]
		}
	case "enter":
		if s.field == fieldStart || s.field == fieldSeed {
			return setupStart
		}
		s.field = fieldStart
	default:
		if s.field == fieldSeed && len(k.Text) == 1 && k.Text[0] >= '0' && k.Text[0] <= '9' && len(s.seed) < 18 {
			s.seed += k.Text
		}
	}
	return setupNone
}

func (s setupModel) render(width, height int) string {
	field := func(i int, label, value string) string {
		l := styleDim.Render(fmt.Sprintf("%-10s", label))
		if s.field == i {
			return styleTitle.Render("▶ ") + l + styleSelected.Render(value)
		}
		return "  " + l + styleItem.Render(value)
	}
	seed := s.seed
	if seed == "" {
		seed = "random"
	}
	if s.field == fieldSeed {
		seed = s.seed + "▏"
	}
	start := styleItem.Render("[ Take the bridge ]")
	if s.field == fieldStart {
		start = styleSelected.Render("[ Take the bridge ]")
	}
	boxW := min(width-4, 96)
	wrap := func(text string, st func(...string) string) []string {
		var out []string
		for _, l := range strings.Split(lipgloss.NewStyle().Width(boxW-18).Render(text), "\n") {
			out = append(out, "            "+st(l))
		}
		return out
	}
	lines := []string{field(fieldScenario, "Scenario", "◀ "+s.scenario().Title+" ▶")}
	lines = append(lines, wrap(s.scenario().Summary, base.Render)...)
	lines = append(lines, "", field(fieldRole, "Role", "◀ "+s.role().String()+" ▶"))
	lines = append(lines, wrap(roleBlurb[s.role()], base.Render)...)
	lines = append(lines, "", field(fieldSeed, "Seed", seed))
	lines = append(lines, wrap("Same seed, same encounter. Leave empty for random.", styleDim.Render)...)
	lines = append(lines, "", "  "+start)
	box := panel("NEW GAME", strings.Join(lines, "\n"), boxW, len(lines))
	body := lipgloss.JoinVertical(lipgloss.Center,
		styleLogo.Render(smallLogo), "", box, "",
		styleDim.Render("↑↓ field · ←→ change · digits for seed · ⏎ start · Esc back"))
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, body)
}
