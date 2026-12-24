package typeset

import (
	"strings"
	"testing"
)

func TestCallouts(t *testing.T) {
	const begin, end = "```{=latex}\n" + calloutBegin + "\n```", "```{=latex}\n" + calloutEnd + "\n```"
	for name, c := range map[string]struct {
		in, want string // want: the lines that are left once blank ones are dropped
	}{
		"title":          {"> [!note] My **own** title\n> text", begin + "\n**My own title**\ntext\n" + end},
		"type as title":  {"> [!INFO]-\n> text", begin + "\n**Info**\ntext\n" + end},
		"nested":         {"> [!note]\n> > [!tip]\n> > in", begin + "\n**Note**\n" + begin + "\n**Tip**\nin\n" + end + "\n" + end},
		"lazy line":      {"> [!note]\n> one\ntwo\n\nafter", begin + "\n**Note**\none\ntwo\n" + end + "\nafter"},
		"in a list":      {"  > [!note]\n  > in", "  " + strings.ReplaceAll(begin+"\n**Note**\nin\n"+end, "\n", "\n  ")},
		"ordinary quote": {"> quoted\n> [!note] not the first line", "> quoted\n> [!note] not the first line"},
	} {
		var got []string
		for _, l := range callouts(strings.Split(c.in, "\n")) {
			if strings.TrimSpace(l) != "" {
				got = append(got, l)
			}
		}
		if g := strings.Join(got, "\n"); g != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, g, c.want)
		}
	}
}
