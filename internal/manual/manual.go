// Package manual is the in-game manual: hand-written chapters on how to
// play and how the ship works, each with worked examples, plus reference
// chapters generated from the game's own catalogues and the simulation's
// constants so the numbers always match the game.
package manual

import (
	"fmt"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// Chapter is one manual section.
type Chapter struct {
	Slug  string // short name for `manual <slug>`
	Title string
	Lines func() []string
}

// Chapters returns the manual in reading order.
func Chapters() []Chapter {
	out := []Chapter{
		text("quickstart", "Quick start", quickstart),
		text("walkthrough", "Walkthrough: your first Picket Duty", walkthrough),
		text("time", "Time, ticks and orders", timeText),
		{Slug: "missions", Title: "Missions and the enemy", Lines: missionsChapter},
		text("captain", "Commanding the ship", captainText),
		text("xo", "The XO and the forecast", xoText),
		text("links", "Standing links", linksText),
		{Slug: "objectives", Title: "Objectives, pipelines and links", Lines: objectivesChapter},
		text("reports", "Reading reports", reportsText),
		{Slug: "doctrine", Title: "Crew doctrine and postures", Lines: doctrineChapter},
	}
	for st := game.Helm; st < game.NumRoles; st++ {
		out = append(out, stationChapter(st))
	}
	out = append(out,
		text("heat", "Heat and running dark", heatText),
		text("power", "Power and the bus", powerText),
		text("motion", "Motion, fuel and turning", motionText),
		text("detection", "Signatures and detection", detectionText),
		text("tracks", "Tracks and uncertainty", tracksText),
		text("weapons", "Railguns", weaponsText),
		text("missiles", "Missiles, point defense and decoys", missilesText),
		text("jamming", "Jamming, EMCON and signal analysis", ewText),
		text("damage", "Damage and repair", damageText),
		text("orbits", "Gravity and orbits", orbitsText),
		text("console", "Using the console", consoleText),
		text("panes", "Panes", panesText),
		Chapter{Slug: "fleets", Title: "Reference: fleets", Lines: refFleets},
		Chapter{Slug: "ref-ship", Title: "Reference: ship specification", Lines: refShip},
		Chapter{Slug: "ref-physics", Title: "Reference: constants and formulas", Lines: refPhysics},
		Chapter{Slug: "ref-doctrine", Title: "Reference: doctrine metrics", Lines: refMetrics},
		text("glossary", "Glossary", glossary),
	)
	return out
}

// Find returns the chapter matching slug (or a unique prefix of it).
func Find(slug string) (Chapter, bool) {
	slug = strings.ToLower(slug)
	var match []Chapter
	for _, c := range Chapters() {
		if c.Slug == slug {
			return c, true
		}
		if strings.HasPrefix(c.Slug, slug) {
			match = append(match, c)
		}
	}
	if len(match) == 1 {
		return match[0], true
	}
	return Chapter{}, false
}

// Slugs lists chapter slugs in order.
func Slugs() []string {
	var out []string
	for _, c := range Chapters() {
		out = append(out, c.Slug)
	}
	return out
}

func text(slug, title, body string) Chapter {
	return Chapter{Slug: slug, Title: title, Lines: func() []string { return lines(body) }}
}

func lines(body string) []string { return strings.Split(strings.TrimSpace(body), "\n") }

func stationChapter(st game.Role) Chapter {
	return Chapter{
		Slug:  strings.ToLower(st.Short()),
		Title: "Station: " + st.String(),
		Lines: func() []string {
			out := lines(stationIntro[st])
			out = append(out, "", "REFERENCE")
			out = append(out, game.StationSheet(st, game.Neutral)...)
			out = append(out, "")
			return append(out, lines(stationExamples[st])...)
		},
	}
}

func missionsChapter() []string {
	out := []string{
		"Pick a mission from the New Game screen, or start one directly:",
		"  starbridge --scenario picket --role captain --seed 4417",
		"The same seed always gives the same encounter, so you can replay a",
		"fight you lost and try something different.",
	}
	for _, sc := range game.Scenarios() {
		out = append(out, "", fmt.Sprintf("%s  (--scenario %s, %d ticks)", sc.Title, sc.Slug, sc.TickLimit), sc.Summary, "")
		out = append(out, sc.Briefing...)
	}
	out = append(out, "")
	return append(out, lines(enemyText)...)
}

func objectivesChapter() []string {
	out := lines(objectivesText)
	for _, o := range game.Objectives() {
		out = append(out, "")
		out = append(out, game.ObjectiveLines(o, true)...)
	}
	out = append(out, "")
	return append(out, lines(objectivesExamples)...)
}

func doctrineChapter() []string {
	out := lines(doctrineText)
	for st := game.Helm; st < game.NumRoles; st++ {
		out = append(out, "", strings.ToUpper(st.String()))
		for i, p := range game.PosturesFor(st) {
			ls := game.PostureLines(st, p)
			if i == 0 {
				ls[0] += " (default)"
			}
			out = append(out, ls...)
		}
	}
	out = append(out, "", "SHIP-WIDE POSTURES (posture ship <name>, 2 ticks)")
	for _, p := range game.ShipPostures() {
		var set []string
		for r := game.Helm; r < game.NumRoles; r++ {
			set = append(set, strings.ToLower(r.Short())+" "+p.Set[r])
		}
		out = append(out, fmt.Sprintf("  %-11s %s", p.Name, p.Summary), "              "+strings.Join(set, ", "))
	}
	out = append(out, "")
	return append(out, lines(doctrineExamples)...)
}
