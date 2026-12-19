package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Fiorina161/paperlink/internal/config"
	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

func (a *app) print(args []string) error {
	fs := flag.NewFlagSet("print", flag.ContinueOnError)
	vaultFlag := fs.String("vault", "", "vault folder")
	paper := fs.String("paper", "", "letter or a4")
	out := fs.String("out", "", "output file or directory")
	separate := fs.Bool("separate", false, "one PDF per entry")
	bw := fs.Bool("bw", false, "images in pure black and white")
	booklet := fs.Bool("booklet", false, "two pages a side, in booklet order")
	operands, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	cfg, err := config.Load(*vaultFlag, *paper)
	if err != nil {
		return err
	}
	v := vault.Vault{Root: cfg.Vault}
	ids, err := a.selectEntries(v, operands)
	if err != nil {
		return err
	}
	var entries []doc.Entry
	for _, id := range ids {
		dir, err := v.Find(id)
		if err != nil {
			return err
		}
		note, err := vault.ReadNote(dir)
		if err != nil {
			return fmt.Errorf("entry %s: %w", id, err)
		}
		entries = append(entries, doc.Entry{Note: note, Dir: dir})
	}

	// Decide where to write before the slow work.
	type output struct {
		path    string
		entries []doc.Entry
	}
	var outputs []output
	isDir := *out == "" || strings.HasSuffix(*out, "/") || strings.HasSuffix(*out, string(filepath.Separator))
	if info, err := os.Stat(*out); err == nil && info.IsDir() {
		isDir = true
	}
	suffix := ".pdf" // default names; a booklet must not replace a plain print
	if *booklet {
		suffix = "-booklet.pdf"
	}
	switch {
	case *separate:
		if !isDir && strings.EqualFold(filepath.Ext(*out), ".pdf") {
			return errors.New("with --separate, --out must be a directory")
		}
		for _, e := range entries {
			outputs = append(outputs, output{filepath.Join(*out, e.Note.ID+suffix), []doc.Entry{e}})
		}
	case isDir:
		name := ids[0]
		if len(ids) > 1 {
			name += "_" + ids[len(ids)-1]
		}
		outputs = []output{{filepath.Join(*out, name+suffix), entries}}
	default:
		outputs = []output{{*out, entries}}
	}
	for _, o := range outputs {
		if err := outsideVault(v, o.path); err != nil {
			return err
		}
	}

	options, cleanup, err := a.renderOptions(cfg)
	if err != nil {
		return err
	}
	defer cleanup()
	options.BW = *bw
	options.Booklet = *booklet
	for _, o := range outputs {
		data, err := doc.Build(o.entries, options)
		if err != nil {
			return err
		}
		if err := writeFile(o.path, data); err != nil {
			return err
		}
		fmt.Fprintln(a.out, "Wrote", o.path)
	}
	if *booklet {
		fmt.Fprintln(a.out, "Print double-sided, flipped on the short edge, then fold the stack in half.")
	}
	return nil
}

// renderOptions picks the font and creates the scratch folder.
func (a *app) renderOptions(cfg config.Config) (doc.Options, func(), error) {
	font, err := doc.FindFont()
	if err != nil {
		return doc.Options{}, nil, err
	}
	fmt.Fprintf(a.out, "Font: %s (%s)\n", font.Family, font.Path)
	work, err := os.MkdirTemp("", "paperlink-*")
	if err != nil {
		return doc.Options{}, nil, err
	}
	o := doc.Options{Font: font, Paper: doc.PaperByName(cfg.Paper), Work: work, Warnf: a.warnf}
	return o, func() { os.RemoveAll(work) }, nil
}

// selectEntries expands IDs and ranges such as 26-0001..26-0020.
func (a *app) selectEntries(v vault.Vault, operands []string) ([]string, error) {
	if len(operands) == 0 {
		return nil, errors.New("print needs entry numbers, such as 26-0012 or 26-0001..26-0020")
	}
	all, err := v.AllIDs()
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, operand := range operands {
		from, to, isRange := strings.Cut(operand, "..")
		if !isRange {
			to = from
		}
		year, first, ok1 := vault.ParseID(from)
		toYear, last, ok2 := vault.ParseID(to)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("%q is not an entry number (YY-NNNN) or a range", operand)
		}
		if !isRange {
			ids = append(ids, from) // a missing entry is reported when looked up
			continue
		}
		if year != toYear || first > last {
			return nil, fmt.Errorf("range %q must go upwards within one year", operand)
		}
		present := map[int]bool{}
		for _, id := range all {
			if y, s, _ := vault.ParseID(id); y == year {
				present[s] = true
			}
		}
		var missing []string
		found := 0
		for seq := first; seq <= last; seq++ {
			if present[seq] {
				ids = append(ids, vault.FormatID(year, seq))
				found++
			} else {
				missing = append(missing, vault.FormatID(year, seq))
			}
		}
		if found == 0 {
			return nil, fmt.Errorf("no entry in range %s", operand)
		}
		if len(missing) > 0 {
			if len(missing) > 10 {
				missing = append(missing[:10], fmt.Sprintf("and %d more", len(missing)-10))
			}
			a.warnf("not in the vault, skipped: %s", strings.Join(missing, ", "))
		}
	}
	return ids, nil
}

// outsideVault refuses output paths inside the vault: it holds no print PDFs.
func outsideVault(v vault.Vault, path string) error {
	if v.Within(path) {
		return fmt.Errorf("%s is inside the vault; choose another place with --out", path)
	}
	return nil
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
