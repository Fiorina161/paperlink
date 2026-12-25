package typeset

import (
	"strings"
	"testing"
)

func TestFallbackChars(t *testing.T) {
	covered := func(r rune) bool { return r == 'é' }
	coverage := func(string) func(rune) bool { return func(r rune) bool { return r == '★' } }
	have := map[string]bool{"dejavu sans": true}
	got := fallbackChars("é ★★ 漢", covered, have, coverage)
	for _, want := range []string{`\newfontfamily\plsyma{DejaVu Sans}`, `\newunicodechar{★}{{\plsyma ★}}`} {
		if strings.Count(got, want) != 1 {
			t.Errorf("%q not once in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "é") || strings.Contains(got, "漢") {
		t.Errorf("unexpected character in:\n%s", got)
	}
	if got := fallbackChars("é plain", covered, have, coverage); got != "" {
		t.Errorf("nothing to replace, got:\n%s", got)
	}
}
