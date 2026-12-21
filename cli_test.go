package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

// paperlink runs the program and returns what it printed.
func paperlink(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	a := &app{out: &out, err: &out}
	err := a.run(args)
	return out.String(), err
}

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

func needFont(t *testing.T) {
	t.Helper()
	if _, err := doc.FindFont(); err != nil {
		t.Skip(err)
	}
}

// makeVault builds a vault with an output folder set in paperlink.yaml.
func makeVault(t *testing.T) (root, prints string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "Vault")
	prints = filepath.Join(t.TempDir(), "Prints")
	write(t, filepath.Join(root, vault.ConfigFile), "output: "+prints+"\n")
	note := func(path, props string) {
		write(t, filepath.Join(root, path), "---\n"+props+"---\n# "+filepath.Base(path)+"\n\nSome text.\n")
	}
	note("Documents/a.md", "print: page\n")
	note("Documents/b.md", "print: booklet\n")
	note("Documents/c.md", "print: none\n")
	write(t, filepath.Join(root, "Documents", "d.md"), "No properties at all.\n")
	note("Documents/Sub/e.md", "print: true\n")
	note("Archive/f.md", "print: page\n")
	note(".obsidian/x.md", "print: page\n")
	return root, prints
}

func pdfs(t *testing.T, dir string) []string {
	t.Helper()
	list, _ := os.ReadDir(dir)
	var names []string
	for _, e := range list {
		if !strings.HasSuffix(e.Name(), ".pdf") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil || !strings.HasPrefix(string(data), "%PDF") {
			t.Errorf("%s is not a PDF", e.Name())
		}
		names = append(names, e.Name())
	}
	return names
}

func TestPrintVault(t *testing.T) {
	needFont(t)
	root, prints := makeVault(t)
	t.Chdir(t.TempDir())

	out, err := paperlink(t, root)
	if err != nil {
		t.Fatal(err, out)
	}
	want := []string{"a.pdf", "b-booklet.pdf", "e.pdf", "f.pdf"}
	if got := pdfs(t, prints); !slices.Equal(got, want) {
		t.Errorf("printed %v, want %v\n%s", got, want, out)
	}
	if !strings.Contains(out, "short edge") || !strings.Contains(out, "Font: ") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(root, "Documents", "a.pdf")); err == nil {
		t.Error("a PDF was written into the vault")
	}

	// A folder, named after the vault, looked up from the vault when it is not here.
	os.RemoveAll(prints)
	if out, err := paperlink(t, root, "Documents"); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"a.pdf", "b-booklet.pdf", "e.pdf"}) {
		t.Errorf("Documents: %v", got)
	}
	os.RemoveAll(prints)
	if out, err := paperlink(t, root, filepath.Join(root, "Archive")); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"f.pdf"}) {
		t.Errorf("Archive: %v", got)
	}
}

func TestPrintFromInsideTheVault(t *testing.T) {
	needFont(t)
	root, prints := makeVault(t)
	t.Chdir(filepath.Join(root, "Documents", "Sub"))
	if out, err := paperlink(t); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"e.pdf"}) {
		t.Errorf("printed %v", got)
	}
	// One argument is the folder; the vault is found above it.
	os.RemoveAll(prints)
	if out, err := paperlink(t, ".."); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"a.pdf", "b-booklet.pdf", "e.pdf"}) {
		t.Errorf("..: %v", got)
	}
	// A note named on its own always prints.
	os.RemoveAll(prints)
	if out, err := paperlink(t, filepath.Join(root, "Documents", "d.md")); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"d.pdf"}) {
		t.Errorf("d.md: %v", got)
	}
}

