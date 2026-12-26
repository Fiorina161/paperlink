// Package typeset turns Markdown into PDF pages with pandoc and XeLaTeX, as
// mdbooklet does: Obsidian syntax is rewritten, Mermaid diagrams and unusual
// image formats are converted, and fonts are picked from what is installed.
package typeset

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Fiorina161/paperlink/internal/vault"
	"golang.org/x/text/unicode/norm"
)

// header is what XeLaTeX needs beyond pandoc's template: plain headings, no
// page numbers (paperlink stamps its own), and code that wraps.
const header = `
\usepackage{etoolbox}
\usepackage{fvextra}
\setkomafont{disposition}{\normalfont\bfseries}
\pagestyle{empty}
\usepackage{float}
\floatplacement{figure}{H}
\fvset{breaklines=true,breakanywhere=true}
\RecustomVerbatimEnvironment{verbatim}{Verbatim}{breaklines=true,breakanywhere=true}
\setlength{\parindent}{0pt}\setlength{\parskip}{0.6\baselineskip plus 2pt}
\widowpenalty=10000 \clubpenalty=10000
\raggedbottom
`

// Options describes one Markdown text and the pages to set it on. Lengths are
// in millimetres.
type Options struct {
	Text     string // the Markdown, without its properties
	Title    string // a heading to put before it, like a first-level one
	Dir      string // folder of the source, where its images are looked for
	Res      *vault.Resolver
	Work     string // folder for scratch files
	PaperW   float64
	PaperH   float64
	Side     float64 // left and right margins
	Top      float64
	Bottom   float64
	FontSize int  // points, 8 to 14
	OwnSize  bool // FontSize also rules over the size of the style
	Warnf    func(format string, args ...any)

	KeepBreaks bool   // a line break in the text is a line break on paper
	Style      *Style // the look, or nil for the usual one
	Booklet    bool   // the pages are those of a booklet

	Properties []vault.Property // printed under the title
}

