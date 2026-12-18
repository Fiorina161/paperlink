package doc

import (
	"context"
	"errors"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// copier copies objects from one document into another, each only once.
type copier struct {
	src, dst *model.Context
	seen     map[int]types.IndirectRef
}

func newCopier(src, dst *model.Context) *copier {
	return &copier{src, dst, map[int]types.IndirectRef{}}
}

func (c *copier) object(o types.Object, depth int) (types.Object, error) {
	if depth > 200 {
		return nil, errors.New("objects nested too deeply")
	}
	switch o := o.(type) {
	case types.IndirectRef:
		nr := o.ObjectNumber.Value()
		if ref, ok := c.seen[nr]; ok {
			return ref, nil
		}
		target, err := c.src.Dereference(o)
		if err != nil || target == nil {
			return nil, err
		}
		if d, ok := target.(types.Dict); ok {
			// Following a link to a page would drag in the whole document.
			if t := d.Type(); t != nil && (*t == "Page" || *t == "Pages") {
				return nil, nil
			}
		}
		ref, err := c.dst.IndRefForNewObject(types.Dict{})
		if err != nil {
			return nil, err
		}
		c.seen[nr] = *ref // reserved first, so that cycles end here
		copied, err := c.object(target, depth+1)
		if err != nil {
			return nil, err
		}
		c.dst.Table[ref.ObjectNumber.Value()].Object = copied
		return *ref, nil
	case types.Dict:
		out := types.Dict{}
		for k, v := range o {
			if k == "Parent" {
				continue
			}
			copied, err := c.object(v, depth+1)
			if err != nil {
				return nil, err
			}
			if copied != nil {
				out[k] = copied
			}
		}
		return out, nil
	case types.Array:
		out := make(types.Array, len(o))
		for i, v := range o {
			copied, err := c.object(v, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = copied
		}
		return out, nil
	case types.StreamDict:
		d, err := c.object(o.Dict, depth+1)
		if err != nil {
			return nil, err
		}
		out := o
		out.Dict = d.(types.Dict)
		if out.Raw == nil && out.Content != nil {
			if err := out.Encode(); err != nil {
				return nil, err
			}
		}
		length := int64(len(out.Raw))
		out.StreamLength, out.StreamLengthObjNr = &length, nil
		out.Dict["Length"] = types.Integer(length)
		return out, nil
	}
	return o, nil
}

func (c *copier) number(o types.Object) (float64, error) {
	return c.src.DereferenceNumber(o)
}

func (c *copier) numbers(o types.Object, n int) ([]float64, error) {
	a, err := c.src.DereferenceArray(o)
	if err != nil {
		return nil, err
	}
	if len(a) != n {
		return nil, errors.New("malformed array")
	}
	out := make([]float64, n)
	for i, v := range a {
		if out[i], err = c.number(v); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// page copies page nr as a form that can be drawn at any size.
func (c *copier) page(nr int) (*sourcePage, error) {
	d, _, attrs, err := c.src.PageDict(context.Background(), nr, false)
	if err != nil {
		return nil, err
	}
	if d == nil || attrs.MediaBox == nil {
		return nil, errors.New("page without a size")
	}
	box := attrs.MediaBox
	llx, lly, urx, ury := box.LL.X, box.LL.Y, box.UR.X, box.UR.Y
	if crop := attrs.CropBox; crop != nil {
		llx, lly = max(llx, crop.LL.X), max(lly, crop.LL.Y)
		urx, ury = min(urx, crop.UR.X), min(ury, crop.UR.Y)
	}
	if urx-llx < 1 || ury-lly < 1 {
		return nil, errors.New("page without a size")
	}

	var content []byte
	if d["Contents"] != nil {
		content, err = c.src.PageContent(d, nr)
		if err != nil && !errors.Is(err, model.ErrNoContent) {
			return nil, err
		}
	}
	resources := d["Resources"]
	if resources == nil && attrs.Resources != nil {
		resources = attrs.Resources
	}
	extra := types.Dict{
		"Type":    types.Name("XObject"),
		"Subtype": types.Name("Form"),
		"BBox":    types.NewNumberArray(llx, lly, urx, ury),
	}
	for key, value := range map[string]types.Object{"Resources": resources, "Group": d["Group"]} {
		copied, err := c.object(value, 0)
		if err != nil {
			return nil, err
		}
		if copied != nil {
			extra[key] = copied
		}
	}
	form, err := newStream(c.dst, content, extra)
	if err != nil {
		return nil, err
	}
	p := &sourcePage{form: *form, llx: llx, lly: lly, w: urx - llx, h: ury - lly, rotate: attrs.Rotate}
	c.annotations(d, p)
	return p, nil
}

// annotations keeps what is visible on top of the page: filled form fields,
// signatures, stamps and comments. A damaged annotation is left out.
func (c *copier) annotations(page types.Dict, p *sourcePage) {
	list, err := c.src.DereferenceArray(page["Annots"])
	if err != nil {
		return
	}
	for _, item := range list {
		ref, m, err := c.annotation(item)
		if err == nil && ref != nil {
			p.annotations = append(p.annotations, *ref)
			p.annotationMatrix = append(p.annotationMatrix, m)
		}
	}
}

func (c *copier) annotation(item types.Object) (*types.IndirectRef, matrix, error) {
	var m matrix
	a, err := c.src.DereferenceDict(item)
	if err != nil || a == nil {
		return nil, m, err
	}
	const hidden, noView = 2, 32
	if flags := a.IntEntry("F"); flags != nil && *flags&(hidden|noView) != 0 {
		return nil, m, nil
	}
	appearances, err := c.src.DereferenceDict(a["AP"])
	if err != nil || appearances == nil {
		return nil, m, err
	}
	normal := appearances["N"]
	resolved, err := c.src.Dereference(normal)
	if err != nil {
		return nil, m, err
	}
	if states, ok := resolved.(types.Dict); ok { // one appearance per state
		state := a.NameEntry("AS")
		if state == nil || states[*state] == nil {
			return nil, m, nil
		}
		normal = states[*state]
	}
	sd, _, err := c.src.DereferenceStreamDict(normal)
	if err != nil || sd == nil {
		return nil, m, err
	}
	rect, err := c.numbers(a["Rect"], 4)
	if err != nil {
		return nil, m, err
	}
	bbox, err := c.numbers(sd.Dict["BBox"], 4)
	if err != nil {
		return nil, m, err
	}
	t := []float64{1, 0, 0, 1, 0, 0}
	if sd.Dict["Matrix"] != nil {
		if t, err = c.numbers(sd.Dict["Matrix"], 6); err != nil {
			return nil, m, err
		}
	}
	// Scale the transformed bounding box of the appearance onto the rectangle.
	var xs, ys []float64
	for _, x := range []float64{bbox[0], bbox[2]} {
		for _, y := range []float64{bbox[1], bbox[3]} {
			xs = append(xs, t[0]*x+t[2]*y+t[4])
			ys = append(ys, t[1]*x+t[3]*y+t[5])
		}
	}
	x0, x1 := min(xs[0], xs[1], xs[2], xs[3]), max(xs[0], xs[1], xs[2], xs[3])
	y0, y1 := min(ys[0], ys[1], ys[2], ys[3]), max(ys[0], ys[1], ys[2], ys[3])
	if x1 <= x0 || y1 <= y0 {
		return nil, m, nil
	}
	sx := (max(rect[0], rect[2]) - min(rect[0], rect[2])) / (x1 - x0)
	sy := (max(rect[1], rect[3]) - min(rect[1], rect[3])) / (y1 - y0)
	m = matrix{sx, 0, 0, sy, min(rect[0], rect[2]) - x0*sx, min(rect[1], rect[3]) - y0*sy}

	ref, ok := normal.(types.IndirectRef)
	if !ok {
		return nil, m, errors.New("appearance is not a stream reference")
	}
	copied, err := c.object(ref, 0)
	if err != nil {
		return nil, m, err
	}
	out, ok := copied.(types.IndirectRef)
	if !ok {
		return nil, m, nil
	}
	if entry := c.dst.Table[out.ObjectNumber.Value()]; entry != nil {
		if form, ok := entry.Object.(types.StreamDict); ok {
			form.Dict["Type"], form.Dict["Subtype"] = types.Name("XObject"), types.Name("Form")
		}
	}
	return &out, m, nil
}
