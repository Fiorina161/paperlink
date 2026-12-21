package doc

import (
	"bytes"
	"context"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// bookletOrder pads the pages to a multiple of four and returns them in saddle
// stitch order (n, 1, 2, n-1, n-2, 3, ...): taken two at a time, they are the
// sides of the sheets of a booklet. Stamps stay with their pages. Build pads
// them itself, so that the blank pages are numbered too.
func bookletOrder(pages []outPage) []outPage {
	for len(pages)%4 != 0 {
		pages = append(pages, outPage{})
	}
	n := len(pages)
	out := make([]outPage, 0, n)
	for s := range n / 4 {
		out = append(out, pages[n-1-2*s], pages[2*s], pages[2*s+1], pages[n-2-2*s])
	}
	return out
}

// twoUp places two consecutive pages side by side on each landscape sheet.
// Sheets are not rotated, so duplex printing must flip on the short edge.
func twoUp(data []byte, p Paper) (result []byte, err error) {
	defer recoverAsError(&err)
	form := "formsize:LetterL"
	if p == A4 {
		form = "formsize:A4L"
	}
	nup, err := api.PDFNUpConfig(2, form+", border:off, margin:0", nil)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := api.NUp(context.Background(), bytes.NewReader(data), &out, nil, nil, nup, nil); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
