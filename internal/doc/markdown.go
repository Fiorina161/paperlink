package doc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// headingScale gives the size of each heading level relative to the body text.
var headingScale = [...]float64{1.8, 1.5, 1.25, 1.1, 1, 1}

type markdown struct {
	*sheet
	source []byte
	res    *vault.Resolver
	dir    string // folder of the note
	size   float64
	bw     bool
	label  string
	warnf  func(format string, args ...any)
	refs   []string // embedded files that get pages of their own
}

// markdownPages typesets the body of a note. It returns the other files the
// note embeds, to be printed after it.
func markdownPages(n vault.Note, o Options, lay Layout) ([]byte, []string, error) {
	warnf := func(format string, args ...any) { o.Warnf("%s: "+format, append([]any{n.Label()}, args...)...) }
	text, refs := obsidianSyntax(n.Body, warnf)
	m := &markdown{newSheet(o.Font, lay), []byte(text), o.Res, n.Dir, lay.FontSize, o.BW, n.Label(), warnf, nil}
	root := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList)).
		Parser().Parse(gtext.NewReader(m.source))
	m.blocks(root, 0)
	data, err := m.bytes()
	return data, append(refs, m.refs...), err
}

func (m *markdown) lineHeight(size float64) float64 { return size * ptToMM * leading }

func (m *markdown) blocks(parent ast.Node, indent float64) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		m.block(n, indent)
	}
}

func (m *markdown) block(n ast.Node, indent float64) {
	switch n := n.(type) {
	case *ast.Heading:
		size := m.size * headingScale[n.Level-1]
		m.gap(3)
		m.need(m.lineHeight(size) * 3) // keep a heading with what follows
		m.flow(m.inline(n, "B"), indent, size, nil)
		m.gap(1.5)
	case *ast.Paragraph:
		m.paragraph(n, indent)
		m.gap(2)
	case *ast.TextBlock:
		m.paragraph(n, indent)
	case *ast.List:
		number := n.Start
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			marker := "•"
			if n.IsOrdered() {
				marker = fmt.Sprintf("%d.", number)
				number++
			}
			m.need(m.lineHeight(m.size))
			m.line(m.lay.Side+indent+1, m.y, []run{{marker, ""}}, m.size)
			if item.HasChildren() {
				m.blocks(item, indent+7)
			} else {
				m.y += m.lineHeight(m.size)
			}
		}
		m.gap(2)
	case *ast.Blockquote:
		page, top := m.pdf.PageNo(), m.y
		m.blocks(n, indent+6)
		if m.pdf.PageNo() != page {
			top = m.lay.Top
		}
		x := m.lay.Side + indent + 2
		m.pdf.Line(x, top, x, max(top, m.y-2))
	case *ast.ThematicBreak:
		m.need(6)
		m.pdf.Line(m.lay.Side+indent, m.y+2, m.lay.Side+m.width(), m.y+2)
		m.y += 6
	case *ast.FencedCodeBlock, *ast.CodeBlock, *ast.HTMLBlock:
		var b strings.Builder
		for i := range n.Lines().Len() {
			segment := n.Lines().At(i)
			b.Write(segment.Value(m.source))
		}
		if html, ok := n.(*ast.HTMLBlock); ok && html.HasClosure() {
			b.Write(html.ClosureLine.Value(m.source))
		}
		size := m.size * 0.9
		for _, line := range strings.Split(strings.TrimRight(b.String(), "\n"), "\n") {
			m.flow([]run{{expandTabs(line), "M"}}, indent+5, size, func(top, h float64) {
				x := m.lay.Side + indent + 2
				m.pdf.Line(x, top, x, top+h)
			})
		}
		m.gap(2)
	case *east.Table:
		m.table(n, indent)
	default:
		m.blocks(n, indent)
	}
}

// paragraph writes the text of a block. Pictures break the text: they are
// drawn between the lines before and after them.
func (m *markdown) paragraph(parent ast.Node, indent float64) {
	var runs []run
	flush := func() {
		if len(runs) > 0 {
			m.flow(runs, indent, m.size, nil)
			runs = nil
		}
	}
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		if img, ok := n.(*ast.Image); ok && m.kind(img) == localPicture {
			flush()
			m.picture(img, indent)
			continue
		}
		runs = append(runs, m.inlineNode(n, "")...)
	}
	flush()
}

type imageKind int

const (
	localPicture imageKind = iota
	remotePicture
	otherFile // a PDF or document: printed on pages of its own
)

func (m *markdown) kind(img *ast.Image) imageKind {
	dest := string(img.Destination)
	lower := strings.ToLower(dest)
	switch {
	case strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "data:"):
		return remotePicture
	case pictureExt[strings.ToLower(filepath.Ext(strings.SplitN(dest, "#", 2)[0]))]:
		return localPicture
	}
	return otherFile
}

