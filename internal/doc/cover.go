package doc

import (
	"fmt"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// coverSheet lays out the first page of a master: number, date, title, sender
// and the list of every file. Page numbers assume a cover of coverPages pages.
func coverSheet(n vault.Note, items []manifestItem, coverPages int, o Options) ([]byte, error) {
	s := newSheet(o.Font, o.Paper)
	s.flow([]run{{n.ID, "B"}}, 0, 40, nil)
	if date := n.DateString(); date != "" {
		s.flow([]run{{date, ""}}, 0, 18, nil)
	}
	s.gap(4)
	if n.Title != "" {
		s.flow([]run{{n.Title, ""}}, 0, 13, nil)
	}
	if n.From != "" {
		s.flow([]run{{"From: " + n.From, ""}}, 0, 11, nil)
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
		s.line(marginSide, s.y, []run{{"File", "B"}}, size)
		s.line(marginSide+nameWidth+between, s.y, []run{{"Pages", "B"}}, size)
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
				s.line(marginSide, s.y, names[i], size)
			}
			if i < len(states) {
				s.line(marginSide+nameWidth+between, s.y, states[i], size)
			}
			s.y += h
		}
		s.y += 1.5
	}
	return s.bytes()
}
