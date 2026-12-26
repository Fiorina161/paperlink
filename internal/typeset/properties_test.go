package typeset

import (
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/vault"
)

func TestPropertyBlock(t *testing.T) {
	got := propertyBlock([]vault.Property{
		{Name: "A", Values: []string{"1"}},
		{Name: "Tags", Values: []string{"x", "y"}, List: true},
	}, nil)
	if !strings.Contains(got, "\\raggedright\nA: 1\\par\nTags: x, y\\par\n") {
		t.Errorf("got:\n%s", got)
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
