package doc

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Fiorina161/paperlink/internal/typeset"
	"github.com/Fiorina161/paperlink/internal/vault"
)

// Options controls how notes are rendered.
type Options struct {
	Font     *Font
	Paper    Paper
	FontSize float64
	BW       bool
	Style    string // the style of notes that name none
	Work     string // scratch folder for LibreOffice
	Res      *vault.Resolver
	Warnf    func(format string, args ...any)

	// Set by Build from the properties of the note, for its text and that of
	// attached Markdown.
	keepBreaks bool
	style      *typeset.Style
	ownSize    bool             // FontSize is that of the note, so it rules over the style
	properties []vault.Property // of the document being typeset
}

// manifestItem is a file as listed on the cover sheet.
type manifestItem struct {
	name   string
	part   *part
	reason string // why it is not in the printout
	isNote bool   // the text of the note itself
}

// attachment is a file printed after the text of the note.
type attachment struct {
	name, path, missing string
}

// Build renders a note: a cover sheet, the text of the note, then every file it
// lists or embeds. A booklet has pages half the size of a sheet, in booklet
// order, two to a side. It returns the PDF and its number of pages.
func Build(n vault.Note, format vault.Format, o Options) (data []byte, pages int, err error) {
	if n.FontSize > 0 {
		o.FontSize, o.ownSize = float64(n.FontSize), true
	}
	lay, multiple := PageLayout(o.Paper, o.FontSize), 2 // the front and back of a sheet
	if format == vault.Booklet {
		lay, multiple = BookletLayout(o.Paper, o.FontSize), 4 // a sheet folded in two
	}
	label := n.Label()
	o.keepBreaks = !n.Wrap
	warnf := func(format string, args ...any) { o.Warnf("%s: "+format, append([]any{label}, args...)...) }

	var known bool
	if o.style, known = typeset.ChooseStyle(n.Style, o.Style); !known {
		warnf("there is no style %q (there are %s and %s); using that of the vault", n.Style, typeset.StyleNames(), typeset.NoStyle)
	}

	var items []manifestItem
	var attachments []attachment
	// The note is the first document, unless it has neither text nor properties
	// of its own.
	if strings.TrimSpace(n.Body) != "" || len(n.Properties) > 0 {
		body, title := n.Body, ""
		// A styled document opens with its title, and so does one that has
		// properties to show under it.
		if o.style != nil || len(n.Properties) > 0 {
			title, body = documentTitle(n)
		}
		own := o
		own.properties = n.Properties
		pdf, err := typesetNote(body, title, n.Dir, own, lay)
		if err != nil {
			return nil, 0, fmt.Errorf("the text of the note: %w", err)
		}
		p, err := readPart(pdf, false)
		if err != nil {
			return nil, 0, err
		}
		p.name = n.Name + ".md"
		items = append(items, manifestItem{name: p.name, part: p, isNote: true})
	}
	more, err := listFiles(n)
	if err != nil {
		return nil, 0, err
	}
	attachments = append(attachments, more...)
	for _, a := range attachments {
		item := manifestItem{name: a.name, reason: a.missing}
		if a.missing == "" {
			p, err := convert(a.path, o, lay)
			if err != nil {
				item.reason = err.Error()
			} else {
				p.name = a.name
				item.part = p
			}
		}
		if item.reason != "" {
			warnf("%s is not in the printout: %s", a.name, item.reason)
		}
		items = append(items, item)
	}

	if len(items) == 0 {
		warnf("no text and no files: nothing to print but the cover sheet")
	}

	// The page ranges depend on the length of the cover, so lay it out again
	// if it turns out longer than one page.
	coverPages := 1
	var cover *part
	for range 3 {
		pdf, err := coverSheet(n, items, coverPages, o, lay)
		if err != nil {
			return nil, 0, err
		}
		if cover, err = readPart(pdf, false); err != nil {
			return nil, 0, err
		}
		if cover.pages == coverPages {
			break
		}
		coverPages = cover.pages
	}

	var out []outPage
	addPart := func(p *part) {
		for i := 1; i <= p.pages; i++ {
			out = append(out, outPage{part: p, page: i})
		}
	}
	addPart(cover)
	for _, item := range items {
		if item.part != nil {
			addPart(item.part)
		}
	}
	for len(out)%multiple != 0 { // so that each document starts on a front side
		out = append(out, outPage{})
	}
	for i := range out {
		out[i].stamp = fmt.Sprintf("%s · p. %d/%d", label, i+1, len(out))
	}

	if format == vault.Booklet {
		out = bookletOrder(out)
	}
	data, scales, err := assemble(out, o.Font, lay)
	if err != nil {
		return nil, 0, err
	}
	if format == vault.Booklet {
		for p, scale := range scales {
			if scale < 0.75 && p.name != "" {
				warnf("%s is shrunk to %.0f%% to fit the booklet page; a full page prints it larger", p.name, scale*100)
			}
		}
		if data, err = twoUp(data, o.Paper); err != nil {
			return nil, 0, err
		}
	}
	return data, len(out), nil
}

