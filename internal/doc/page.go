package doc

import (
	"bytes"
	"strings"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
)

// Paper is a page size in millimetres.
type Paper struct{ W, H float64 }

// The supported paper sizes.
var (
	Letter = Paper{215.9, 279.4}
	A4     = Paper{210, 297}
)

// PaperByName returns A4 for "a4" and Letter otherwise.
func PaperByName(name string) Paper {
	if name == "a4" {
		return A4
	}
	return Letter
}

// Margins in millimetres. Both sides leave room for hole punching, because the
// binding edge is on the right of the back side in duplex printing.
const (
	marginSide       = 15.0
	marginTop        = 12.0
	marginBottom     = 16.0
	footerFromBottom = 8.0

	rule    = 0.2 // line width, a little over 0.5 pt
	ptToMM  = 25.4 / 72
	leading = 1.35 // line height as a multiple of the font size
)

// run is a piece of text in one style.
type run struct {
	text, style string
}

// sheet lays out text from the top of a page, adding pages as needed.
type sheet struct {
	pdf   *fpdf.Fpdf
	font  *Font
	paper Paper
	y     float64
}

func newSheet(f *Font, p Paper) *sheet {
	s := &sheet{pdf: f.newPDF(p), font: f, paper: p}
	s.pdf.SetLineWidth(rule)
	s.newPage()
	return s
}

func (s *sheet) newPage() {
	s.pdf.AddPage()
	s.y = marginTop
}

func (s *sheet) width() float64  { return s.paper.W - 2*marginSide }
func (s *sheet) bottom() float64 { return s.paper.H - marginBottom }

// need starts a new page unless h millimetres are left on this one.
func (s *sheet) need(h float64) {
	if s.y+h > s.bottom() && s.y > marginTop {
		s.newPage()
	}
}

func (s *sheet) gap(h float64) {
	if s.y > marginTop {
		s.y += h
	}
}

func (s *sheet) stringWidth(text, style string, size float64) float64 {
	s.pdf.SetFont(fontID, style, size)
	return s.pdf.GetStringWidth(text)
}

// wrap breaks styled text into lines no wider than width. Spaces are kept, so
// columns and indentation of plain text survive; long words are split.
func (s *sheet) wrap(runs []run, width, size float64) [][]run {
	var lines [][]run
	var line []run
	used := 0.0
	flush := func() {
		lines = append(lines, line)
		line, used = nil, 0
	}
	add := func(text, style string, w float64) {
		if n := len(line); n > 0 && line[n-1].style == style {
			line[n-1].text += text
		} else {
			line = append(line, run{text, style})
		}
		used += w
	}
	for _, r := range runs {
		for i, part := range strings.Split(s.font.Clean(r.text), "\n") {
			if i > 0 {
				flush()
			}
			for _, word := range words(part) {
				w := s.stringWidth(word, r.style, size)
				space := strings.TrimSpace(word) == ""
				if used+w > width && used > 0 {
					flush()
					if space {
						continue
					}
				}
				for w > width { // split a word, or spaces, wider than the line
					runes := []rune(word)
					n := 1
					for n < len(runes) && s.stringWidth(string(runes[:n+1]), r.style, size) <= width {
						n++
					}
					add(string(runes[:n]), r.style, width)
					flush()
					word = string(runes[n:])
					w = s.stringWidth(word, r.style, size)
				}
				if word != "" {
					add(word, r.style, w)
				}
			}
		}
	}
	return append(lines, line)
}

// words splits a string into alternating runs of spaces and non-spaces.
func words(s string) []string {
	var out []string
	start, wasSpace := 0, false
	for i, r := range s {
		space := unicode.IsSpace(r)
		if i > 0 && space != wasSpace {
			out = append(out, s[start:i])
			start = i
		}
		wasSpace = space
	}
	if s != "" {
		out = append(out, s[start:])
	}
	return out
}

// line draws one wrapped line with its top at y.
func (s *sheet) line(x, y float64, line []run, size float64) {
	for _, r := range line {
		s.pdf.SetFont(fontID, r.style, size)
		s.pdf.Text(x, y+size*ptToMM, r.text)
		x += s.pdf.GetStringWidth(r.text)
	}
}

// flow writes styled text indented by indent, across pages. It calls each, if
// given, for every line drawn.
func (s *sheet) flow(runs []run, indent, size float64, each func(top, height float64)) {
	h := size * ptToMM * leading
	for _, line := range s.wrap(runs, s.width()-indent, size) {
		s.need(h)
		if each != nil {
			each(s.y, h)
		}
		s.line(marginSide+indent, s.y, line, size)
		s.y += h
	}
}

func (s *sheet) bytes() ([]byte, error) {
	var buf bytes.Buffer
	err := s.pdf.Output(&buf)
	return buf.Bytes(), err
}
