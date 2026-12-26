package vault

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSettings(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := FindRoot(deep); got != "" {
		t.Errorf("found %q without a config file", got)
	}
	write(t, filepath.Join(root, ConfigFile), "")
	if got := FindRoot(deep); got != root {
		t.Errorf("FindRoot = %q, want %q", got, root)
	}
	s, err := LoadSettings(root)
	if err != nil || s.Paper != "letter" || s.FontSize != 10 || s.Root != root || s.Output != "" {
		t.Errorf("empty file: %+v %v", s, err)
	}
	write(t, filepath.Join(root, ConfigFile), "paper: A4\nfontsize: 11\nbw: true\noutput: Prints\n")
	s, err = LoadSettings(root)
	if err != nil || s.Paper != "a4" || s.FontSize != 11 || !s.BW || s.Output != filepath.Join(root, "Prints") {
		t.Errorf("%+v %v", s, err)
	}
	home, _ := os.UserHomeDir()
	write(t, filepath.Join(root, ConfigFile), "output: ~/Prints\n")
	if s, err = LoadSettings(root); err != nil || s.Output != filepath.Join(home, "Prints") {
		t.Errorf("%+v %v", s, err)
	}
	for content, want := range map[string]string{
		"paper: b5\n":        "letter or a4",
		"fontsize: 14\n":     "between 9 and 12",
		"papper: a4\n":       "papper",
		"paper: [a4\n":       "paperlink.yaml",
		"output: 1\nbw: x\n": "bool",
	} {
		write(t, filepath.Join(root, ConfigFile), content)
		if _, err := LoadSettings(root); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", content, err)
		}
	}
	if s, err := LoadSettings(""); err != nil || s != Defaults() {
		t.Errorf("defaults: %+v %v", s, err)
	}

	// The template written by --init is valid and changes nothing.
	fresh := t.TempDir()
	if _, err := WriteConfig(fresh); err != nil {
		t.Fatal(err)
	}
	if s, err := LoadSettings(fresh); err != nil || s.Paper != "letter" || s.Output == "" {
		t.Errorf("template: %+v %v", s, err)
	}
	if _, err := WriteConfig(fresh); err == nil {
		t.Error("an existing file was overwritten")
	}
}

func TestParseNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Brakes.md")
	cases := []struct {
		name, text string
		check      func(Note) bool
	}{
		{"no properties", "# Garage visit\n\ntext", func(n Note) bool {
			return n.Title == "" && n.Print == None && n.ID == "" && n.Label() == "Brakes" && !strings.Contains(n.Body, "---")
		}},
		{"title and description", "---\ntitle: \"A title\"\ndescription: A subtitle\n---\n# Heading\n", func(n Note) bool { return n.Title == "A title" && n.Description == "A subtitle" }},
		{"a heading is not the title", "# Heading\n", func(n Note) bool { return n.Title == "" && n.Description == "" }},
		{"all properties", "---\nid: \"26-0012\"\ntitle: 2026\nsource: true\ndate: 2026-12-10T08:00\nprint: Booklet\nfiles:\n  - a.pdf\n  - b.jpg\n---\nbody\n", func(n Note) bool {
			return n.ID == "26-0012" && n.Label() == "26-0012" && n.Title == "2026" && n.Source == "true" &&
				n.DateString() == "2026-12-10" && n.Print == Booklet && slices.Equal(n.Files, []string{"a.pdf", "b.jpg"}) && n.Body == "body\n"
		}},
		{"print values", "---\nprint: true\n---\n", func(n Note) bool { return n.Print == Page }},
		{"print false", "---\nprint: false\n---\n", func(n Note) bool { return n.Print == None && len(n.Warnings) == 0 }},
		{"print none", "---\nprint: none\n---\n", func(n Note) bool { return n.Print == None && len(n.Warnings) == 0 }},
		{"print unknown", "---\nprint: poster\n---\n", func(n Note) bool { return n.Print == None && len(n.Warnings) == 1 }},
		{"windows and bom", "\ufeff---\r\ntitle: A\r\nprint: page\r\n---\r\nbody\r\n", func(n Note) bool {
			return n.Title == "A" && n.Print == Page && n.Body == "body\n"
		}},
		{"broken yaml", "---\ntitle: [oops\n---\nbody", func(n Note) bool {
			return n.Print == None && len(n.Warnings) == 1 && n.Body == "body"
		}},
		{"never closed", "---\ntitle: A\nno end", func(n Note) bool { return n.Title == "" && strings.HasPrefix(n.Body, "---") }},
		{"empty properties", "---\n---\ntext", func(n Note) bool { return n.Body == "text" }},
		{"one file", "---\nfiles: scan.pdf\n---\n", func(n Note) bool { return slices.Equal(n.Files, []string{"scan.pdf"}) && !n.All }},
		{"from is still read", "---\nfrom: Garage\n---\n", func(n Note) bool { return n.Source == "Garage" }},
		{"source wins over from", "---\nfrom: Old\nsource: https://example.com/a\n---\n", func(n Note) bool { return n.Source == "https://example.com/a" }},
		{"all", "---\nfiles: all\nprint: page\n---\n", func(n Note) bool { return n.All && n.Files == nil && n.Print == Page }},
		{"all as a list property", "---\nfiles:\n  - All\n---\n", func(n Note) bool { return n.All && n.Files == nil }},
		{"all in brackets with a file", "---\nfiles: [b.pdf, all]\n---\n", func(n Note) bool { return n.All && slices.Equal(n.Files, []string{"b.pdf"}) }},
		{"a file that only starts with all", "---\nfiles: [all.pdf]\n---\n", func(n Note) bool { return !n.All && slices.Equal(n.Files, []string{"all.pdf"}) }},
		{"all files", "---\nfiles: *\nprint: page\n---\n", func(n Note) bool { return n.All && n.Files == nil && n.Print == Page }},
		{"all files quoted", "---\nfiles: \"*\"\n---\n", func(n Note) bool { return n.All && n.Files == nil }},
		{"all files in a list", "---\nfiles: [*]\n---\n", func(n Note) bool { return n.All && n.Files == nil }},
		{"all and more", "---\nfiles:\n  - b.pdf\n  - \"*\"\n---\n", func(n Note) bool { return n.All && slices.Equal(n.Files, []string{"b.pdf"}) }},
	}
	for _, c := range cases {
		if n := ParseNote(path, []byte(c.text)); !c.check(n) {
			t.Errorf("%s: %+v", c.name, n)
		}
	}
	// Without a date property, the creation date of the file is used.
	write(t, path, "text")
	n, err := ReadNote(path)
	if err != nil || n.Date.IsZero() || time.Since(n.Date) > 48*time.Hour {
		t.Errorf("date %v %v", n.Date, err)
	}
}

func TestPrintable(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "Documents", "a.md"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, "Documents", "b.md"), "---\nprint: booklet\n---\n")
	write(t, filepath.Join(root, "Documents", "none.md"), "---\nprint: none\n---\n")
	write(t, filepath.Join(root, "Documents", "plain.md"), "text")
	write(t, filepath.Join(root, "Documents", "Sub", "c.MD"), "---\nprint: true\n---\n")
	write(t, filepath.Join(root, "Documents", "notes.txt"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, ".obsidian", "x.md"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, "Documents", ".hidden", "y.md"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, "Documents", "._a.md"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, "Archive", "d.md"), "---\nprint: page\n---\n")
	write(t, filepath.Join(root, "Documents", "bad.md"), "---\nprint: poster\n---\n")

	var warnings []string
	list := func(target string) []string {
		warnings = nil
		notes, err := Printable(target, func(f string, a ...any) { warnings = append(warnings, f) })
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, n := range notes {
			names = append(names, n.Name+":"+n.Print.String())
		}
		return names
	}
	want := []string{"c:page", "a:page", "b:booklet"} // in path order
	if got := list(filepath.Join(root, "Documents")); !slices.Equal(got, want) || len(warnings) != 1 {
		t.Errorf("Documents: %v %v", got, warnings)
	}
	if got := list(root); !slices.Equal(got, []string{"d:page", "c:page", "a:page", "b:booklet"}) {
		t.Errorf("vault: %v", got)
	}
	if got := list(filepath.Join(root, ".obsidian")); !slices.Equal(got, []string{"x:page"}) {
		t.Errorf("a hidden folder named on purpose: %v", got)
	}
}

