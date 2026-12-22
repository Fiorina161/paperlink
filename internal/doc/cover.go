package doc

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
)

// coverSheet lays out the first page: the title (else what identifies the
// note), the subtitle, date and sender, and the list of every file. On full pages
// everything is aligned right, because fasteners hide the left of the sheet; on a
// booklet it is centred. Page numbers assume a cover of
// coverPages pages.
func coverSheet(n vault.Note, items []manifestItem, coverPages int, o Options, lay Layout) ([]byte, error) {
	s := newSheet(o.Font, lay)
	right := lay.Side + s.width()
	title := cmp.Or(n.Title, n.Label())
	s.bigLine(title, 40)
	if n.Description != "" {
		s.flowCover(strings.Join(strings.Fields(n.Description), " "), "", 14)
		s.gap(3)
	}
	if date := n.DateString(); date != "" {
		s.flowCover(date, "", 18)
	}
	s.gap(4)
	if n.ID != "" && n.ID != title { // a title of its own must not hide the ID
		s.flowCover(n.ID, "A", 13)
	}
	if n.From != "" {
		s.flowCover("From: "+n.From, "", 11)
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
		s.aligned(lay.Side, nameWidth, s.y, []run{{"File", "B"}}, size)
		s.aligned(right-statusWidth, statusWidth, s.y, []run{{"Pages", "B"}}, size)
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
				s.aligned(lay.Side, nameWidth, s.y, names[i], size)
			}
			if i < len(states) {
				s.aligned(right-statusWidth, statusWidth, s.y, states[i], size)
			}
			s.y += h
		}
		s.y += 1.5
	}
	return s.bytes()
}

// start is where something textWidth wide begins in the column of the cover that
// starts at left: centred in it, or ending at its right edge.
func (s *sheet) start(left, width, textWidth float64) float64 {
	if s.lay.Centered {
		return left + (width-textWidth)/2
	}
	return left + width - textWidth
}

// aligned draws one wrapped line in a column of the cover.
func (s *sheet) aligned(left, width, y float64, line []run, size float64) {
	line = slices.Clone(line)
	if n := len(line); n > 0 { // a space left by wrapping would shift the line
		line[n-1].text = strings.TrimRight(line[n-1].text, " ")
	}
	total := 0.0
	for _, r := range line {
		total += s.stringWidth(r.text, r.style, size)
	}
	s.line(s.start(left, width, total), y, line, size)
}

// flowCover writes wrapped text across the width of the cover, and across pages.
func (s *sheet) flowCover(text, style string, size float64) {
	h := size * ptToMM * leading
	for _, line := range s.wrap([]run{{text, style}}, s.width(), size) {
		s.need(h)
		s.aligned(s.lay.Side, s.width(), s.y, line, size)
		s.y += h
	}
}

// bigLine draws the label, the largest thing on the cover, in Arial Black where
// it is installed. It shrinks to fit the line and wraps only as a last resort.
func (s *sheet) bigLine(text string, size float64) {
	text = s.font.Clean(text)
	family, style := fontID, "B"
	if s.black() {
		family, style = numberID, ""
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
		wrapped := "B"
		if s.black() {
			wrapped = "A"
		}
		s.flowCover(text, wrapped, size)
		return
	}
	s.pdf.Text(s.start(s.lay.Side, s.width(), s.pdf.GetStringWidth(text)), s.y+size*ptToMM, text)
	s.y += size * ptToMM * leading
}
