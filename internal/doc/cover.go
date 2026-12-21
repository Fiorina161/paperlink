package doc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// coverSheet lays out the first page: what identifies the note, its date, title
// and sender, and the list of every file. Everything is aligned right, because
// fasteners hide the left of the sheet. Page numbers assume a cover of
// coverPages pages.
func coverSheet(n vault.Note, items []manifestItem, coverPages int, o Options, lay Layout) ([]byte, error) {
	s := newSheet(o.Font, lay)
	right := lay.Side + s.width()
	s.bigLine(n.Label(), right, 40)
	if date := n.DateString(); date != "" {
		s.flowRight(date, "", 18)
	}
	s.gap(4)
	if n.Title != "" && n.Title != n.Label() {
		s.flowRight(n.Title, "", 13)
	}
	if n.From != "" {
		s.flowRight("From: "+n.From, "", 11)
	}
	s.gap(8)

	size, between := lay.FontSize, 4.0
	statusWidth := min(68, 0.4*s.width())
	nameWidth := s.width() - statusWidth - between
	h := size * ptToMM * leading
	line := func() {
		s.pdf.Line(lay.Side, s.y, right, s.y)
		s.y += 1.5
	}
	header := func() {
		s.lineRight(lay.Side+nameWidth, s.y, []run{{"File", "B"}}, size)
		s.lineRight(right, s.y, []run{{"Pages", "B"}}, size)
		s.y += h
		line()
	}
	s.need(3 * h)
	header()
	next := coverPages + 1
	for _, item := range items {
		status := "not included: " + item.reason
		if item.part != nil {
			last := next + item.part.pages - 1
			status = fmt.Sprintf("p. %d–%d", next, last)
			if last == next {
				status = fmt.Sprintf("p. %d", next)
			}
			next = last + 1
		}
		names := s.wrap([]run{{item.name, ""}}, nameWidth, size)
		states := s.wrap([]run{{status, ""}}, statusWidth, size)
		rows := max(len(names), len(states))
		page := s.pdf.PageNo()
		s.need(float64(rows)*h + 1.5)
		if s.pdf.PageNo() != page {
			header()
		}
		for i := range rows {
			if i < len(names) {
				s.lineRight(lay.Side+nameWidth, s.y, names[i], size)
			}
			if i < len(states) {
				s.lineRight(right, s.y, states[i], size)
			}
			s.y += h
		}
		s.y += 1.5
	}
	return s.bytes()
}

// lineRight draws one wrapped line so that it ends at right.
func (s *sheet) lineRight(right, y float64, line []run, size float64) {
	line = slices.Clone(line)
	if n := len(line); n > 0 { // a space left by wrapping would shift the line
		line[n-1].text = strings.TrimRight(line[n-1].text, " ")
	}
	for _, r := range line {
		right -= s.stringWidth(r.text, r.style, size)
	}
	s.line(right, y, line, size)
}

// flowRight writes wrapped text aligned right, across pages.
func (s *sheet) flowRight(text, style string, size float64) {
	h := size * ptToMM * leading
	for _, line := range s.wrap([]run{{text, style}}, s.width(), size) {
		s.need(h)
		s.lineRight(s.lay.Side+s.width(), s.y, line, size)
		s.y += h
	}
}

// bigLine draws the label, the largest thing on the cover, in Arial Black where
// it is installed. It shrinks to fit the line and wraps only as a last resort.
func (s *sheet) bigLine(text string, right, size float64) {
	text = s.font.Clean(text)
	family, style := fontID, "B"
	if s.font.number != nil {
		family, style = numberID, ""
		if !s.numberOn {
			s.pdf.AddUTF8FontFromBytes(family, style, slices.Clone(s.font.number.data))
			s.numberOn = true
		}
	}
	const smallest = 18.0
	for ; size > smallest; size -= 2 {
		s.pdf.SetFont(family, style, size)
		if s.pdf.GetStringWidth(text) <= s.width() {
			break
		}
	}
	s.pdf.SetFont(family, style, size)
	if s.pdf.GetStringWidth(text) > s.width() {
		s.flowRight(text, "B", size)
		return
	}
	s.pdf.Text(right-s.pdf.GetStringWidth(text), s.y+size*ptToMM, text)
	s.y += size * ptToMM * leading
}
