package typeset

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

type style int

const (
	plain style = iota
	bold
	italic
	boldItalic
)

// Unicode "Mathematical Alphanumeric Symbols" (the fake bold/italic used on
// social networks). IBM Plex has no glyphs for them, so they are mapped back
// to ASCII and re-expressed as Markdown emphasis.
var mathBlocks = []struct {
	start rune
	st    style
}{
	{0x1D400, bold}, {0x1D434, italic}, {0x1D468, boldItalic},
	{0x1D49C, plain}, {0x1D4D0, bold}, {0x1D504, plain}, {0x1D538, plain},
	{0x1D56C, bold}, {0x1D5A0, plain}, {0x1D5D4, bold}, {0x1D608, italic},
	{0x1D63C, boldItalic}, {0x1D670, plain},
}

var mathDigits = []struct {
	start rune
	st    style
}{{0x1D7CE, bold}, {0x1D7D8, plain}, {0x1D7E2, plain}, {0x1D7EC, bold}, {0x1D7F6, plain}}

// unmath returns the plain rune and style for a mathematical alphanumeric rune.
func unmath(r rune) (rune, style, bool) {
	if r == 0x210E { // PLANCK CONSTANT, the italic h
		return 'h', italic, true
	}
	if r >= 0x1D400 && r <= 0x1D7FF {
		for _, b := range mathDigits {
			if r >= b.start && r < b.start+10 {
				return '0' + (r - b.start), b.st, true
			}
		}
		for _, b := range mathBlocks {
			if r >= b.start && r < b.start+52 {
				i := r - b.start
				if i < 26 {
					return 'A' + i, b.st, true
				}
				return 'a' + (i - 26), b.st, true
			}
		}
	}
	return 0, plain, false
}

func isNeutral(r rune) bool {
	return r == ' ' || r == ' ' || (r >= 0x300 && r <= 0x36F) ||
		strings.ContainsRune("’'‘“”\".,;:!?…()-–—/", r)
}

func wrap(s string, st style) string {
	switch st {
	case bold:
		return "**" + s + "**"
	case italic:
		return "*" + s + "*"
	case boldItalic:
		return "***" + s + "***"
	}
	return s
}

// demath converts styled math letters to Markdown emphasis. A span continues
// across spaces and punctuation as long as more letters of the same style follow.
func demath(in string) string {
	rs := []rune(in)
	var out strings.Builder
	for i := 0; i < len(rs); {
		_, st, ok := unmath(rs[i])
		if !ok || st == plain {
			if ok {
				p, _, _ := unmath(rs[i])
				out.WriteRune(p)
			} else {
				out.WriteRune(rs[i])
			}
			i++
			continue
		}
		var span strings.Builder
		end := i // exclusive end of the span's last styled rune (+ its combining marks)
		j := i
		for j < len(rs) {
			p, s2, ok := unmath(rs[j])
			if ok && s2 == st {
				span.WriteRune(p)
				j++
				for j < len(rs) && rs[j] >= 0x300 && rs[j] <= 0x36F {
					span.WriteRune(rs[j])
					j++
				}
				end = j
				continue
			}
			if !ok && isNeutral(rs[j]) {
				span.WriteRune(rs[j]) // tentative; trimmed below if no styled rune follows
				j++
				continue
			}
			break
		}
		text := span.String()
		// drop the tentative neutral tail after the last styled rune
		tailLen := len(string(rs[end:j]))
		text = text[:len(text)-tailLen]
		out.WriteString(wrap(norm.NFC.String(text), st))
		i = end
	}
	return out.String()
}

var (
	reComment   = regexp.MustCompile(`(?s)%%.*?%%`)
	reEmbedImg  = regexp.MustCompile(`!\[\[([^\]|]+\.(?:png|jpe?g|gif|svg|webp|pdf))(?:\|[^\]]*)?\]\]`)
	reEmbed     = regexp.MustCompile(`!\[\[[^\]]*\]\]`)
	reWikiAlias = regexp.MustCompile(`\[\[([^\]|]*)\|([^\]]*)\]\]`)
	reWiki      = regexp.MustCompile(`\[\[([^\]#|]*)(?:#([^\]|]*))?\]\]`)
	reHighlight = regexp.MustCompile(`==([^=\n]+)==`)
)