func TestResolver(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "Documents", "Entry", "scan.pdf"), "1")
	write(t, filepath.Join(root, "Attachments", "photo.JPG"), "2")
	write(t, filepath.Join(root, "Attachments", "deep", "dup.png"), "3")
	write(t, filepath.Join(root, "dup.png"), "4")
	write(t, filepath.Join(root, ".obsidian", "hidden.png"), "5")
	write(t, filepath.Join(root, "My file.pdf"), "6")
	outside := write(t, filepath.Join(t.TempDir(), "secret.txt"), "x")
	r := NewResolver(root)
	entry := filepath.Join(root, "Documents", "Entry")

	for ref, want := range map[string]string{
		"scan.pdf":                    filepath.Join(entry, "scan.pdf"),                      // next to the note
		"Attachments/photo.jpg":       filepath.Join(root, "Attachments", "photo.JPG"),       // from the vault root, any case
		"photo.jpg":                   filepath.Join(root, "Attachments", "photo.JPG"),       // by name
		"dup.png":                     filepath.Join(root, "dup.png"),                        // the shortest path wins
		"deep/dup.png":                filepath.Join(root, "Attachments", "deep", "dup.png"), // by end of path
		"My%20file.pdf":               filepath.Join(root, "My file.pdf"),
		"scan.pdf#page=2":             filepath.Join(entry, "scan.pdf"),
		"../../Attachments/photo.JPG": filepath.Join(entry, "..", "..", "Attachments", "photo.JPG"),
	} {
		if got, ok := r.Find(entry, ref); !ok || !samePath(got, want) {
			t.Errorf("%q: %q %v, want %q", ref, got, ok, want)
		}
	}
	for _, ref := range []string{"", "missing.pdf", "hidden.png", outside, "../../../../" + outside} {
		if got, ok := r.Find(entry, ref); ok {
			t.Errorf("%q found %q", ref, got)
		}
	}
	if _, ok := NewResolver("").Find(entry, "photo.jpg"); ok {
		t.Error("found a file outside the folder of the note without a vault")
	}
	if got, ok := NewResolver("").Find(entry, "scan.pdf"); !ok || !samePath(got, filepath.Join(entry, "scan.pdf")) {
		t.Error("did not find a file next to the note")
	}
}

// samePath ignores case, as some file systems do.
func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

func TestWithin(t *testing.T) {
	root := t.TempDir()
	if !Within(root, filepath.Join(root, "new", "x.pdf")) || !Within(root, filepath.Join(root, "a", "..", "b")) {
		t.Error("a path inside is outside")
	}
	if Within(root, t.TempDir()) || Within(root, filepath.Join(root, "..")) {
		t.Error("a path outside is inside")
	}
}

func TestWrapAndStyle(t *testing.T) {
	for text, want := range map[string]string{
		"body":                                   "true  0",
		"---\nwrap: false\nstyle: B\n---\n":      "false B 0",
		"---\nwrap: No\nstyle: \"swiss\"\n---\n": "false swiss 0",
		"---\nwrap: maybe\n---\n":                "true  1",
	} {
		n := ParseNote("/v/n.md", []byte(text))
		if got := fmt.Sprint(n.Wrap, " ", n.Style, " ", len(n.Warnings)); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestProperties(t *testing.T) {
	n := ParseNote("/v/n.md", []byte("---\nprint: page\ntitle: T\nrendement: 8 portions\nempty:\nnone: []\nblank: \"\"\ntags: [a, b]\nfiles: *\nami: \"[[Jean Roy|Jean]]\"\nzip: 0042\ncontact:\n  tel: 555\nsource: x\n---\nbody\n"))
	var got []string
	for _, p := range n.Properties {
		got = append(got, fmt.Sprint(p.Name, "=", p.Values, p.Own))
	}
	want := "Print=[page] false; Title=[T] false; Rendement=[8 portions] true; Tags=[a b] true; Files=[*] false; Ami=[Jean] true; Zip=[0042] true; Contact=[tel: 555] true; Source=[x] false"
	if s := strings.Join(got, "; "); s != want {
		t.Errorf("got %s\nwant %s", s, want)
	}
	if !n.HasOwnProperties() || ParseNote("/v/n.md", []byte("---\nprint: page\nfiles: all\n---\n")).HasOwnProperties() {
		t.Error("own properties not told apart")
	}
}

func TestFontSize(t *testing.T) {
	for value, want := range map[string]string{"11": "11 0", "14pt": "14 0", "20": "0 1", "big": "0 1", "": "0 0"} {
		n := ParseNote("/v/n.md", []byte("---\nfontsize: "+value+"\n---\n"))
		if got := fmt.Sprint(n.FontSize, " ", len(n.Warnings)); got != want || n.HasOwnProperties() {
			t.Errorf("%q: %s %v, want %s", value, got, n.Properties, want)
		}
	}
}
