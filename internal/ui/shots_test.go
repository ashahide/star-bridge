package ui

// Screenshot generator for the README and wiki. It renders real game
// screens and converts their ANSI colors to SVG, so the images always show
// the game as it is. It only runs when asked:
//
//	make screenshots   (STARBRIDGE_SHOTS=docs/assets go test ./internal/ui -run TestScreenshots)

import (
	"fmt"
	"html"
	"image/color"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/ashahide/star-bridge/internal/game"
)

func TestScreenshots(t *testing.T) {
	dir := os.Getenv("STARBRIDGE_SHOTS")
	if dir == "" {
		t.Skip("set STARBRIDGE_SHOTS=<dir> to write screenshots")
	}
	shots := map[string]func() (string, string){
		"title": func() (string, string) {
			r := NewRoot()
			r.width, r.height = 100, 30
			return r.View().Content, "starbridge"
		},
		"new-game": func() (string, string) {
			return newSetup().render(100, 30), "starbridge · new game"
		},
		"bridge": func() (string, string) {
			b := bridgeAt(150, 40, "1", "x", "1", "x", "x", "x", "x")
			return b.render(), "starbridge --role capt --seed 3"
		},
		"victory": func() (string, string) {
			b := bridgeAt(160, 44, "1", "x", "1", "pane 1 show map", "pane 2 xo", "x", "x", "x", "x", "x", "x")
			return b.render(), "starbridge --role capt --seed 3"
		},
		"station": func() (string, string) {
			g, _ := game.NewScenario("picket", game.Engineering, 3)
			b := New(g)
			b.width, b.height = 140, 34
			b.shell.TextSpeed = 0
			for _, c := range []string{"pane 1 show thermal", "x", "reactor 70", "x"} {
				b.input.Set(c)
				b.submit()
			}
			b.finishStream()
			return b.render(), "starbridge --role eng --seed 3"
		},
		"manual": func() (string, string) {
			m := newManual("xo")
			return m.render(100, 34), "starbridge · manual xo"
		},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, f := range shots {
		content, title := f()
		path := filepath.Join(dir, name+".svg")
		if err := os.WriteFile(path, []byte(ansiToSVG(content, title)), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s", path)
	}
}

func bridgeAt(w, h int, cmds ...string) *Model {
	g, _ := game.NewScenario("picket", game.Captain, 3)
	b := New(g)
	b.width, b.height = w, h
	b.shell.TextSpeed = 0
	for _, c := range cmds {
		b.input.Set(c)
		b.submit()
	}
	b.finishStream()
	return b
}

// cell is one character with its colors.
type cell struct {
	r          string
	fg, bg     string
	bold       bool
	underlined bool
}

type sgr struct {
	fg, bg           string
	bold, rev, under bool
	faint            bool
}

var basic = []string{"#0a0f1e", "#ff6e6e", "#8bd17c", "#e0af68", "#5fd7ff", "#c49cff", "#5fd7ff", "#c8d3f5"}

func (s *sgr) apply(params string) {
	if params == "" {
		*s = sgr{}
		return
	}
	p := strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' })
	for i := 0; i < len(p); i++ {
		n, _ := strconv.Atoi(p[i])
		switch {
		case n == 0:
			*s = sgr{}
		case n == 1:
			s.bold = true
		case n == 2:
			s.faint = true
		case n == 4:
			s.under = true
		case n == 7:
			s.rev = true
		case n == 22:
			s.bold, s.faint = false, false
		case n == 24:
			s.under = false
		case n == 27:
			s.rev = false
		case n == 39:
			s.fg = ""
		case n == 49:
			s.bg = ""
		case n >= 30 && n <= 37:
			s.fg = basic[n-30]
		case n >= 90 && n <= 97:
			s.fg = basic[n-90]
		case n >= 40 && n <= 47:
			s.bg = basic[n-40]
		case (n == 38 || n == 48) && i+1 < len(p):
			var col string
			if p[i+1] == "2" && i+4 < len(p) {
				r, _ := strconv.Atoi(p[i+2])
				g, _ := strconv.Atoi(p[i+3])
				b, _ := strconv.Atoi(p[i+4])
				col = fmt.Sprintf("#%02x%02x%02x", r, g, b)
				i += 4
			} else if p[i+1] == "5" && i+2 < len(p) {
				k, _ := strconv.Atoi(p[i+2])
				col = basic[k%8]
				i += 2
			}
			if n == 38 {
				s.fg = col
			} else {
				s.bg = col
			}
		}
	}
}

// parseANSI turns rendered text into rows of cells.
func parseANSI(s string) [][]cell {
	var rows [][]cell
	var row []cell
	var st sgr
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n':
			rows = append(rows, row)
			row = nil
			i++
		case c == 0x1b && i+1 < len(s) && s[i+1] == '[':
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			if j < len(s) && s[j] == 'm' {
				st.apply(s[i+2 : j])
			}
			i = j + 1
		case c == 0x1b && i+1 < len(s) && s[i+1] == ']': // OSC: skip to BEL or ST
			j := i + 2
			for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
				j++
			}
			if j < len(s) && s[j] == 0x1b {
				j++
			}
			i = j + 1
		default:
			r, size := decodeRune(s[i:])
			i += size
			fg, bg := st.fg, st.bg
			if fg == "" {
				fg = hex(colFg)
			}
			if st.rev {
				if bg == "" {
					bg = hex(colBg)
				}
				fg, bg = bg, fg
			}
			cl := cell{r: r, fg: fg, bg: bg, bold: st.bold, underlined: st.under}
			row = append(row, cl)
			if ansi.StringWidth(r) == 2 {
				row = append(row, cell{r: "", fg: fg, bg: bg})
			}
		}
	}
	return append(rows, row)
}

