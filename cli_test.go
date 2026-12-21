package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/typeset"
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
	if err := typeset.Available(); err != nil {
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

// planned lists the output names a dry run reports, sorted by note path.
func planned(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := paperlink(t, append([]string{"--dry-run"}, args...)...)
	if err != nil {
		t.Fatal(err, out)
	}
	var names []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if _, to, ok := strings.Cut(line, " -> "); ok {
			names = append(names, filepath.Base(to))
		}
	}
	slices.Sort(names)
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
	want := []string{"a.pdf", "b.pdf", "e.pdf", "f.pdf"}
	if got := pdfs(t, prints); !slices.Equal(got, want) {
		t.Errorf("printed %v, want %v\n%s", got, want, out)
	}
	if !strings.Contains(out, "short edge") || !strings.Contains(out, "Font: ") {
		t.Error(out)
	}
	if _, err := os.Stat(filepath.Join(root, "Documents", "a.pdf")); err == nil {
		t.Error("a PDF was written into the vault")
	}
	// Printing again replaces the PDFs.
	if out, err := paperlink(t, root, "Archive"); err != nil {
		t.Fatal(err, out)
	}
	if got := pdfs(t, prints); !slices.Equal(got, want) {
		t.Errorf("printed %v", got)
	}
}

func TestArguments(t *testing.T) {
	root, _ := makeVault(t)
	docs := filepath.Join(root, "Documents")
	all := []string{"a.pdf", "b.pdf", "e.pdf", "f.pdf"}

	t.Chdir(t.TempDir())
	if got := planned(t, root); !slices.Equal(got, all) {
		t.Errorf("vault: %v", got)
	}
	// A folder named after the vault is looked up here first, then in the vault.
	if got := planned(t, root, "Documents"); !slices.Equal(got, []string{"a.pdf", "b.pdf", "e.pdf"}) {
		t.Errorf("vault and folder: %v", got)
	}
	if got := planned(t, root, filepath.Join(root, "Archive")); !slices.Equal(got, []string{"f.pdf"}) {
		t.Errorf("vault and absolute folder: %v", got)
	}
	// One folder: the vault is found above it.
	if got := planned(t, docs); !slices.Equal(got, []string{"a.pdf", "b.pdf", "e.pdf"}) {
		t.Errorf("folder: %v", got)
	}
	// A note on its own is printed even though it is not marked.
	if got := planned(t, filepath.Join(docs, "d.md")); !slices.Equal(got, []string{"d.pdf"}) {
		t.Errorf("note: %v", got)
	}

	t.Chdir(filepath.Join(docs, "Sub"))
	if got := planned(t); !slices.Equal(got, []string{"e.pdf"}) {
		t.Errorf("current folder: %v", got)
	}
	if got := planned(t, ".."); !slices.Equal(got, []string{"a.pdf", "b.pdf", "e.pdf"}) {
		t.Errorf("..: %v", got)
	}
}

func TestOutput(t *testing.T) {
	root, _ := makeVault(t)
	t.Chdir(filepath.Join(root, "Documents"))

	// The output folder is only set in paperlink.yaml.
	write(t, filepath.Join(root, vault.ConfigFile), "")
	out, err := paperlink(t)
	if err == nil || !strings.Contains(err.Error(), "output:") {
		t.Fatal("no output folder was not refused:", err, out)
	}
	if _, err := paperlink(t, "--out", "x"); err == nil {
		t.Error("--out is gone")
	}
	// Relative to the vault, wherever the command runs from.
	write(t, filepath.Join(root, vault.ConfigFile), "output: Prints/Here\n")
	out, err = paperlink(t, "--dry-run")
	if err != nil || !strings.Contains(out, filepath.Join(root, "Prints", "Here", "a.pdf")) {
		t.Error(err, out)
	}
	// Not in a vault at all.
	plain := t.TempDir()
	write(t, filepath.Join(plain, "n.md"), "---\nprint: page\n---\ntext\n")
	t.Chdir(plain)
	if out, err := paperlink(t); err == nil || !strings.Contains(err.Error(), "--init") {
		t.Error("printed outside a vault:", err, out)
	}
}

