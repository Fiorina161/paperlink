package typeset

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// symbolFonts are tried, in order, for a character the text font lacks.
var symbolFonts = []string{"Apple Symbols", "Segoe UI Symbol", "DejaVu Sans", "Noto Sans Symbols", "Noto Sans Symbols2", "Arial Unicode MS", "Menlo", "Noto Emoji"}

// fallbackChars returns the LaTeX preamble that takes each character of text the
// text font lacks from another installed font, or "" when none is needed or
// found. A character no font has is left for XeLaTeX to report.
func fallbackChars(text string, covered func(rune) bool, have map[string]bool, coverage func(string) func(rune) bool) string {
	missing := map[rune]bool{}
	for _, r := range text {
		if r > 0x7f && unicode.IsGraphic(r) && !unicode.IsSpace(r) && !unicode.IsMark(r) && !covered(r) {
			missing[r] = true
		}
	}
	var runes []rune
	for r := range missing {
		runes = append(runes, r)
	}
	slices.Sort(runes)

	var fonts, chars strings.Builder
	covers := map[string]func(rune) bool{}
	used := map[string]string{} // family to its LaTeX command
	for _, r := range runes {
		for _, f := range symbolFonts {
			if !have[strings.ToLower(f)] {
				continue
			}
			if covers[f] == nil {
				covers[f] = coverage(f)
			}
			if !covers[f](r) {
				continue
			}
			if used[f] == "" {
				used[f] = `\plsym` + string(rune('a'+len(used)))
				fmt.Fprintf(&fonts, "\\newfontfamily%s{%s}\n", used[f], f)
			}
			fmt.Fprintf(&chars, "\\newunicodechar{%c}{{%s %c}}\n", r, used[f], r)
			break
		}
	}
	if chars.Len() == 0 {
		return ""
	}
	return "\n\\usepackage{newunicodechar}\n" + fonts.String() + chars.String()
}
