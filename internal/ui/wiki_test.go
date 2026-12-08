package ui

// Wiki generator. The GitHub wiki is the game's own menu, New game screen
// and manual, copied directly, so it never drifts from the game. It only
// runs when asked:
//
//	make wiki   (STARBRIDGE_WIKI=<wiki checkout> go test ./internal/ui -run TestWiki)

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ashahide/star-bridge/internal/game"
	"github.com/ashahide/star-bridge/internal/manual"
)

const (
	repoURL  = "https://github.com/ashahide/star-bridge"
	assetURL = repoURL + "/raw/main/docs/assets/"
)

func TestWiki(t *testing.T) {
	dir := os.Getenv("STARBRIDGE_WIKI")
	if dir == "" {
		t.Skip("set STARBRIDGE_WIKI=<dir> to write the wiki")
	}
	chapters := manual.Chapters()
	pages := map[string]string{
		"Home":     wikiHome(chapters),
		"_Sidebar": wikiSidebar(chapters),
		"_Footer":  wikiFooter(),
	}
	for i, c := range chapters {
		pages[pageName(c.Title)] = wikiChapter(c, i, chapters)
	}
	for name, body := range pages {
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("wrote %d pages to %s", len(pages), dir)
}

var unsafePage = regexp.MustCompile(`[^A-Za-z0-9 ()&+-]+`)

// pageName is the wiki page (file) name for a chapter title.
func pageName(title string) string {
	s := strings.ReplaceAll(title, ": ", " - ")
	s = unsafePage.ReplaceAllString(s, "")
	return strings.ReplaceAll(strings.Join(strings.Fields(s), " "), " ", "-")
}

func pageLink(c manual.Chapter) string {
	return fmt.Sprintf("[%s](%s)", c.Title, pageName(c.Title))
}

// plain renders a screen and strips its colors, keeping the layout.
func plain(s string) string {
	var out []string
	for _, l := range strings.Split(ansi.Strip(s), "\n") {
		out = append(out, strings.TrimRight(l, " "))
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

func wikiHome(chapters []manual.Chapter) string {
	var b strings.Builder
	fmt.Fprintf(&b, "![Star Bridge](%sbanner.svg)\n\n", assetURL)
	b.WriteString("Welcome aboard. This wiki is the game's own **menu**, **New game** screen and **manual**, copied directly from the game, so it always says exactly what the game says. In the game, the same pages are one keypress away: `manual` at the prompt, or **Manual** from the menu.\n\n")
	b.WriteString("> [!TIP]\n> New here? Read [Quick start](" + pageName(chapters[0].Title) + "), then play the [Walkthrough](" + pageName(chapters[1].Title) + ") alongside the game.\n\n")

	b.WriteString("## ◆ The menu\n\n")
	b.WriteString("What you see when you run `starbridge`:\n\n```text\n")
	r := NewRoot()
	r.width, r.height = 100, 26
	b.WriteString(plain(r.View().Content))
	b.WriteString("\n```\n\n")
	b.WriteString("| Item | What it does |\n|---|---|\n")
	b.WriteString("| **Resume** | Back to the bridge (only during a game) |\n")
	b.WriteString("| **New game** | Pick a scenario, a role and a seed, then take the bridge |\n")
	b.WriteString("| **Manual** | The ship's manual: every chapter below |\n")
	b.WriteString("| **Quit** | Leave the game |\n\n")
	b.WriteString("Keys: `↑↓` select · `⏎` choose · first letter jumps (`n`, `m`, `q`) · `Esc` back · `Ctrl+C` quit. During a game, `Esc` or `menu` opens it.\n\n")

	b.WriteString("## ◆ New game\n\n```text\n")
	b.WriteString(plain(newSetup().render(100, 24)))
	b.WriteString("\n```\n\n### Scenarios\n\n")
	for _, s := range game.Scenarios() {
		fmt.Fprintf(&b, "#### %s · `--scenario %s`\n\n%s Time limit: %d ticks.\n\n", s.Title, s.Slug, s.Summary, s.TickLimit)
		if len(s.Briefing) > 0 {
			// The briefing as prose, with its Win/Lose lines kept apart.
			var para []string
			for _, l := range s.Briefing {
				if strings.HasPrefix(l, "Win:") || strings.HasPrefix(l, "Lose:") {
					if len(para) > 0 {
						b.WriteString("> " + strings.Join(para, " ") + "\n>\n")
						para = nil
					}
					w, rest, _ := strings.Cut(l, ":")
					b.WriteString("> **" + w + ":**" + rest + "<br>\n")
					continue
				}
				para = append(para, strings.TrimSpace(l))
			}
			if len(para) > 0 {
				b.WriteString("> " + strings.Join(para, " ") + "\n")
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("### Roles\n\n| Role | `--role` | |\n|---|---|---|\n")
	for r := game.Captain; r < game.NumRoles; r++ {
		fmt.Fprintf(&b, "| **%s** | `%s` | %s |\n", r, strings.ToLower(r.Short()), roleBlurb[r])
	}
	b.WriteString("\n**Seed:** same seed, same encounter. Leave it empty for a random one, or pass `--seed 4417`.\n\n")

	b.WriteString("## ◆ The manual\n\n")
	b.WriteString("| # | Chapter | In game |\n|---|---|---|\n")
	for i, c := range chapters {
		fmt.Fprintf(&b, "| %d | %s | `manual %s` |\n", i+1, pageLink(c), c.Slug)
	}
	b.WriteString("\n")
	return b.String()
}

// Sidebar groups, by chapter slug prefix or name.
var sidebarGroups = []struct {
	Title string
	Slugs []string
}{
	{"🚀 Start here", []string{"quickstart", "walkthrough", "time", "missions"}},
	{"⭐ Command", []string{"captain", "xo", "links", "objectives", "reports", "doctrine"}},
	{"🎛 Stations", []string{"helm", "tac", "eng", "sens", "ew"}},
	{"⚛ The physics", []string{"heat", "power", "motion", "detection", "tracks", "weapons", "missiles", "jamming", "damage", "orbits"}},
	{"⌨ The console", []string{"console", "panes"}},
	{"📖 Reference", []string{"ref-ship", "ref-physics", "ref-doctrine", "glossary"}},
}

func wikiSidebar(chapters []manual.Chapter) string {
	bySlug := map[string]manual.Chapter{}
	for _, c := range chapters {
		bySlug[c.Slug] = c
	}
	var b strings.Builder
	b.WriteString("**[◢ STAR BRIDGE ◣](Home)**\n\n")
	placed := map[string]bool{}
	for _, g := range sidebarGroups {
		fmt.Fprintf(&b, "**%s**\n", g.Title)
		for _, s := range g.Slugs {
			if c, ok := bySlug[s]; ok {
				fmt.Fprintf(&b, "- %s\n", pageLink(c))
				placed[s] = true
			}
		}
		b.WriteString("\n")
	}
	var rest []string
	for _, c := range chapters {
		if !placed[c.Slug] {
			rest = append(rest, "- "+pageLink(c))
		}
	}
	if len(rest) > 0 {
		b.WriteString("**More**\n" + strings.Join(rest, "\n") + "\n")
	}
	return b.String()
}

func wikiFooter() string {
	return fmt.Sprintf("◆ Generated from the game's own text (`make wiki`); edits here are overwritten. · [Repository](%s) · [Design document](%s/blob/main/docs/DESIGN.md) · [Legal](%s/blob/main/LEGAL.md)\n", repoURL, repoURL, repoURL)
}

func isHeading(l string) bool {
	return l != "" && l == strings.ToUpper(l) && strings.ContainsAny(l, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")
}

// wikiChapter copies a chapter, converted from the manual's plain-text
// conventions to Markdown (wikimd_test.go).
func wikiChapter(c manual.Chapter, i int, all []manual.Chapter) string {
	var b strings.Builder
	fmt.Fprintf(&b, "> **Chapter %d of %d** · in game: `manual %s`\n\n", i+1, len(all), c.Slug)
	b.WriteString(toMarkdown(c.Lines()))
	nav := []string{}
	if i > 0 {
		nav = append(nav, "← "+pageLink(all[i-1]))
	}
	nav = append(nav, "[Contents](Home#-the-manual)")
	if i+1 < len(all) {
		nav = append(nav, pageLink(all[i+1])+" →")
	}
	b.WriteString("---\n\n" + strings.Join(nav, " · ") + "\n")
	return b.String()
}
