package typeset

import (
	"strings"
	"unicode/utf8"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// shortProperty is the longest "Name: value" that shares its line.
const shortProperty = 34

// propertyLines sets short properties side by side and gives lists and long
// values a line each. Each line is a list of name and value pairs.
func propertyLines(props []vault.Property) [][][2]string {
	var lines [][][2]string
	width := 0 // of the line being filled; 0 when none is
	for _, p := range props {
		pair := [2]string{p.Name, strings.Join(p.Values, ", ")}
		n := utf8.RuneCountInString(pair[0]) + 2 + utf8.RuneCountInString(pair[1])
		switch {
		case p.List || n > shortProperty:
			lines, width = append(lines, [][2]string{pair}), 0
		case width > 0 && width+3+n <= 2*shortProperty:
			lines[len(lines)-1] = append(lines[len(lines)-1], pair)
			width += 3 + n
		default:
			lines, width = append(lines, [][2]string{pair}), n
		}
	}
	return lines
}

// literal is LaTeX that prints a value as it is written.
func literal(s string) string {
	s = strings.Map(func(r rune) rune {
		if p, _, ok := unmath(r); ok {
			return p
		}
		return r
	}, tidy.Replace(s))
	// An address may break anywhere; \url needs balanced braces.
	if (strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://")) && !strings.ContainsAny(s, " {}\\") {
		return `\url{` + s + `}`
	}
	return latexEscape(s)
}

// propertyBlock is raw LaTeX for the properties under a title, closed by a rule.
func propertyBlock(props []vault.Property, style *Style) string {
	align := `\raggedright`
	if style == nil || style.Name == "book" || style.Name == "journal" {
		align = `\centering` // as the title above
	}
	rule := `\noindent\rule{\linewidth}{0.5pt}\par`
	if style != nil {
		rule = `\plrule`
	}
	var b strings.Builder
	// The filter of the styles knows the block by its first line.
	b.WriteString("```{=latex}\n% plprops\n\\begingroup\\setlength{\\parindent}{0pt}\\setlength{\\parskip}{0pt}" + align + "\n")
	for _, line := range propertyLines(props) {
		for i, pair := range line {
			if i > 0 {
				b.WriteString(" \\enspace$\\cdot$\\enspace ")
			}
			b.WriteString(literal(pair[0]) + ": " + literal(pair[1]))
		}
		b.WriteString("\\par\n")
	}
	b.WriteString("\\vspace{0.4\\baselineskip}" + rule + "\n\\endgroup\\vspace{0.6\\baselineskip}\n```\n\n")
	return b.String()
}
