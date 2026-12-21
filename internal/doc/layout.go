package doc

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

// Layout is the geometry of one printout. All lengths are in millimetres.
type Layout struct {
	Paper    Paper
	Side     float64 // left and right margins
	Top      float64
	Bottom   float64
	Footer   float64 // distance of the page stamp from the bottom edge
	FontSize float64 // body text, in points
}

// PageLayout is for full pages. Both side margins leave room for hole punching,
// because the binding edge is on the right of the back side in duplex printing.
func PageLayout(p Paper, fontSize float64) Layout {
	return Layout{p, 15, 12, 16, 8, fontSize}
}

// BookletLayout is for the pages of a booklet: half a landscape sheet each.
func BookletLayout(p Paper, fontSize float64) Layout {
	return Layout{Paper{p.H / 2, p.W}, 11, 11, 15, 7, fontSize}
}

const (
	rule    = 0.2 // line width, a little over 0.5 pt
	ptToMM  = 25.4 / 72
	leading = 1.35 // line height as a multiple of the font size
)
