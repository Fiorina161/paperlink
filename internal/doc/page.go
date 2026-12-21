package doc

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"codeberg.org/go-pdf/fpdf"
)

// run is a piece of text in one style: "", "B", "I", "BI", or "M" for monospace.
type run struct {
	text, style string
}

// sheet lays out text from the top of a page, adding pages as needed.
type sheet struct {
	pdf      *fpdf.Fpdf
	font     *Font
	lay      Layout
	y        float64
	monoOn   bool
	numberOn bool
	pictures int
}

func newSheet(f *Font, lay Layout) *sheet {
	s := &sheet{pdf: f.newPDF(lay.Paper), font: f, lay: lay}
	s.pdf.SetMargins(lay.Side, lay.Top, lay.Side)
	s.pdf.SetLineWidth(rule)
	s.newPage()
	return s
}

func (s *sheet) newPage() {
	s.pdf.AddPage()
	s.y = s.lay.Top
}

func (s *sheet) width() float64  { return s.lay.Paper.W - 2*s.lay.Side }
func (s *sheet) bottom() float64 { return s.lay.Paper.H - s.lay.Bottom }

// need starts a new page unless h millimetres are left on this one.
func (s *sheet) need(h float64) {
	if s.y+h > s.bottom() && s.y > s.lay.Top {
		s.newPage()
	}
}

func (s *sheet) gap(h float64) {
	if s.y > s.lay.Top {
		s.y += h
	}
}

// mono reports whether monospace text is available, registering the face on
// first use so that documents without code do not embed it.
func (s *sheet) mono() bool {
	if s.font.mono == nil {
		return false
	}
	if !s.monoOn {
		s.pdf.AddUTF8FontFromBytes(monoID, "", slices.Clone(s.font.mono.data))
		s.monoOn = true
	}
	return true
}

func (s *sheet) setFont(style string, size float64) {
	switch {
	case style == "A" && s.black():
		s.pdf.SetFont(numberID, "", size)
	case style == "A":
		s.pdf.SetFont(fontID, "", size)
	case style == "M" && s.mono():
		s.pdf.SetFont(monoID, "", size)
	case style == "M":
		s.pdf.SetFont(fontID, "", size)
	default:
		s.pdf.SetFont(fontID, style, size)
	}
}

// black registers Arial Black, style "A", and reports whether it is installed.
func (s *sheet) black() bool {
	if s.font.number == nil {
		return false
	}
	if !s.numberOn {
		s.pdf.AddUTF8FontFromBytes(numberID, "", slices.Clone(s.font.number.data))
		s.numberOn = true
	}
	return true
}

func (s *sheet) clean(text, style string) string {
	if style == "A" && s.black() {
		return s.font.clean(text, s.font.number.glyphs)
	}
	if style == "M" && s.mono() {
		return s.font.clean(text, s.font.mono.glyphs)
	}
	return s.font.Clean(text)
}

func (s *sheet) stringWidth(text, style string, size float64) float64 {
	s.setFont(style, size)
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
		for i, part := range strings.Split(s.clean(r.text, r.style), "\n") {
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
		s.setFont(r.style, size)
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
		s.line(s.lay.Side+indent, s.y, line, size)
		s.y += h
	}
}

// drawPicture places a prepared picture.
func (s *sheet) drawPicture(p picture, x, y, w, h float64) {
	s.pictures++
	name := fmt.Sprintf("picture%d", s.pictures)
	options := fpdf.ImageOptions{ImageType: p.kind}
	s.pdf.RegisterImageOptionsReader(name, options, bytes.NewReader(p.data))
	s.pdf.ImageOptions(name, x, y, w, h, false, options, 0, "")
}

func (s *sheet) bytes() ([]byte, error) {
	var buf bytes.Buffer
	err := s.pdf.Output(&buf)
	return buf.Bytes(), err
}