// Available reports whether pandoc and XeLaTeX are installed.
func Available() error {
	var missing []string
	for _, tool := range []string{"pandoc", "xelatex"} {
		if _, err := exec.LookPath(tool); err != nil {
			missing = append(missing, tool)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("%s not found in PATH; the text of a note is typeset with pandoc and XeLaTeX (see the README)", strings.Join(missing, " and "))
	}
	return nil
}

var reMissing = regexp.MustCompile(`Missing character: There is no (.+?) \(U\+([0-9A-Fa-f]+)\) in font ([^!\n]+)`)

// tidy deals with characters that come with text copied from the web and that
// fonts may lack: invisible marks are dropped, and the narrow no-break space
// becomes an ordinary one.
var tidy = strings.NewReplacer("\ufeff", "", "\u200b", "", "\u2060", "", "\u202f", "\u00a0", "\ufe0e", "", "\ufe0f", "")

// Render typesets the text and returns a PDF of pages of the requested size.
func Render(o Options) ([]byte, error) {
	if err := Available(); err != nil {
		return nil, err
	}
	td, err := os.MkdirTemp(o.Work, "typeset")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(td)

	have := installedFamilies()
	text, err := pickFont("serif text", serifFonts, have)
	if err != nil {
		return nil, err
	}
	mono, err := pickFont("monospace", monoFonts, have)
	if err != nil {
		return nil, err
	}
	hdr := filepath.Join(td, "header.tex")
	extra := header
	var look *look
	if o.Style != nil {
		look = o.Style.resolve(have, text, mono, o.Warnf)
		text, mono = cmp.Or(look.name, text), cmp.Or(look.monoName, mono)
	}
	src := renderMermaid(tidy.Replace(o.Text), td, text, o.Warnf)
	src = norm.NFC.String(demath(src))
	src = obsidian(src)
	src = processImages(src, o.Dir, td, o.Res, o.Warnf)
	if strings.Contains(src, calloutBegin) || strings.Contains(src, warningBegin) {
		extra += calloutHeader
	}
	// Code blocks with characters the code font lacks (box drawing...) use a fallback monospace.
	covered := fontCoverage(mono)
	if look != nil && look.monoCovered != nil {
		covered = look.monoCovered
	}
	if miss := missingInCode(src, covered); len(miss) > 0 {
		if fb := pickFallbackMono(mono, miss, have); fb != "" {
			src = fallbackBlocks(src, covered)
			extra += `\newfontfamily\fallbackmono{` + fb + `}[Scale=` + monoScale(fb) + "]\n"
		}
	}
	textCovered := fontCoverage(text)
	if look != nil && look.covered != nil {
		textCovered = look.covered
	}
	block := ""
	if len(o.Properties) > 0 {
		block = propertyBlock(o.Properties, o.Style)
		src = block + src
	}
	extra += fallbackChars(o.Title+src, textCovered, have, fontCoverage)
	if look != nil {
		extra += look.header(o.Booklet)
		if o.Title != "" {
			src = styledTitleBlock(o.Title) + src
		}
	} else if o.Title != "" {
		src = titleBlock(o.Title) + src
	}
	if err := os.WriteFile(hdr, []byte(extra), 0o644); err != nil {
		return nil, err
	}
	input := filepath.Join(td, "input.md")
	if err := os.WriteFile(input, []byte(src), 0o644); err != nil {
		return nil, err
	}
	pages := filepath.Join(td, "pages.pdf")
	from := "markdown+smart-raw_tex" // a backslash is plain text, as in Obsidian (C:\Users...)
	if o.KeepBreaks {
		from += "+hard_line_breaks"
	}
	args := []string{input, "-o", pages, "--verbose", "--pdf-engine=xelatex",
		"-f", from,
		"-H", hdr,
		"--resource-path", o.Dir,
		"-V", "documentclass=scrartcl",
		"-V", "classoption=titlepage=false",
		"-V", "linkcolor=black", "-V", "urlcolor=black"}
	if look == nil {
		args = append(args,
			"-V", fmt.Sprintf("fontsize=%dpt", o.FontSize),
			"-V", "mainfont="+text, "-V", "monofont="+mono,
			"-V", "monofontoptions=Scale="+monoScale(mono),
			"-V", fmt.Sprintf("geometry=paperwidth=%.2fmm,paperheight=%.2fmm,left=%.2fmm,right=%.2fmm,top=%.2fmm,bottom=%.2fmm",
				o.PaperW, o.PaperH, o.Side, o.Side, o.Top, o.Bottom))
	} else {
		filter := filepath.Join(td, "style.lua")
		if err := os.WriteFile(filter, styleFilter, 0o644); err != nil {
			return nil, err
		}
		size := look.size
		if o.OwnSize {
			size = o.FontSize
		}
		args = append(args, "--lua-filter="+filter, "--highlight-style=monochrome",
			"-M", "plstyle="+o.Style.Name, "-M", fmt.Sprintf("plbooklet=%t", o.Booklet),
			"-V", fmt.Sprintf("fontsize=%dpt", size),
			"-V", "geometry="+look.geometry(o.PaperW, o.PaperH, o.Booklet))
	}
	out, err := exec.Command("pandoc", args...).CombinedOutput()
	if err != nil {
		return nil, errors.New("pandoc failed:\n" + tail(string(out), 1500))
	}
	seen := map[string]bool{}
	for _, m := range reMissing.FindAllStringSubmatch(string(out), -1) {
		k := "U+" + strings.ToUpper(m[2])
		if !seen[k] {
			seen[k] = true
			o.Warnf("no glyph for %s %s in %s", m[1], k, strings.TrimSpace(m[3]))
		}
	}
	return os.ReadFile(pages)
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

// titleBlock is raw LaTeX for a centred heading spaced like the first-level
// ones, at 18 pt like the title of the cover.
// The title is taken literally.
func titleBlock(title string) string {
	title = latexEscape(strings.Join(strings.Fields(title), " "))
	return "```{=latex}\n\\begingroup\\renewcommand*{\\raggedsection}{\\centering}\\section*{\\fontsize{18}{22}\\selectfont " + title + "}\\endgroup\n```\n\n"
}

var latexSpecials = strings.NewReplacer(`\`, `\textbackslash{}`, `&`, `\&`, `%`, `\%`, `$`, `\$`, `#`, `\#`,
	`_`, `\_`, `{`, `\{`, `}`, `\}`, `~`, `\textasciitilde{}`, `^`, `\textasciicircum{}`)

func latexEscape(s string) string { return latexSpecials.Replace(s) }
