package doc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// coverSheet lays out the first page of a master: number, date, title, sender
// and the list of every file. Everything is aligned right, because fasteners
// hide the left of the sheet. Page numbers assume a cover of coverPages pages.
func coverSheet(n vault.Note, items []manifestItem, coverPages int, o Options) ([]byte, error) {
	s := newSheet(o.Font, o.Paper)
	right := marginSide + s.width()
	s.number(n.ID, right, 40)
	if date := n.DateString(); date != "" {
		s.flowRight(date, 18)
	}
	s.gap(4)
	if n.Title != "" {
		s.flowRight(n.Title, 13)
	}
	if n.From != "" {
		s.flowRight("From: "+n.From, 11)
	}
	s.gap(8)

	const size, statusWidth, between = 10.0, 68.0, 4.0
	nameWidth := s.width() - statusWidth - between
	h := size * ptToMM * leading
	line := func() {
		s.pdf.Line(marginSide, s.y, marginSide+s.width(), s.y)
		s.y += 1.5
	}
	header := func() {
		s.lineRight(marginSide+nameWidth, s.y, []run{{"File", "B"}}, size)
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
				s.lineRight(marginSide+nameWidth, s.y, names[i], size)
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
func (s *sheet) flowRight(text string, size float64) {
	h := size * ptToMM * leading
	for _, line := range s.wrap([]run{{text, ""}}, s.width(), size) {
		s.need(h)
		s.lineRight(marginSide+s.width(), s.y, line, size)
		s.y += h
	}
}

// number draws the entry number, the largest thing on the cover.
func (s *sheet) number(id string, right, size float64) {
	family, style := fontID, "B"
	if s.font.number != nil {
		family, style = numberID, ""
		s.pdf.AddUTF8FontFromBytes(family, style, slices.Clone(s.font.number))
	}
	s.pdf.SetFont(family, style, size)
	s.pdf.Text(right-s.pdf.GetStringWidth(id), s.y+size*ptToMM, id)
	s.y += size * ptToMM * leading
}
