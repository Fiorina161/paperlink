package typeset

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/vault"
)

func TestPropertyLines(t *testing.T) {
	one := func(name, v string) vault.Property { return vault.Property{Name: name, Values: []string{v}} }
	got := fmt.Sprint(propertyLines([]vault.Property{
		one("A", "1"), one("B", "2"),
		{Name: "Tags", Values: []string{"x", "y"}, List: true},
		one("C", "3"), one("Long", strings.Repeat("z", 40)), one("D", "4"),
	}))
	want := fmt.Sprintf("[[[A 1] [B 2]] [[Tags x, y]] [[C 3]] [[Long %s]] [[D 4]]]", strings.Repeat("z", 40))
	if got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
}

func TestLiteral(t *testing.T) {
	for in, want := range map[string]string{
		"50% & _more_":         `50\% \& \_more\_`,
		"https://a.ca/x_y?q=1": `\url{https://a.ca/x_y?q=1}`,
		"𝗯old":                 "bold",
	} {
		if got := literal(in); got != want {
			t.Errorf("%q: %s", in, got)
		}
	}
}