// picture draws an image at its natural size, shrunk to the column if needed.
func (m *markdown) picture(img *ast.Image, indent float64) {
	dest := string(img.Destination)
	path, ok := m.res.Find(m.dir, dest)
	var pic picture
	var err error
	boxW, boxH := m.width()-indent, m.bottom()-m.lay.Top
	if ok {
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			pic, err = pictureFromBytes(data, m.bw, boxW, boxH)
		}
	} else {
		err = fmt.Errorf("file not found")
	}
	if err != nil {
		m.warnf("image %s is not printed: %v", dest, err)
		m.flow([]run{{"[image not printed: " + dest + "]", "I"}}, indent, m.size, nil)
		return
	}
	w := min(boxW, float64(pic.natW)*25.4/96) // natural size at 96 dpi
	h := w * float64(pic.h) / float64(pic.w)
	if h > boxH {
		h, w = boxH, boxH*float64(pic.w)/float64(pic.h)
	}
	m.need(h + 2)
	m.drawPicture(pic, m.lay.Side+indent, m.y, w, h)
	m.y += h + 2
}

// inline collects the styled text of a block.
func (m *markdown) inline(parent ast.Node, style string) []run {
	var runs []run
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		runs = append(runs, m.inlineNode(n, style)...)
	}
	return runs
}

func (m *markdown) inlineNode(n ast.Node, style string) []run {
	one := func(text, style string) []run { return []run{{text, style}} }
	switch n := n.(type) {
	case *ast.Text:
		value := n.Segment.Value(m.source)
		if !n.IsRaw() {
			value = util.UnescapePunctuations(util.ResolveNumericReferences(util.ResolveEntityNames(value)))
		}
		runs := one(string(value), style)
		switch {
		case n.HardLineBreak():
			runs = append(runs, run{"\n", style})
		case n.SoftLineBreak():
			runs = append(runs, run{" ", style})
		}
		return runs
	case *ast.String:
		return one(string(n.Value), style)
	case *ast.CodeSpan:
		var b strings.Builder
		for c := n.FirstChild(); c != nil; c = c.NextSibling() {
			if t, ok := c.(*ast.Text); ok {
				b.Write(t.Segment.Value(m.source))
			}
		}
		return one(strings.ReplaceAll(b.String(), "\n", " "), "M")
	case *ast.Emphasis:
		extra := "I"
		if n.Level == 2 {
			extra = "B"
		}
		next := style
		if !strings.Contains(next, extra) {
			next += extra
		}
		if next == "IB" {
			next = "BI"
		}
		return m.inline(n, next)
	case *ast.Link:
		label := m.inline(n, style)
		var plain strings.Builder
		for _, r := range label {
			plain.WriteString(r.text)
		}
		if url := string(n.Destination); url != plain.String() {
			label = append(label, run{" (" + url + ")", style}) // a paper copy cannot follow links
		}
		return label
	case *ast.AutoLink:
		return one(string(n.URL(m.source)), style)
	case *ast.Image:
		dest := string(n.Destination)
		if m.kind(n) == otherFile {
			m.refs = append(m.refs, dest)
			return nil
		}
		alt := m.inline(n, style)
		alt = append(alt, run{" " + dest + "]", style})
		return append(one("[image: ", style), alt...)
	case *east.TaskCheckBox:
		if n.IsChecked {
			return one("[x] ", style)
		}
		return one("[ ] ", style)
	case *ast.RawHTML:
		var runs []run
		for i := range n.Segments.Len() {
			segment := n.Segments.At(i)
			runs = append(runs, run{string(segment.Value(m.source)), style})
		}
		return runs
	}
	return m.inline(n, style)
}

// table draws equal columns with thin borders.
func (m *markdown) table(t *east.Table, indent float64) {
	size, pad := m.size*0.9, 1.5
	columns := max(1, len(t.Alignments))
	w := (m.width() - indent) / float64(columns)
	h := m.lineHeight(size)
	m.gap(1)
	for row := t.FirstChild(); row != nil; row = row.NextSibling() {
		style := ""
		if _, ok := row.(*east.TableHeader); ok {
			style = "B"
		}
		var cells [][][]run
		lines := 1
		for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
			wrapped := m.wrap(m.inline(cell, style), w-2*pad, size)
			cells = append(cells, wrapped)
			lines = max(lines, len(wrapped))
		}
		// A row taller than what is left of the page continues on the next.
		for first := 0; first < lines; {
			m.need(min(float64(lines-first)*h+2*pad, m.bottom()-m.lay.Top))
			n := min(lines-first, max(1, int((m.bottom()-m.y-2*pad)/h)))
			height := float64(n)*h + 2*pad
			for i := range columns {
				x := m.lay.Side + indent + float64(i)*w
				m.pdf.Rect(x, m.y, w, height, "D")
				if i < len(cells) {
					for j := first; j < min(first+n, len(cells[i])); j++ {
						m.line(x+pad, m.y+pad+float64(j-first)*h, cells[i][j], size)
					}
				}
			}
			m.y += height
			first += n
		}
	}
	m.gap(3)
}