func TestOutput(t *testing.T) {
	needFont(t)
	root, _ := makeVault(t)
	write(t, filepath.Join(root, vault.ConfigFile), "") // no output folder
	t.Chdir(filepath.Join(root, "Documents"))
	out, err := paperlink(t)
	if err == nil || !strings.Contains(err.Error(), "inside the vault") {
		t.Fatal("the vault is not a place for PDFs:", err, out)
	}
	if list, _ := os.ReadDir("."); slices.ContainsFunc(list, func(e os.DirEntry) bool { return strings.HasSuffix(e.Name(), ".pdf") }) {
		t.Error("a PDF was written into the vault")
	}
	elsewhere := filepath.Join(t.TempDir(), "x")
	if out, err := paperlink(t, "--out", elsewhere); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, elsewhere); len(got) != 3 {
		t.Errorf("printed %v", got)
	}
	// Outside any vault, PDFs go to the current folder.
	plain := t.TempDir()
	write(t, filepath.Join(plain, "n.md"), "---\nprint: page\n---\ntext\n")
	t.Chdir(plain)
	if out, err := paperlink(t); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, plain); !slices.Equal(got, []string{"n.pdf"}) {
		t.Errorf("printed %v", got)
	}
}

func TestSameNames(t *testing.T) {
	needFont(t)
	root, prints := makeVault(t)
	write(t, filepath.Join(root, "Archive", "a.md"), "---\nprint: page\n---\nsecond\n")
	if out, err := paperlink(t, root, "--out", prints); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, []string{"a-2.pdf", "a.pdf", "b-booklet.pdf", "e.pdf", "f.pdf"}) {
		t.Errorf("printed %v", got)
	}
}

func TestDryRunAndNothingToPrint(t *testing.T) {
	root, prints := makeVault(t)
	out, err := paperlink(t, "--dry-run", root)
	if err != nil || !strings.Contains(out, "booklet") || !strings.Contains(out, filepath.Join(prints, "b-booklet.pdf")) {
		t.Error(err, out)
	}
	if _, err := os.Stat(prints); err == nil {
		t.Error("a dry run wrote files")
	}
	empty := t.TempDir()
	out, err = paperlink(t, empty)
	if err != nil || !strings.Contains(out, "No note to print") {
		t.Error(err, out)
	}
}

func TestInit(t *testing.T) {
	dir := t.TempDir()
	out, err := paperlink(t, "--init", dir)
	if err != nil || !strings.Contains(out, vault.ConfigFile) {
		t.Fatal(err, out)
	}
	if s, err := vault.LoadSettings(dir); err != nil || s.Paper != "letter" {
		t.Error(s, err)
	}
	if _, err := paperlink(t, "--init", dir); err == nil {
		t.Error("an existing config file was overwritten")
	}
}

func TestErrors(t *testing.T) {
	root, _ := makeVault(t)
	notVault := t.TempDir()
	for name, args := range map[string][]string{
		"not a vault":       {notVault, "."},
		"outside the vault": {root, notVault},
		"missing folder":    {filepath.Join(root, "nowhere")},
		"too many":          {"a", "b", "c"},
		"unknown flag":      {"--nope"},
		"missing target":    {root, "nowhere"},
	} {
		if out, err := paperlink(t, args...); err == nil {
			t.Errorf("%s: succeeded: %s", name, out)
		}
	}
	write(t, filepath.Join(root, vault.ConfigFile), "paper: b5\n")
	if out, err := paperlink(t, root); err == nil || !strings.Contains(err.Error(), "letter or a4") {
		t.Error(err, out)
	}
	if out, err := paperlink(t, "--version"); err != nil || !strings.HasPrefix(out, "paperlink ") {
		t.Error(err, out)
	}
}

func TestSettingsReachThePDF(t *testing.T) {
	needFont(t)
	root, prints := makeVault(t)
	write(t, filepath.Join(root, vault.ConfigFile), "output: "+prints+"\npaper: a4\nfontsize: 12\n")
	if out, err := paperlink(t, root, "Documents"); err != nil {
		t.Fatal(err, out)
	}
	data, err := os.ReadFile(filepath.Join(prints, "a.pdf"))
	if err != nil || !strings.Contains(string(data), "595.27") && !strings.Contains(string(data), "595.28") {
		t.Errorf("not an A4 PDF: %v", err)
	}
}
