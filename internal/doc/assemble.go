package doc

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"

	"codeberg.org/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func init() { api.DisableConfigDir() }

// part is the pages one file (or a cover sheet) contributes.
type part struct {
	name  string // for messages
	ctx   *model.Context
	pages int
	// fit shrinks pages of foreign documents inside the margins. Pages laid
	// out here already respect them.
	fit bool
}

func readPart(data []byte, fit bool) (p *part, err error) {
	defer recoverAsError(&err)
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	ctx, err := api.ReadContext(context.Background(), bytes.NewReader(data), conf)
	if err != nil {
		return nil, err
	}
	if err := ctx.EnsurePageCount(); err != nil {
		return nil, err
	}
	if ctx.PageCount < 1 {
		return nil, errors.New("document has no pages")
	}
	// Try every page now, so that a damaged file is reported on the cover
	// instead of failing the whole print.
	scratch, err := blankContext()
	if err != nil {
		return nil, err
	}
	c := newCopier(ctx, scratch)
	for i := 1; i <= ctx.PageCount; i++ {
		if _, err := c.page(i); err != nil {
			return nil, fmt.Errorf("page %d: %w", i, err)
		}
	}
	return &part{"", ctx, ctx.PageCount, fit}, nil
}

func blankContext() (*model.Context, error) {
	pdf := fpdf.New("P", "mm", "Letter", "")
	pdf.AddPage()
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return api.ReadContext(context.Background(), bytes.NewReader(buf.Bytes()), model.NewDefaultConfiguration())
}

func recoverAsError(err *error) {
	if r := recover(); r != nil {
		*err = fmt.Errorf("damaged file: %v", r)
	}
}

// outPage is one page of the result.
type outPage struct {
	part  *part // nil for a blank page
	page  int
	stamp string
}

// assemble draws the stamps on empty pages and places the content under them.
// It also returns the smallest scale at which the pages of each foreign
// document were placed.
func assemble(pages []outPage, f *Font, lay Layout) (result []byte, scales map[*part]float64, err error) {
	defer recoverAsError(&err)
	pdf := f.newPDF(lay.Paper)
	width := lay.Paper.W - 2*lay.Side
	for _, page := range pages {
		pdf.AddPage()
		pdf.SetFont(fontID, "", 9)
		stamp := page.stamp
		for pdf.GetStringWidth(stamp) > width && len(stamp) > 4 { // a very long label
			runes := []rune(stamp)
			stamp = string(runes[:len(runes)-2]) + "…"
		}
		pdf.SetXY(lay.Side, lay.Paper.H-lay.Footer-4)
		pdf.CellFormat(width, 4, stamp, "", 0, "C", false, 0, "")
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, nil, err
	}
	ctx := context.Background()
	base, err := api.ReadContext(ctx, bytes.NewReader(buf.Bytes()), model.NewDefaultConfiguration())
	if err != nil {
		return nil, nil, err
	}
	if err := base.EnsurePageCount(); err != nil {
		return nil, nil, err
	}
	scales = map[*part]float64{}
	copiers := map[*part]*copier{}
	for i, page := range pages {
		if page.part == nil {
			continue
		}
		c := copiers[page.part]
		if c == nil {
			c = newCopier(page.part.ctx, base)
			copiers[page.part] = c
		}
		src, err := c.page(page.page)
		if err != nil {
			return nil, nil, err
		}
		scale, err := place(base, i+1, src, page.part.fit, lay)
		if err != nil {
			return nil, nil, err
		}
		if old, ok := scales[page.part]; !ok || scale < old {
			scales[page.part] = scale
		}
	}
	var out bytes.Buffer
	if err := api.WriteContext(ctx, base, &out); err != nil {
		return nil, nil, err
	}
	return out.Bytes(), scales, nil
}

// matrix is a PDF transformation [a b c d e f].
type matrix [6]float64

