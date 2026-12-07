// Command starbridge is a terminal starship bridge simulator.
package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"runtime/debug"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/ui"
)

// version is set at release time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var (
		roleFlag    = flag.String("role", "captain", "role to play: "+strings.Join(game.RoleNames(), ", "))
		seed        = flag.Uint64("seed", 0, "scenario seed (0 = random)")
		scenario    = flag.String("scenario", game.Scenarios()[0].Slug, "scenario: "+scenarioNames())
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Star Bridge: command a starship from your terminal.\n\nUsage: starbridge [flags]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("starbridge", resolveVersion())
		return
	}
	role, err := game.ParseRole(*roleFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "starbridge:", err)
		os.Exit(2)
	}
	// --role or --seed jumps straight onto the bridge; otherwise the title
	// menu comes first.
	explicit := false
	flag.Visit(func(f *flag.Flag) {
		explicit = explicit || f.Name == "role" || f.Name == "seed" || f.Name == "scenario"
	})
	model := ui.NewRoot()
	if explicit {
		if *seed == 0 {
			*seed = rand.Uint64()
		}
		g, err := game.NewScenario(*scenario, role, *seed)
		if err != nil {
			fmt.Fprintln(os.Stderr, "starbridge:", err)
			os.Exit(2)
		}
		model = ui.NewRootWithGame(g)
	}

	if _, err := tea.NewProgram(model).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "starbridge:", err)
		os.Exit(1)
	}
}

func scenarioNames() string {
	var names []string
	for _, s := range game.Scenarios() {
		names = append(names, s.Slug)
	}
	return strings.Join(names, ", ")
}

// resolveVersion prefers the ldflags version, then the module version that
// `go install ...@vX.Y.Z` records in the binary.
func resolveVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}
