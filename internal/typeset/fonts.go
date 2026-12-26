package typeset

import (
	"fmt"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// Preference lists, best first. The first family installed on this machine wins.
var (
	// Body text and titles.
	serifFonts = []string{"Times New Roman", "Libertinus Serif", "Charter", "IBM Plex Serif", "Baskerville", "Athelas", "Palatino", "Georgia", "Times", "TeX Gyre Termes", "Liberation Serif", "DejaVu Serif"}
	// Code.
	monoFonts = []string{"IBM Plex Mono", "Menlo", "Inconsolata", "Consolas", "DejaVu Sans Mono", "Liberation Mono", "Courier New"}
)

// monoScale returns the fontspec Scale for a code font so it sits well beside text.
func monoScale(font string) string {
	if font == "IBM Plex Mono" {
		return "0.9"
	}
	return "MatchLowercase"
}

var (
	familiesOnce sync.Once
	families     map[string]bool
)

// installedFamilies lists the font families fontconfig knows, lower-cased, or
// nil when fc-list is unavailable.
func installedFamilies() map[string]bool {
	familiesOnce.Do(func() {
		out, err := exec.Command("fc-list", ":", "family").Output()
		if err != nil {
			return
		}
		families = map[string]bool{}
		for _, l := range strings.Split(string(out), "\n") {
			for _, fam := range strings.Split(l, ",") {
				families[strings.ToLower(strings.TrimSpace(fam))] = true
			}
		}
	})
	return families
}

// pickFont returns the first installed family of the list.
func pickFont(role string, list []string, have map[string]bool) (string, error) {
	if have == nil { // fc-list unavailable: take a font the system surely has
		return unverified(list, runtime.GOOS), nil
	}
	for _, f := range list {
		if have[strings.ToLower(f)] {
			return f, nil
		}
	}
	return "", fmt.Errorf("no %s font installed; looked for: %s", role, strings.Join(list, ", "))
}

// fontCoverage returns a predicate telling whether any style of a family has a glyph.
func fontCoverage(family string) func(rune) bool {
	out, err := exec.Command("fc-list", family, "charset").Output()
	if err != nil {
		return func(rune) bool { return true } // can't tell; assume covered
	}
	return charsetPredicate(string(out))
}

// charsetPredicate reads a charset as fontconfig writes it.
func charsetPredicate(out string) func(rune) bool {
	type span struct{ lo, hi rune }
	var spans []span
	for _, tok := range strings.Fields(out) {
		lo, hi, ok := strings.Cut(tok, "-")
		a, err1 := strconv.ParseInt(strings.TrimSuffix(lo, ":"), 16, 32)
		if err1 != nil {
			continue
		}
		b := a
		if ok {
			if v, err2 := strconv.ParseInt(hi, 16, 32); err2 == nil {
				b = v
			}
		}
		spans = append(spans, span{rune(a), rune(b)})
	}
	return func(r rune) bool {
		for _, s := range spans {
			if r >= s.lo && r <= s.hi {
				return true
			}
		}
		return false
	}
}

// pickFallbackMono returns the first installed monospace font (other than
// primary) that has every given rune, or "" if none does.
func pickFallbackMono(primary string, need map[rune]bool, have map[string]bool) string {
	for _, f := range monoFonts {
		if f == primary || (have != nil && !have[strings.ToLower(f)]) {
			continue
		}
		cov := fontCoverage(f)
		all := true
		for r := range need {
			if !cov(r) {
				all = false
				break
			}
		}
		if all {
			return f
		}
	}
	return ""
}

// systemFonts are present on a stock installation of each system.
var systemFonts = map[string][]string{
	"windows": {"Times New Roman", "Arial", "Consolas", "Courier New"},
	"darwin":  {"Times New Roman", "Helvetica Neue", "Menlo"},
	"linux":   {"Liberation Serif", "Liberation Sans", "Liberation Mono"},
}

// unverified picks from list when installed fonts can't be queried.
func unverified(list []string, goos string) string {
	for _, f := range list {
		for _, s := range systemFonts[goos] {
			if f == s {
				return f
			}
		}
	}
	return list[0]
}
