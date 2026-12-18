package doc

import (
	"fmt"
	"strconv"
	"time"
)

// IndexRow is one entry in the paper index.
type IndexRow struct {
	ID, Date, Title, From, Files string
}

// Index lays out the list of entries, in the order given.
func Index(rows []IndexRow, generated time.Time, o Options) (result []byte, err error) {
	const size, pad = 9.0, 1.5
	s := newSheet(o.Font, o.Paper)
	widths := []float64{18, 20, 0, 40, 10}
	widths[2] = s.width() - widths[0] - widths[1] - widths[3] - widths[4]
	h := size * ptToMM * leading

	wrapRow := func(cells []string, style string) (wrapped [][][]run, height float64) {
		lines := 1
		for i, cell := range cells {
			w := s.wrap([]run{{cell, style}}, widths[i]-pad, size)
			wrapped = append(wrapped, w)
			lines = max(lines, len(w))
		}
		return wrapped, float64(lines)*h + 1.5
	}
	draw := func(wrapped [][][]run, height float64) {
		x := marginSide
		for i, cell := range wrapped {
			for j, line := range cell {
				left := x
				if i == len(widths)-1 && len(line) > 0 { // numbers align right
					left = x + widths[i] - s.stringWidth(line[0].text, line[0].style, size)
				}
				s.line(left, s.y+float64(j)*h, line, size)
			}
			x += widths[i]
		}
		s.y += height
		s.pdf.Line(marginSide, s.y-0.8, marginSide+s.width(), s.y-0.8)
	}
	header := func() {
		draw(wrapRow([]string{"ID", "Date", "Title", "From", "Files"}, "B"))
	}

	s.flow([]run{{"Index of active documents", "B"}}, 0, 16, nil)
	s.gap(4)
	header()
	for _, row := range rows {
		wrapped, height := wrapRow([]string{row.ID, row.Date, row.Title, row.From, row.Files}, "")
		height = min(height, s.bottom()-marginTop-10)
		if s.y+height > s.bottom() {
			s.newPage()
			header()
		}
		draw(wrapped, height)
	}
	s.gap(3)
	s.flow([]run{{strconv.Itoa(len(rows)) + " entries", ""}}, 0, size, nil)

	data, err := s.bytes()
	if err != nil {
		return nil, err
	}
	content, err := readPart(data, false)
	if err != nil {
		return nil, err
	}
	pages := make([]outPage, content.pages)
	for i := range pages {
		pages[i] = outPage{content, i + 1,
			fmt.Sprintf("Generated %s · p. %d/%d", generated.Format("2006-01-02"), i+1, len(pages))}
	}
	return assemble(pages, o.Font, o.Paper)
}
