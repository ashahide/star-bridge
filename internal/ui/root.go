package ui

import (
	"math/rand/v2"

	tea "charm.land/bubbletea/v2"

	"github.com/ashahide/star-bridge/internal/game"
)

type screen int

const (
	screenMenu screen = iota
	screenSetup
	screenBridge
	screenManual
)

// Root is the program's top-level model: it owns the current screen (menu,
// new-game setup, bridge or manual) and the game in progress, if any.
type Root struct {
	screen screen
	back   screen // where the manual returns to
	bridge *Model
	menu   menuModel
	setup  setupModel
	man    manualModel
	width  int
	height int
}

// NewRoot starts at the title menu.
func NewRoot() *Root {
	r := &Root{width: 100, height: 32}
	r.menu = newMenu(false)
	r.setup = newSetup()
	return r
}

// NewRootWithGame skips the menu and starts on the bridge (command-line
// --role/--seed). The menu is still available with Esc.
func NewRootWithGame(g *game.Game) *Root {
	r := NewRoot()
	r.startGame(g)
	return r
}

func (r *Root) startGame(g *game.Game) {
	r.bridge = New(g)
	r.bridge.width, r.bridge.height = r.width, r.height
	r.screen = screenBridge
}

// Init implements tea.Model.
func (r *Root) Init() tea.Cmd {
	if r.bridge != nil && r.bridge.streaming {
		return streamCmd()
	}
	return nil
}

// Update implements tea.Model.
func (r *Root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if ws, ok := msg.(tea.WindowSizeMsg); ok {
		r.width, r.height = ws.Width, ws.Height
		if r.bridge != nil {
			r.bridge.Update(ws)
		}
		return r, nil
	}
	if _, ok := msg.(streamTick); ok && r.bridge != nil {
		_, cmd := r.bridge.Update(msg)
		return r, cmd
	}
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return r, nil
	}
	if k.String() == "ctrl+c" {
		return r, tea.Quit
	}
	switch r.screen {
	case screenMenu:
		return r, r.menuKey(k)
	case screenSetup:
		switch r.setup.key(k) {
		case setupStart:
			seed := r.setup.seedValue()
			if seed == 0 {
				seed = rand.Uint64()
			}
			g, err := game.NewScenario(r.setup.scenario().Slug, r.setup.role(), seed)
			if err == nil {
				r.startGame(g)
				return r, streamCmd()
			}
		case setupBack:
			r.screen = screenMenu
		}
	case screenManual:
		if r.man.key(k, r.width, r.height) {
			r.screen = r.back
		}
	case screenBridge:
		_, cmd := r.bridge.Update(k)
		r.handleRequest()
		return r, cmd
	}
	return r, nil
}

// handleRequest switches screens when the bridge asks (Esc, menu, manual).
func (r *Root) handleRequest() {
	req := r.bridge.request
	r.bridge.request = ""
	switch {
	case req == "menu":
		r.menu = newMenu(true)
		r.screen = screenMenu
	case req == "manual":
		r.openManual("", screenBridge)
	case len(req) > 7 && req[:7] == "manual:":
		r.openManual(req[7:], screenBridge)
	}
}

func (r *Root) openManual(slug string, back screen) {
	r.man = newManual(slug)
	r.back = back
	r.screen = screenManual
}

func (r *Root) menuKey(k tea.KeyPressMsg) tea.Cmd {
	switch r.menu.key(k) {
	case "Resume":
		r.screen = screenBridge
	case "New game":
		r.setup = newSetup()
		r.screen = screenSetup
	case "Manual":
		r.openManual("", screenMenu)
	case "Quit":
		return tea.Quit
	case "back":
		if r.bridge != nil {
			r.screen = screenBridge
		}
	}
	return nil
}

// View implements tea.Model.
func (r *Root) View() tea.View {
	if r.screen == screenBridge {
		return r.bridge.View()
	}
	if r.width < minWidth || r.height < minHeight {
		return screenView("Console too small. Star Bridge needs at least 70x20.")
	}
	switch r.screen {
	case screenSetup:
		return screenView(r.setup.render(r.width, r.height))
	case screenManual:
		return screenView(r.man.render(r.width, r.height))
	default:
		return screenView(r.menu.render(r.width, r.height, r.bridge))
	}
}
