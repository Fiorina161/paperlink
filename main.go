// Command paperlink prints the notes of an Obsidian vault that are marked for
// printing, as uniform, numbered PDFs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/typeset"
	"github.com/Fiorina161/paperlink/internal/vault"
)

var version = ""

const usage = `paperlink prints the notes of an Obsidian vault that are marked for printing.

Usage:
  paperlink [options] [vault] [folder]

Mark a note with the property  print: page  or  print: booklet  . The properties
wrap: false  (keep line breaks) and  style:  (book, margin, manual, journal,
swiss, typewriter, quiet, zine or none) change how its text is set. Every marked
note under the folder (the current folder by default) becomes a PDF, with a
cover sheet, the text of the note and the files it lists. A note
named as the folder is printed whatever its property says. A note whose PDF is
already in the output folder, made from the same note, files, images, settings and
version of paperlink, is skipped.

The vault is the folder holding paperlink.yaml (create it with --init); given
a folder, paperlink looks for it in that folder and the ones above. The PDFs are
named after the notes and go to the output folder set in paperlink.yaml.
A folder given with a vault is looked up in the current folder, then in the vault.

Options:
  --force       print again the notes whose PDF is up to date
  --dry-run     list what would be printed, write nothing
  --init        write a commented paperlink.yaml in the vault folder
  --version
`

type app struct {
	out io.Writer
	err io.Writer
}

func (a *app) warnf(format string, args ...any) {
	fmt.Fprintf(a.err, "warning: "+format+"\n", args...)
}

func main() {
	a := &app{out: os.Stdout, err: os.Stderr}
	if err := a.run(os.Args[1:]); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "paperlink:", err)
			os.Exit(1)
		}
	}
}

func (a *app) run(args []string) error {
	fs := flag.NewFlagSet("paperlink", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "list what would be printed")
	force := fs.Bool("force", false, "print notes that are up to date")
	initFlag := fs.Bool("init", false, "write paperlink.yaml")
	showVersion := fs.Bool("version", false, "print the version")
	fs.Usage = func() { fmt.Fprint(a.err, usage) }
	operands, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintln(a.out, "paperlink", versionString())
		return nil
	}
	if len(operands) > 2 {
		return errors.New("too many arguments (see paperlink --help)")
	}
	if *initFlag {
		dir := "."
		if len(operands) > 0 {
			dir = operands[0]
		}
		path, err := vault.WriteConfig(dir)
		if err != nil {
			return err
		}
		fmt.Fprintln(a.out, "Wrote", path)
		return nil
	}

	root, target, err := locate(operands)
	if err != nil {
		return err
	}
	settings, err := vault.LoadSettings(root)
	if err != nil {
		return err
	}
	if st := settings.Style; st != "" && !strings.EqualFold(st, typeset.NoStyle) && typeset.StyleByName(st) == nil {
		return fmt.Errorf("%s: style must be one of %s, %s; not %q",
			filepath.Join(root, vault.ConfigFile), typeset.NoStyle, typeset.StyleNames(), st)
	}
	if settings.Output == "" {
		return fmt.Errorf("no output folder: set output: in %s", filepath.Join(root, vault.ConfigFile))
	}

	var notes []vault.Note
	if info, err := os.Stat(target); err == nil && info.Mode().IsRegular() {
		n, err := vault.ReadNote(target)
		if err != nil {
			return err
		}
		for _, w := range n.Warnings {
			a.warnf("%s: %s", target, w)
		}
		if n.Print == vault.None {
			n.Print = vault.Page
		}
		notes = append(notes, n)
	} else if notes, err = vault.Printable(target, a.warnf); err != nil {
		return err
	}
	if len(notes) == 0 {
		fmt.Fprintf(a.out, "No note to print in %s.\nAdd the property  print: page  or  print: booklet  to a note.\n", target)
		return nil
	}

	names := pdfNames(notes)
	res := vault.NewResolver(settings.Root)
	prints := make([]fingerprinted, len(notes))
	for i, n := range notes {
		path := filepath.Join(settings.Output, names[i])
		fp := doc.Fingerprint(n, n.Print, settings, res, versionString())
		prints[i] = fingerprinted{path, fp, !*force && upToDate(path, fp)}
	}
	if *dryRun {
		for i, n := range notes {
			state := n.Print.String()
			if prints[i].upToDate {
				state = "unchanged"
			}
			fmt.Fprintf(a.out, "%-9s %s -> %s\n", state, n.Path, prints[i].path)
		}
		return nil
	}
	return a.printAll(notes, prints, settings)
}

