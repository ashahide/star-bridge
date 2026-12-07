package manual

import (
	"strings"
	"testing"
	"unicode/utf8"
)

var generated = map[string]bool{"doctrine": true, "helm": true, "tac": true, "eng": true, "sens": true, "ew": true, "ref-doctrine": true, "objectives": true}

func TestChapters(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range Chapters() {
		if seen[c.Slug] {
			t.Errorf("duplicate slug %s", c.Slug)
		}
		seen[c.Slug] = true
		ls := c.Lines()
		if len(ls) < 5 {
			t.Errorf("%s: only %d lines", c.Slug, len(ls))
		}
		for _, l := range ls {
			// Hand-written text fits 80 columns; generated tables wrap in the reader.
			if n := utf8.RuneCountInString(l); n > 80 && !generated[c.Slug] {
				t.Errorf("%s: line too wide (%d): %q", c.Slug, n, l)
			}
		}
		body := strings.Join(ls, "\n")
		if !strings.HasPrefix(c.Slug, "ref-") && c.Slug != "glossary" && c.Slug != "walkthrough" && !strings.Contains(body, "EXAMPLES") {
			t.Errorf("%s has no EXAMPLES section", c.Slug)
		}
	}
	if c, ok := Find("ref-s"); !ok || c.Slug != "ref-ship" {
		t.Error("prefix lookup")
	}
}