// convert turns one file into pages.
func convert(path string, o Options, lay Layout) (p *part, err error) {
	defer recoverAsError(&err)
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
	if reason := Unprintable(path); reason != "" {
		return nil, errors.New(reason)
	}
	kind := KindOf(path)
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
		data, err = imagePages(data, o.Font, lay, o.BW)
	case Text:
		data, err = textPages(data, o.Font, lay)
	case Markdown:
		note := vault.ParseNote(path, data)
		o.properties = note.Properties
		data, err = typesetNote(note.Body, note.Name, note.Dir, o, lay)
	}
	if err != nil {
		return nil, err
	}
	return readPart(data, false)
}

// typesetNote sets Markdown on pages of the layout with pandoc and XeLaTeX,
// under a title if there is one.
func typesetNote(text, title, dir string, o Options, lay Layout) ([]byte, error) {
	return typeset.Render(typeset.Options{
		Text: text, Title: title, Dir: dir, Res: o.Res, Work: o.Work,
		PaperW: lay.Paper.W, PaperH: lay.Paper.H, Side: lay.Side, Top: lay.Top, Bottom: lay.Bottom,
		FontSize: int(lay.FontSize + 0.5), Warnf: o.Warnf,
		KeepBreaks: o.keepBreaks, Style: o.style, Booklet: lay.Centered,
		Properties: o.properties, OwnSize: o.ownSize,
	})
}

// listFiles returns the files of a note, in print order: those of its files
// property, then, for files: all, the others in its folder. Video, sound and the
// like are left out. Names that cannot be used come back with a reason.
func listFiles(n vault.Note) ([]attachment, error) {
	var list []attachment
	seen := map[string]bool{n.Path: true} // a note is not a file of itself
	add := func(name, path string) {
		if !seen[path] && !vault.NoPaper(name) {
			seen[path] = true
			list = append(list, attachment{name: name, path: path})
		}
	}
	for _, name := range n.Files {
		if !filepath.IsLocal(name) && !vault.NoPaper(name) {
			list = append(list, attachment{name: name, missing: "not a file inside the note's folder"})
			continue
		}
		add(name, filepath.Join(n.Dir, name))
	}
	if n.All {
		entries, err := os.ReadDir(n.Dir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries { // sorted by name
			if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") && e.Name() != vault.ConfigFile {
				add(e.Name(), filepath.Join(n.Dir, e.Name()))
			}
		}
	}
	return list, nil
}

// documentTitle returns the title that opens a note and its text without the
// heading that repeats it: the title property, else a first-level heading that
// opens the text, else the name of the note.
func documentTitle(n vault.Note) (title, body string) {
	first, rest, _ := strings.Cut(strings.TrimLeft(n.Body, "\n"), "\n")
	if heading, ok := strings.CutPrefix(first, "# "); ok {
		heading = strings.TrimSpace(heading)
		if n.Title == "" || strings.EqualFold(n.Title, heading) {
			return heading, rest
		}
	}
	return cmp.Or(n.Title, n.Name), n.Body
}
