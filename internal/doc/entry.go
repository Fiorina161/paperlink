package doc

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// Options controls how entries are rendered.
type Options struct {
	Font  *Font
	Paper Paper
	BW    bool
	// Booklet lays the result out as a folded booklet, two pages a side.
	Booklet bool
	Work    string // scratch folder for LibreOffice
	Warnf   func(format string, args ...any)
}

// Entry is one vault entry ready to be rendered.
type Entry struct {
	Note vault.Note
	Dir  string
}

// manifestItem is a file as listed on the cover sheet.
type manifestItem struct {
	name   string
	part   *part
	reason string // why it is not in the printout
}

// Build renders the masters of the entries into one PDF. Every master starts
// with a cover sheet and has an even number of pages, so that it begins on a
// front side in duplex printing.
func Build(entries []Entry, o Options) ([]byte, error) {
	var pages []outPage
	for _, e := range entries {
		master, err := master(e, o)
		if err != nil {
			return nil, fmt.Errorf("entry %s: %w", e.Note.ID, err)
		}
		pages = append(pages, master...)
	}
	if !o.Booklet {
		return assemble(pages, o.Font, o.Paper)
	}
	data, err := assemble(bookletOrder(pages), o.Font, o.Paper)
	if err != nil {
		return nil, err
	}
	return twoUp(data, o.Paper)
}

func master(e Entry, o Options) ([]outPage, error) {
	id := e.Note.ID
	warnUnlisted(e, o)
	var items []manifestItem
	for _, name := range e.Note.Files {
		item := manifestItem{name: name}
		p, err := convert(e.Dir, name, o)
		if err != nil {
			item.reason = err.Error()
			o.Warnf("%s: %s is not in the printout: %v", id, name, err)
		}
		item.part = p
		items = append(items, item)
	}
	if len(items) == 0 {
		o.Warnf("%s: the note lists no files", id)
	}

	// The page ranges depend on the length of the cover, so lay it out again
	// if it turns out longer than one page.
	coverPages := 1
	var cover *part
	for range 3 {
		data, err := coverSheet(e.Note, items, coverPages, o)
		if err != nil {
			return nil, err
		}
		if cover, err = readPart(data, false); err != nil {
			return nil, err
		}
		if cover.pages == coverPages {
			break
		}
		coverPages = cover.pages
	}

	var pages []outPage
	add := func(p *part) {
		for i := 1; i <= p.pages; i++ {
			pages = append(pages, outPage{part: p, page: i})
		}
	}
	add(cover)
	for _, item := range items {
		if item.part != nil {
			add(item.part)
		}
	}
	if len(pages)%2 == 1 {
		pages = append(pages, outPage{})
	}
	for i := range pages {
		pages[i].stamp = fmt.Sprintf("%s · p. %d/%d", id, i+1, len(pages))
	}
	return pages, nil
}

// convert turns one file of an entry into pages.
func convert(dir, name string, o Options) (p *part, err error) {
	defer recoverAsError(&err)
	if name != filepath.Base(name) || name == "." || name == ".." {
		return nil, errors.New("not a file name inside the entry")
	}
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("file is missing from the vault")
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	if reason := Unprintable(name); reason != "" {
		return nil, errors.New(reason)
	}
	kind := KindOf(name)
	if kind == Office {
		data, err := officePDF(path, o.Work)
		if err != nil {
			return nil, err
		}
		return readPart(data, true)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	switch kind {
	case PDF:
		return readPart(data, true)
	case Image:
		data, err = imagePages(data, o.Font, o.Paper, o.BW)
	case Text:
		data, err = textPages(data, o.Font, o.Paper)
	case Markdown:
		data, err = markdownPages(data, o.Font, o.Paper)
	}
	if err != nil {
		return nil, err
	}
	return readPart(data, false)
}

// warnUnlisted reports files that were added to the folder but not to the note.
func warnUnlisted(e Entry, o Options) {
	list, err := os.ReadDir(e.Dir)
	if err != nil {
		return
	}
	listed := map[string]bool{e.Note.ID + ".md": true}
	for _, name := range e.Note.Files {
		listed[name] = true
	}
	for _, f := range list {
		if !f.IsDir() && !listed[f.Name()] && f.Name()[0] != '.' {
			o.Warnf("%s: %s is in the folder but not in the note's files list", e.Note.ID, f.Name())
		}
	}
}
