package typeset

import (
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
)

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

// propertyBlock is raw LaTeX for the properties under a title, one to a line,
// closed by a rule.
func propertyBlock(props []vault.Property, style *Style) string {
	rule := `\noindent\rule{\linewidth}{0.5pt}\par`
	if style != nil {
		rule = `\plrule`
	}
	var b strings.Builder
	// The filter of the styles knows the block by its first line.
	b.WriteString("```{=latex}\n% plprops\n\\begingroup\\setlength{\\parindent}{0pt}\\setlength{\\parskip}{0pt}\\raggedright\n")
	for _, p := range props {
		b.WriteString(literal(p.Name) + ": " + literal(strings.Join(p.Values, ", ")) + "\\par\n")
	}
	b.WriteString("\\vspace{0.4\\baselineskip}" + rule + "\n\\endgroup\\vspace{0.6\\baselineskip}\n```\n\n")
	return b.String()
}
