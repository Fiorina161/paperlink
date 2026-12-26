package typeset

import (
	"testing"

	"github.com/Fiorina161/paperlink/internal/vault"
)

func TestStyleByName(t *testing.T) {
	for in, want := range map[string]string{"book": "book", " Manual ": "manual", "SWISS": "swiss", "zine": "zine"} {
		if s := StyleByName(in); s == nil || s.Name != want {
			t.Errorf("%q: %v", in, s)
		}
	}
	for _, in := range []string{"gothic", "A"} {
		if s := StyleByName(in); s != nil {
			t.Errorf("%q: found %s", in, s.Name)
		}
	}
}

// Every style must typeset what a note can hold, with whatever fonts are there.
func TestStyles(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	const text = "Text with a note.[^1]\n\n## A heading with `code`[^2]\n\n> [!warning] Careful\n> ## Inside\n> | a | b |\n> |---|---|\n> | 1 | 2 |\n\n" +
		"- item\n\n  | x |\n  |---|\n  | 1 |\n\n| n | m |\n|---|---|\n| one | 2 |\n\n> [!note]\n> right after a table\n\n$$x^2$$\n\n---\n\n[^1]: first\n[^2]: second\n"
	for _, s := range styles {
		for _, booklet := range []bool{false, true} {
			paperW, paperH := 215.9, 279.4
			if booklet {
				paperW, paperH = 139.7, 215.9
			}
			_, err := Render(Options{Text: text, Title: "A title & 100%", Dir: t.TempDir(), Res: vault.NewResolver(t.TempDir()), Work: t.TempDir(),
				PaperW: paperW, PaperH: paperH, Side: 15, Top: 12, Bottom: 16, FontSize: 10,
				Style: s, Booklet: booklet, KeepBreaks: true,
				Properties: []vault.Property{{Name: "Yield_1", Values: []string{"8 & more"}}, {Name: "Url", Values: []string{"https://example.com/a_b#c%20"}}}, Warnf: t.Logf})
			if err != nil {
				t.Errorf("style %s, booklet %t: %v", s.Name, booklet, err)
			}
		}
	}
}

func TestChooseStyle(t *testing.T) {
	for _, c := range []struct {
		note, vault, want string
		known             bool
	}{
		{"", "", "", true},
		{"", "none", "", true},
		{"", "Book", "book", true},
		{"swiss", "book", "swiss", true},
		{"None", "book", "", true},
		{"book", "none", "book", true},
		{"gothic", "book", "book", false},
		{"gothic", "", "", false},
	} {
		s, known := ChooseStyle(c.note, c.vault)
		got := ""
		if s != nil {
			got = s.Name
		}
		if got != c.want || known != c.known {
			t.Errorf("note %q, vault %q: %q %t", c.note, c.vault, got, known)
		}
	}
}
