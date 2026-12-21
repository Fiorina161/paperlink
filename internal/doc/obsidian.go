package doc

import (
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	reFence     = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	reEmbed     = regexp.MustCompile(`!\[\[([^\]]*)\]\]`)
	reWikiAlias = regexp.MustCompile(`\[\[([^\]|]*)\|([^\]]*)\]\]`)
	reWiki      = regexp.MustCompile(`\[\[([^\]#|]*)(?:#([^\]|]*))?\]\]`)
	reHighlight = regexp.MustCompile(`==([^=\n]+)==`)
	reCallout   = regexp.MustCompile(`^((?:\s*>)+)\s*\[!([A-Za-z0-9-]+)\][+-]?[ \t]*(.*)$`)
)

// pictureExt are the files drawn inside the text. Other embedded files are
// printed on pages of their own, after the note.
var pictureExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".tif": true, ".tiff": true,
}

type obsidian struct {
	refs      []string
	inComment bool
	warnf     func(format string, args ...any)
}

// obsidianSyntax rewrites what only Obsidian understands into plain Markdown:
// wikilinks become their text, %%comments%% and ==highlight== marks disappear,
// callouts become quotes with a bold title, embedded pictures become images and
// the Unicode "mathematical" bold and italic letters become real emphasis. Code
// is left alone. It also returns the other embedded files, in order.
func obsidianSyntax(text string, warnf func(format string, args ...any)) (string, []string) {
	o := &obsidian{warnf: warnf}
	var out []string
	fence := ""
	for _, line := range strings.Split(text, "\n") {
		if m := reFence.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
			case strings.HasPrefix(m[1], fence) && strings.Trim(strings.TrimSpace(line), m[1][:1]) == "":
				fence = ""
			}
			out = append(out, line)
			continue
		}
		if fence != "" {
			out = append(out, line)
			continue
		}
		line = o.comments(line)
		if m := reCallout.FindStringSubmatch(line); m != nil {
			title := m[3]
			if title == "" {
				title = strings.ToUpper(m[2][:1]) + strings.ToLower(m[2][1:])
			}
			line = m[1] + " **" + title + "**  " // two spaces: the text starts on the next line
		}
		out = append(out, outsideCode(line, o.inline))
	}
	return strings.Join(out, "\n"), o.refs
}

// outsideCode applies fn to the parts of a line that are not inline code.
func outsideCode(line string, fn func(string) string) string {
	parts := strings.Split(line, "`")
	for i := 0; i < len(parts); i += 2 {
		parts[i] = fn(parts[i])
	}
	return strings.Join(parts, "`")
}

// comments removes %%comments%%, which may span lines.
func (o *obsidian) comments(line string) string {
	var out strings.Builder
	for {
		i := strings.Index(line, "%%")
		if i < 0 {
			if !o.inComment {
				out.WriteString(line)
			}
			return out.String()
		}
		if !o.inComment {
			out.WriteString(line[:i])
		}
		o.inComment = !o.inComment
		line = line[i+2:]
	}
}

func (o *obsidian) inline(s string) string {
	s = reEmbed.ReplaceAllStringFunc(s, o.embed)
	s = reWikiAlias.ReplaceAllString(s, "$2")
	s = reWiki.ReplaceAllStringFunc(s, func(m string) string {
		g := reWiki.FindStringSubmatch(m)
		if g[1] == "" {
			return g[2]
		}
		return g[1]
	})
	s = reHighlight.ReplaceAllString(s, "$1")
	return demath(s)
}

func (o *obsidian) embed(m string) string {
	ref, _, _ := strings.Cut(reEmbed.FindStringSubmatch(m)[1], "|") // a size is ignored
	ref, _, _ = strings.Cut(ref, "#")
	ref = strings.TrimSpace(ref)
	ext := strings.ToLower(filepath.Ext(ref))
	switch {
	case ref == "":
		return ""
	case pictureExt[ext]:
		return "![](<" + ref + ">)"
	case ext == "":
		o.warnf("the embedded note %q is not printed", ref)
		return ""
	}
	o.refs = append(o.refs, ref)
	return ""
}

type letterStyle int

const (
	plain letterStyle = iota
	bold
	italic
	boldItalic
)

// The Unicode "Mathematical Alphanumeric Symbols", the fake bold and italic
// pasted from social networks. No text font has them.
var mathBlocks = []struct {
	start rune
	st    letterStyle
}{
	{0x1D400, bold}, {0x1D434, italic}, {0x1D468, boldItalic},
	{0x1D49C, plain}, {0x1D4D0, bold}, {0x1D504, plain}, {0x1D538, plain},
	{0x1D56C, bold}, {0x1D5A0, plain}, {0x1D5D4, bold}, {0x1D608, italic},
	{0x1D63C, boldItalic}, {0x1D670, plain},
}

var mathDigits = []struct {
	start rune
	st    letterStyle
}{{0x1D7CE, bold}, {0x1D7D8, plain}, {0x1D7E2, plain}, {0x1D7EC, bold}, {0x1D7F6, plain}}

// unmath returns the plain rune and the style of a mathematical alphanumeric.
func unmath(r rune) (rune, letterStyle, bool) {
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
	return r == ' ' || r == '\u00a0' || r == '\u202f' || (r >= 0x300 && r <= 0x36F) ||
		strings.ContainsRune("’'‘“”\".,;:!?…()-–—/", r)
}

func emphasis(s string, st letterStyle) string {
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
// across spaces and punctuation while more letters of the same style follow.
func demath(in string) string {
	rs := []rune(in)
	var out strings.Builder
	for i := 0; i < len(rs); {
		p, st, ok := unmath(rs[i])
		if !ok || st == plain {
			if ok {
				out.WriteRune(p)
			} else {
				out.WriteRune(rs[i])
			}
			i++
			continue
		}
		var span strings.Builder
		end := i // exclusive end of the last styled rune, with its accents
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
				span.WriteRune(rs[j]) // dropped below unless a styled rune follows
				j++
				continue
			}
			break
		}
		text := span.String()
		text = text[:len(text)-len(string(rs[end:j]))]
		out.WriteString(emphasis(norm.NFC.String(text), st))
		i = end
	}
	return out.String()
}
