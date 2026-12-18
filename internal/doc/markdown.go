package doc

import (
	"fmt"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var headingSizes = [...]float64{18, 15, 12.5, 11, 10, 10}

type markdown struct {
	*sheet
	source []byte
}

// markdownPages typesets a Markdown document.
func markdownPages(data []byte, f *Font, p Paper) ([]byte, error) {
	text, err := decodeText(data)
	if err != nil {
		return nil, err
	}
	source := []byte(text)
	m := markdown{newSheet(f, p), source}
	root := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough)).
		Parser().Parse(gtext.NewReader(source))
	m.blocks(root, 0)
	return m.bytes()
}

func (m markdown) blocks(parent ast.Node, indent float64) {
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		m.block(n, indent)
	}
}

func (m markdown) block(n ast.Node, indent float64) {
	switch n := n.(type) {
	case *ast.Heading:
		size := headingSizes[n.Level-1]
		m.gap(3)
		m.need(size * ptToMM * leading * 3) // keep a heading with what follows
		m.flow(m.inline(n, "B"), indent, size, nil)
		m.gap(1.5)
	case *ast.Paragraph:
		m.flow(m.inline(n, ""), indent, textSize, nil)
		m.gap(2)
	case *ast.TextBlock:
		m.flow(m.inline(n, ""), indent, textSize, nil)
	case *ast.List:
		number := n.Start
		for item := n.FirstChild(); item != nil; item = item.NextSibling() {
			marker := "•"
			if n.IsOrdered() {
				marker = fmt.Sprintf("%d.", number)
				number++
			}
			m.need(textSize * ptToMM * leading)
			m.line(marginSide+indent+1, m.y, []run{{marker, ""}}, textSize)
			if item.HasChildren() {
				m.blocks(item, indent+7)
			} else {
				m.y += textSize * ptToMM * leading
			}
		}
		m.gap(2)
	case *ast.Blockquote:
		page, top := m.pdf.PageNo(), m.y
		m.blocks(n, indent+6)
		if m.pdf.PageNo() != page {
			top = marginTop
		}
		x := marginSide + indent + 2
		m.pdf.Line(x, top, x, max(top, m.y-2))
	case *ast.ThematicBreak:
		m.need(6)
		m.pdf.Line(marginSide+indent, m.y+2, marginSide+m.width(), m.y+2)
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
		for _, line := range strings.Split(strings.TrimRight(b.String(), "\n"), "\n") {
			m.flow([]run{{expandTabs(line), ""}}, indent+5, 9, func(top, h float64) {
				x := marginSide + indent + 2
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

// inline collects the styled text of a block.
func (m markdown) inline(parent ast.Node, style string) []run {
	var runs []run
	add := func(text string, style string) { runs = append(runs, run{text, style}) }
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		switch n := n.(type) {
		case *ast.Text:
			value := n.Segment.Value(m.source)
			if !n.IsRaw() {
				value = util.UnescapePunctuations(util.ResolveNumericReferences(util.ResolveEntityNames(value)))
			}
			add(string(value), style)
			switch {
			case n.HardLineBreak():
				add("\n", style)
			case n.SoftLineBreak():
				add(" ", style)
			}
		case *ast.String:
			add(string(n.Value), style)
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
			runs = append(runs, m.inline(n, next)...)
		case *ast.Link:
			label := m.inline(n, style)
			runs = append(runs, label...)
			var plain strings.Builder
			for _, r := range label {
				plain.WriteString(r.text)
			}
			if url := string(n.Destination); url != plain.String() {
				add(" ("+url+")", style) // a paper copy cannot follow links
			}
		case *ast.AutoLink:
			add(string(n.URL(m.source)), style)
		case *ast.Image:
			add("[image: ", style)
			runs = append(runs, m.inline(n, style)...)
			add(" "+string(n.Destination)+"]", style)
		case *ast.RawHTML:
			for i := range n.Segments.Len() {
				segment := n.Segments.At(i)
				add(string(segment.Value(m.source)), style)
			}
		default:
			runs = append(runs, m.inline(n, style)...)
		}
	}
	return runs
}

// table draws equal columns with thin borders.
func (m markdown) table(t *east.Table, indent float64) {
	const size, pad = 9.0, 1.5
	columns := max(1, len(t.Alignments))
	w := (m.width() - indent) / float64(columns)
	h := size * ptToMM * leading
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
			m.need(min(float64(lines-first)*h+2*pad, m.bottom()-marginTop))
			n := min(lines-first, max(1, int((m.bottom()-m.y-2*pad)/h)))
			height := float64(n)*h + 2*pad
			for i := range columns {
				x := marginSide + indent + float64(i)*w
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