var reCallout = regexp.MustCompile(`^(\s*>\s*)\[!([A-Za-z-]+)\][+-]?[ \t]*(.*)$`)

// obsidian rewrites Obsidian-only syntax into something pandoc understands.
// Code blocks are left alone.
func obsidian(s string) string {
	lines := strings.Split(s, "\n")
	var out []string
	last := 0
	codeBlocks(lines, func(start, end int) {
		out = append(out, strings.Split(obsidianText(strings.Join(lines[last:start], "\n")), "\n")...)
		out = append(out, lines[start:end+1]...)
		last = end + 1
	})
	out = append(out, strings.Split(obsidianText(strings.Join(lines[last:], "\n")), "\n")...)
	return strings.Join(out, "\n")
}

func obsidianText(s string) string {
	s = reComment.ReplaceAllString(s, "")
	s = reEmbedImg.ReplaceAllString(s, "![](<$1>)")
	s = reEmbed.ReplaceAllString(s, "")
	s = reWikiAlias.ReplaceAllString(s, "$2")
	s = reWiki.ReplaceAllStringFunc(s, func(m string) string {
		g := reWiki.FindStringSubmatch(m)
		if g[1] == "" {
			return g[2]
		}
		return g[1]
	})
	s = reHighlight.ReplaceAllString(s, "$1")
	// A callout becomes a quote that opens with its title in bold.
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if m := reCallout.FindStringSubmatch(l); m != nil {
			title := m[3]
			if title == "" {
				title = strings.ToUpper(m[2][:1]) + m[2][1:]
			}
			lines[i] = m[1] + "**" + title + "**  "
		}
	}
	return strings.Join(lines, "\n")
}

var reFence = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")

// codeBlocks calls fn for every top-level fenced code block: start and end are
// the line indexes of the opening and closing fence.
func codeBlocks(lines []string, fn func(start, end int)) {
	for i := 0; i < len(lines); i++ {
		m := reFence.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		fence := m[1]
		for j := i + 1; j < len(lines); j++ {
			t := strings.TrimSpace(lines[j])
			if strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				fn(i, j)
				i = j
				break
			}
			if j == len(lines)-1 {
				fn(i, j)
				i = j
			}
		}
	}
}

// missingInCode returns the non-ASCII runes found in code blocks that the code
// font has no glyph for.
func missingInCode(text string, covered func(rune) bool) map[rune]bool {
	missing := map[rune]bool{}
	lines := strings.Split(text, "\n")
	codeBlocks(lines, func(s, e int) {
		for _, l := range lines[s+1 : e] {
			for _, r := range l {
				if r > 0x7f && !covered(r) {
					missing[r] = true
				}
			}
		}
	})
	return missing
}

// fallbackBlocks wraps every code block that contains a character the primary
// code font lacks in raw LaTeX switching that block to \fallbackmono, so
// diagrams drawn with box characters keep their alignment.
func fallbackBlocks(text string, covered func(rune) bool) string {
	lines := strings.Split(text, "\n")
	var out []string
	last := 0
	codeBlocks(lines, func(s, e int) {
		need := false
		for _, l := range lines[s+1 : e] {
			for _, r := range l {
				if r > 0x7f && !covered(r) {
					need = true
				}
			}
		}
		if !need {
			return
		}
		out = append(out, lines[last:s]...)
		out = append(out, "", "```{=latex}", `\begingroup\fvset{formatcom=\fallbackmono}`, "```", "")
		out = append(out, lines[s:e+1]...)
		out = append(out, "", "```{=latex}", `\endgroup`, "```", "")
		last = e + 1
	})
	out = append(out, lines[last:]...)
	return strings.Join(out, "\n")
}