// locate finds the vault and the folder (or note) to print from the arguments.
func locate(operands []string) (root, target string, err error) {
	switch len(operands) {
	case 0:
		target = "."
	case 1:
		target = operands[0]
		if _, err := os.Stat(filepath.Join(target, vault.ConfigFile)); err == nil {
			root = target // a vault named on its own: print all of it
		}
	case 2:
		root = operands[0]
		if _, err := os.Stat(filepath.Join(root, vault.ConfigFile)); err != nil {
			return "", "", fmt.Errorf("%s is not a vault: it has no %s (create one with paperlink --init)", root, vault.ConfigFile)
		}
		target = operands[1]
		if _, err := os.Stat(target); err != nil {
			target = filepath.Join(root, operands[1])
		}
	}
	if _, err := os.Stat(target); err != nil {
		return "", "", err
	}
	if root == "" {
		dir := target
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			dir = filepath.Dir(target)
		}
		if root = vault.FindRoot(dir); root == "" {
			return "", "", fmt.Errorf("%s is not in a vault: no %s in it or above it (create one with paperlink --init)", target, vault.ConfigFile)
		}
	}
	if root, err = filepath.Abs(root); err != nil {
		return "", "", err
	}
	if abs, err := filepath.Abs(target); err == nil && !vault.Within(root, abs) {
		return "", "", fmt.Errorf("%s is not inside the vault %s", target, root)
	}
	if target, err = filepath.Abs(target); err != nil {
		return "", "", err
	}
	return root, target, nil
}

// pdfNames names the PDF of each note after it; equal names get a number.
func pdfNames(notes []vault.Note) []string {
	names := make([]string, len(notes))
	used := map[string]bool{}
	for i, n := range notes {
		stem := n.Name
		name := stem + ".pdf"
		for k := 2; used[strings.ToLower(name)]; k++ {
			name = fmt.Sprintf("%s-%d.pdf", stem, k)
		}
		used[strings.ToLower(name)] = true
		names[i] = name
	}
	return names
}

// fingerprinted is where a note is printed, and whether that PDF is up to date.
type fingerprinted struct {
	path        string
	fingerprint string
	upToDate    bool
}

func versionString() string {
	v := version
	if info, ok := debug.ReadBuildInfo(); v == "" && ok {
		v = info.Main.Version
	}
	return v
}

func (a *app) printAll(notes []vault.Note, prints []fingerprinted, s vault.Settings) error {
	todo := 0
	for _, p := range prints {
		if !p.upToDate {
			todo++
		}
	}
	if todo == 0 {
		fmt.Fprintf(a.out, "Nothing to print: the %d PDFs are up to date (--force prints them again).\n", len(notes))
		return nil
	}
	font, err := doc.FindFont()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Font: %s (%s)\n", font.Family, font.Path)
	work, err := os.MkdirTemp("", "paperlink-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	options := doc.Options{Font: font, Paper: doc.PaperByName(s.Paper), FontSize: float64(s.FontSize), BW: s.BW,
		Style: s.Style, Work: work, Res: vault.NewResolver(s.Root), Warnf: a.warnf}

	failed := 0
	for i, n := range notes {
		if prints[i].upToDate {
			fmt.Fprintf(a.out, "Unchanged %s\n", prints[i].path)
			continue
		}
		data, pages, err := doc.Build(n, n.Print, options)
		if err == nil {
			data, err = doc.Stamp(data, prints[i].fingerprint, n.Print)
		}
		if err == nil {
			err = writeFile(prints[i].path, data)
		}
		if err != nil {
			a.warnf("%s: %v", n.Path, err)
			failed++
			continue
		}
		detail := fmt.Sprintf("%d pages", pages)
		if n.Print == vault.Booklet {
			detail = fmt.Sprintf("%d pages, %d sheets", pages, pages/4)
		}
		fmt.Fprintf(a.out, "Wrote %s (%s)\n", prints[i].path, detail)
		if n.Print == vault.Booklet {
			fmt.Fprintln(a.out, "  print double-sided, flipping on the short edge, at actual size")
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d notes could not be printed", failed, len(notes))
	}
	return nil
}

// printedDir is the folder, in the output folder, for the PDFs that are done
// with: whoever prints them may move them there.
const printedDir = "Printed"

// upToDate reports whether the PDF for path has been made from this
// fingerprint. The one in the output folder counts; only when there is none
// does the one moved to printedDir.
func upToDate(path, fingerprint string) bool {
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		path = filepath.Join(filepath.Dir(path), printedDir, filepath.Base(path))
	}
	return doc.StoredFingerprint(path) == fingerprint
}

// parse reads flags wherever they appear and returns the other arguments.
// Everything after "--" is an argument.
func (a *app) parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(a.err)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// writeFile writes through a temporary file, so no partial PDF is left behind.
func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".paperlink-*.pdf")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails harmlessly once renamed
	_, err = tmp.Write(data)
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