func decodeRune(s string) (string, int) {
	for n := 1; n <= 4 && n <= len(s); n++ {
		if r := s[:n]; strings.ToValidUTF8(r, "") == r && len([]rune(r)) == 1 {
			return r, n
		}
	}
	return s[:1], 1
}

// ansiToSVG draws the screen inside a terminal window frame.
func ansiToSVG(content, title string) string {
	const (
		cw, ch  = 8.4, 17.0 // cell size at font-size 14
		pad     = 16.0
		barH    = 30.0
		fontCSS = `ui-monospace, "JetBrains Mono", "Cascadia Mono", "DejaVu Sans Mono", Menlo, Consolas, monospace`
	)
	rows := parseANSI(content)
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	w := float64(cols)*cw + 2*pad
	h := float64(len(rows))*ch + 2*pad + barH
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s">`+"\n", w, h, w, h, html.EscapeString(title))
	fmt.Fprintf(&b, `<style>text{font-family:%s;font-size:14px;white-space:pre;dominant-baseline:text-before-edge}</style>`+"\n", html.EscapeString(fontCSS))
	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" rx="10" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n", w, h, hex(colBg), hex(colFrame))
	fmt.Fprintf(&b, `<path d="M0 10a10 10 0 0 1 10-10h%.0fa10 10 0 0 1 10 10v%.0fh-%.0fz" fill="%s"/>`+"\n", w-20, barH-10, w, hex(colHeaderBg))
	for i, c := range []string{"#ff6e6e", "#ffb454", "#8bd17c"} {
		fmt.Fprintf(&b, `<circle cx="%d" cy="15" r="6" fill="%s"/>`+"\n", 20+i*20, c)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="7" fill="%s" text-anchor="middle">%s</text>`+"\n", w/2, hex(colDim), html.EscapeString(title))
	for y, row := range rows {
		ty := barH + pad + float64(y)*ch
		// Backgrounds, merged into runs.
		for x := 0; x < len(row); {
			bg := row[x].bg
			j := x
			for j < len(row) && row[j].bg == bg {
				j++
			}
			if bg != "" && bg != hex(colBg) {
				fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`+"\n", pad+float64(x)*cw, ty, float64(j-x)*cw+0.5, ch+0.5, bg)
			}
			x = j
		}
		// Text, in runs of one style; each run is pinned to its columns.
		for x := 0; x < len(row); {
			c := row[x]
			j := x
			var txt strings.Builder
			for j < len(row) && row[j].fg == c.fg && row[j].bold == c.bold && row[j].underlined == c.underlined {
				txt.WriteString(row[j].r)
				j++
			}
			s := txt.String()
			// Pin only the visible part, so spaces never shift glyphs.
			lead := len(s) - len(strings.TrimLeft(s, " "))
			s = strings.TrimRight(strings.TrimLeft(s, " "), " ")
			x0 := x + lead
			if s != "" {
				attrs := ""
				if c.bold {
					attrs += ` font-weight="bold"`
				}
				if c.underlined {
					attrs += ` text-decoration="underline"`
				}
				n := ansi.StringWidth(s)
				fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="%s" textLength="%.1f" lengthAdjust="spacingAndGlyphs" xml:space="preserve"%s>%s</text>`+"\n",
					pad+float64(x0)*cw, ty, c.fg, float64(n)*cw, attrs, html.EscapeString(s))
			}
			x = j
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

func hex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)
}