func TestSameNames(t *testing.T) {
	root, _ := makeVault(t)
	write(t, filepath.Join(root, "Archive", "a.md"), "---\nprint: page\n---\nsecond\n")
	t.Chdir(t.TempDir())
	if got := planned(t, root); !slices.Equal(got, []string{"a-2.pdf", "a.pdf", "b.pdf", "e.pdf", "f.pdf"}) {
		t.Errorf("planned %v", got)
	}
}

func TestDryRunAndNothingToPrint(t *testing.T) {
	root, prints := makeVault(t)
	out, err := paperlink(t, "--dry-run", root)
	if err != nil || !strings.Contains(out, "booklet") || !strings.Contains(out, filepath.Join(prints, "b.pdf")) {
		t.Error(err, out)
	}
	if _, err := os.Stat(prints); err == nil {
		t.Error("a dry run wrote files")
	}
	empty := t.TempDir()
	write(t, filepath.Join(empty, vault.ConfigFile), "output: "+prints+"\n")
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
	if out, err := paperlink(t, root, "Archive"); err != nil {
		t.Fatal(err, out)
	}
	data, err := os.ReadFile(filepath.Join(prints, "f.pdf"))
	if err != nil || !strings.Contains(string(data), "595.27") && !strings.Contains(string(data), "595.28") {
		t.Errorf("not an A4 PDF: %v", err)
	}
}

func TestUnchangedNotesAreSkipped(t *testing.T) {
	needFont(t)
	root := filepath.Join(t.TempDir(), "Vault")
	prints := filepath.Join(t.TempDir(), "Prints")
	write(t, filepath.Join(root, vault.ConfigFile), "output: "+prints+"\n")
	note := write(t, filepath.Join(root, "N.md"), "---\nprint: page\nfiles: [a.pdf]\n---\nText\n")
	write(t, filepath.Join(root, "a.pdf"), "x")
	pdf := filepath.Join(prints, "N.pdf")
	t.Chdir(t.TempDir())

	state := func(args ...string) string {
		out, err := paperlink(t, append([]string{"--dry-run"}, args...)...)
		if err != nil {
			t.Fatal(err, out)
		}
		return strings.Fields(out)[0]
	}
	if got := state(root); got != "page" {
		t.Errorf("before printing: %s", got)
	}
	out, err := paperlink(t, root)
	if err != nil || !strings.Contains(out, "Wrote") {
		t.Fatal(err, out)
	}
	first, _ := os.ReadFile(pdf)
	if got := state(root); got != "unchanged" {
		t.Errorf("after printing: %s", got)
	}
	out, err = paperlink(t, root)
	if err != nil || strings.Contains(out, "Wrote") || strings.Contains(out, "Font:") || !strings.Contains(out, "up to date") {
		t.Fatal(err, out)
	}
	if again, _ := os.ReadFile(pdf); !slices.Equal(first, again) {
		t.Error("an unchanged PDF was rewritten")
	}

	// A change to the note, or to a file it lists, prints it again.
	write(t, note, "---\nprint: page\nfiles: [a.pdf]\n---\nNew text\n")
	if got := state(root); got != "page" {
		t.Errorf("after editing the note: %s", got)
	}
	write(t, note, "---\nprint: page\nfiles: [a.pdf]\n---\nText\n")
	if got := state(root); got != "unchanged" {
		t.Errorf("after undoing the edit: %s", got)
	}
	write(t, filepath.Join(root, "a.pdf"), "y")
	if got := state(root); got != "page" {
		t.Errorf("after changing a listed file: %s", got)
	}
	write(t, filepath.Join(root, "a.pdf"), "x")
	if got := state(root, "--force"); got != "page" {
		t.Errorf("--force: %s", got)
	}
	// Removing the PDF, or a PDF without a fingerprint, prints it again.
	if err := os.Remove(pdf); err != nil {
		t.Fatal(err)
	}
	if got := state(root); got != "page" {
		t.Errorf("after deleting the PDF: %s", got)
	}
	write(t, pdf, "%PDF-1.4 not ours")
	if got := state(root); got != "page" {
		t.Errorf("a foreign PDF: %s", got)
	}
}