func (m matrix) String() string {
	return fmt.Sprintf("%.5f %.5f %.5f %.5f %.5f %.5f", m[0], m[1], m[2], m[3], m[4], m[5])
}

// placement maps a page box, turned clockwise by rotate, onto the target page.
// All lengths are in points. It also returns the scale.
func placement(llx, lly, w, h float64, rotate int, fit bool, lay Layout) (matrix, float64) {
	var m matrix
	vw, vh := w, h // visible size
	switch ((rotate % 360) + 360) % 360 {
	case 90:
		m, vw, vh = matrix{0, -1, 1, 0, 0, w}, h, w
	case 180:
		m = matrix{-1, 0, 0, -1, w, h}
	case 270:
		m, vw, vh = matrix{0, 1, -1, 0, h, 0}, h, w
	default:
		m = matrix{1, 0, 0, 1, 0, 0}
	}
	// Move the box to the origin first.
	m[4] -= m[0]*llx + m[2]*lly
	m[5] -= m[1]*llx + m[3]*lly
	if !fit {
		return m, 1
	}
	const pt = 1 / ptToMM
	boxW := (lay.Paper.W - 2*lay.Side) * pt
	boxH := (lay.Paper.H - lay.Top - lay.Bottom) * pt
	scale := min(1, boxW/vw, boxH/vh)
	for i := range m {
		m[i] *= scale
	}
	m[4] += lay.Side*pt + (boxW-vw*scale)/2
	m[5] += lay.Bottom*pt + (boxH-vh*scale)/2
	return m, scale
}

// sourcePage is a page copied into the target document.
type sourcePage struct {
	form             types.IndirectRef
	llx, lly, w, h   float64
	rotate           int
	annotations      []types.IndirectRef
	annotationMatrix []matrix
}

// place puts a copied page under the stamp of target page nr. It returns the
// scale it was drawn at.
func place(base *model.Context, nr int, src *sourcePage, fit bool, lay Layout) (float64, error) {
	d, _, attrs, err := base.PageDict(context.Background(), nr, false)
	if err != nil {
		return 0, err
	}
	resources := types.Dict{}
	own := d["Resources"]
	if own == nil {
		own = attrs.Resources
	}
	shared, err := base.DereferenceDict(own)
	if err != nil {
		return 0, err
	}
	maps.Copy(resources, shared) // the original is shared by every page
	xobjects := types.Dict{}
	existing, err := base.DereferenceDict(resources["XObject"])
	if err != nil {
		return 0, err
	}
	maps.Copy(xobjects, existing)

	var content strings.Builder
	m, scale := placement(src.llx, src.lly, src.w, src.h, src.rotate, fit, lay)
	xobjects["PlPage"] = src.form
	fmt.Fprintf(&content, "q %s cm /PlPage Do\n", m)
	for i, ref := range src.annotations {
		name := fmt.Sprintf("PlA%d", i)
		xobjects[name] = ref
		fmt.Fprintf(&content, "q %s cm /%s Do Q\n", src.annotationMatrix[i], name)
	}
	content.WriteString("Q\n")
	resources["XObject"] = xobjects
	d["Resources"] = resources

	stream, err := newStream(base, []byte(content.String()), types.Dict{})
	if err != nil {
		return 0, err
	}
	contents := types.Array{*stream}
	switch old := d["Contents"].(type) {
	case types.Array:
		contents = append(contents, old...)
	case nil:
	default:
		contents = append(contents, old)
	}
	d["Contents"] = contents
	return scale, nil
}

func newStream(ctx *model.Context, content []byte, extra types.Dict) (*types.IndirectRef, error) {
	sd, err := ctx.NewStreamDictForBuf(content)
	if err != nil {
		return nil, err
	}
	maps.Copy(sd.Dict, extra)
	if err := sd.Encode(); err != nil {
		return nil, err
	}
	return ctx.IndRefForNewObject(*sd)
}
