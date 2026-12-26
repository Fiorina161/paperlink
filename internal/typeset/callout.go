package typeset

import (
	"regexp"
	"slices"
	"strings"
)

// reCallout matches the first line of an Obsidian callout. Its groups are the
// indentation and outer quote marks, the type and the title.
var reCallout = regexp.MustCompile(`^([ \t]*(?:>[ \t]?)*?[ \t]*)>[ \t]*\[!([A-Za-z-]+)\][+-]?[ \t]*(.*)$`)

const (
	calloutBegin = `\begin{plcallout}`
	calloutEnd   = `\end{plcallout}`
	// A warning is a callout that a style may draw with more weight.
	warningBegin = `\begin{plwarning}`
	warningEnd   = `\end{plwarning}`
)

// calloutHeader defines the box of a callout: a plain frame that may continue
// on the next page.
const calloutHeader = `
\usepackage{tcolorbox}
\tcbuselibrary{breakable}
\newtcolorbox{plcallout}{breakable, colback=white, colframe=black, boxrule=0.5pt, arc=0pt,
  left=3mm, right=3mm, top=2mm, bottom=2mm, before upper={\setlength{\parskip}{0.6\baselineskip}}}
\newtcolorbox{plwarning}{breakable, colback=white, colframe=black, boxrule=0.5pt, arc=0pt,
  left=3mm, right=3mm, top=2mm, bottom=2mm, before upper={\setlength{\parskip}{0.6\baselineskip}}}
`

// callouts turns every callout into a box holding its title in bold and then
// its content. An ordinary quote is left alone.
func callouts(lines []string) []string {
	var out []string
	for i := 0; i < len(lines); i++ {
		m := reCallout.FindStringSubmatch(lines[i])
		// Only the first line of a quote makes it a callout.
		if m == nil || (i > 0 && strings.HasPrefix(lines[i-1], m[1]+">")) {
			out = append(out, lines[i])
			continue
		}
		prefix, title := m[1], m[3]
		if title == "" {
			title = strings.ToUpper(m[2][:1]) + strings.ToLower(m[2][1:])
		}
		var body []string
		for i+1 < len(lines) {
			if rest, ok := strings.CutPrefix(lines[i+1], prefix+">"); ok {
				body = append(body, strings.TrimPrefix(rest, " "))
			} else if lazy(body, lines[i+1]) {
				body = append(body, strings.TrimSpace(lines[i+1]))
			} else {
				break
			}
			i++
		}
		// The whole title is bold, so bold marks inside it would undo that.
		title = strings.ReplaceAll(strings.ReplaceAll(title, "**", ""), "__", "")
		begin, end := calloutBegin, calloutEnd
		if slices.Contains([]string{"warning", "caution", "danger", "attention"}, strings.ToLower(m[2])) {
			begin, end = warningBegin, warningEnd
		}
		block := []string{"", "```{=latex}", begin, "```", "", "**" + title + "**", ""}
		block = append(block, callouts(body)...)
		block = append(block, "", "```{=latex}", end, "```", "")
		// The box stays inside the list item or quote that holds the callout.
		for _, l := range block {
			out = append(out, prefix+l)
		}
	}
	return out
}

// lazy reports whether a line without a quote mark still continues the last
// paragraph of a quote.
func lazy(body []string, line string) bool {
	t := strings.TrimSpace(line)
	return len(body) > 0 && strings.TrimSpace(body[len(body)-1]) != "" &&
		t != "" && !strings.HasPrefix(t, "#") && !reFence.MatchString(line)
}
