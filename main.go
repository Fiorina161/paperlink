// Command paperlink prints the notes of an Obsidian vault that are marked for
// printing, as uniform, numbered PDFs.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

var version = ""

const usage = `paperlink prints the notes of an Obsidian vault that are marked for printing.

Usage:
  paperlink [options] [vault] [folder]

Mark a note with the property  print: page  or  print: booklet  . Every marked
note under the folder (the current folder by default) becomes a PDF, with a
cover sheet, the text of the note and the files it lists or embeds. A note
named as the folder is printed whatever its property says.

The vault is the folder holding paperlink.yaml; without it paperlink looks in
the folder and the ones above it, and without any, uses the default settings.
A folder given with a vault is looked up in the current folder, then in the vault.

Options:
  --out DIR     folder for the PDFs (or  output:  in paperlink.yaml)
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
	out := fs.String("out", "", "folder for the PDFs")
	dryRun := fs.Bool("dry-run", false, "list what would be printed")
	initFlag := fs.Bool("init", false, "write paperlink.yaml")
	showVersion := fs.Bool("version", false, "print the version")
	fs.Usage = func() { fmt.Fprint(a.err, usage) }
	operands, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if *showVersion {
		v := version
		if info, ok := debug.ReadBuildInfo(); v == "" && ok {
			v = info.Main.Version
		}
		fmt.Fprintln(a.out, "paperlink", v)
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

	dest, err := outputDir(*out, settings)
	if err != nil {
		return err
	}
	names := pdfNames(notes)
	if *dryRun {
		for i, n := range notes {
			fmt.Fprintf(a.out, "%-8s %s -> %s\n", n.Print, n.Path, filepath.Join(dest, names[i]))
		}
		return nil
	}
	return a.printAll(notes, names, dest, settings, root, target)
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
		root = vault.FindRoot(dir)
	}
	if root != "" {
		if root, err = filepath.Abs(root); err != nil {
			return "", "", err
		}
		if abs, err := filepath.Abs(target); err == nil && !vault.Within(root, abs) {
			return "", "", fmt.Errorf("%s is not inside the vault %s", target, root)
		}
	}
	if target, err = filepath.Abs(target); err != nil {
		return "", "", err
	}
	return root, target, nil
}

// outputDir is --out, else the output setting, else the current folder, unless
// that is inside the vault: the vault holds notes, not printouts.
func outputDir(flagValue string, s vault.Settings) (string, error) {
	switch {
	case flagValue != "":
		return filepath.Abs(flagValue)
	case s.Output != "":
		return s.Output, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	if s.Root != "" && vault.Within(s.Root, cwd) {
		return "", fmt.Errorf("the current folder is inside the vault; use --out, or set output: in %s",
			filepath.Join(s.Root, vault.ConfigFile))
	}
	return cwd, nil
}

// pdfNames names the PDF of each note after it; equal names get a number.
func pdfNames(notes []vault.Note) []string {
	names := make([]string, len(notes))
	used := map[string]bool{}
	for i, n := range notes {
		stem := n.Name
		if n.Print == vault.Booklet {
			stem += "-booklet"
		}
		name := stem + ".pdf"
		for k := 2; used[strings.ToLower(name)]; k++ {
			name = fmt.Sprintf("%s-%d.pdf", stem, k)
		}
		used[strings.ToLower(name)] = true
		names[i] = name
	}
	return names
}

func (a *app) printAll(notes []vault.Note, names []string, dest string, s vault.Settings, root, target string) error {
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
	if root == "" {
		root = target
		if info, err := os.Stat(target); err == nil && !info.IsDir() {
			root = filepath.Dir(target)
		}
	}
	options := doc.Options{Font: font, Paper: doc.PaperByName(s.Paper), FontSize: s.FontSize, BW: s.BW,
		Work: work, Res: vault.NewResolver(root), Warnf: a.warnf}

	failed := 0
	for i, n := range notes {
		data, pages, err := doc.Build(n, n.Print, options)
		if err == nil {
			err = writeFile(filepath.Join(dest, names[i]), data)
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
		fmt.Fprintf(a.out, "Wrote %s (%s)\n", filepath.Join(dest, names[i]), detail)
		if n.Print == vault.Booklet {
			fmt.Fprintln(a.out, "  print double-sided, flipping on the short edge, at actual size")
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d notes could not be printed", failed, len(notes))
	}
	return nil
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
