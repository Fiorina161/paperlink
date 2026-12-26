package typeset

import (
	_ "embed"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

//go:embed style.lua
var styleFilter []byte

// A face is one choice of font for a style: the files of a font that comes with
// TeX, or the name of an installed family.
type face struct {
	family string
	// File names without the style suffix, and the suffixes of the regular,
	// italic, bold and bold italic files. Empty for an installed family.
	stem, ext string
	suffix    [4]string
}

func texFace(stem, ext string, suffix ...string) face {
	f := face{family: stem, stem: stem, ext: ext, suffix: [4]string{"Regular", "Italic", "Bold", "BoldItalic"}}
	copy(f.suffix[:], suffix)
	return f
}

// Style is one of the looks a note can ask for with its style property.
type Style struct {
	Name string
	// The fonts, best first: the one the style is designed with, then look-alikes
	// that come with macOS or Windows, then one that comes with TeX. The first
	// that is there wins.
	text   []face
	mono   []face // nil for the usual code font
	head   []face // headline font, or nil
	size   int    // body size in points that the other sizes are designed for
	spread float64
	// Margins of full pages in inches: top, right, bottom, left.
	margins [4]float64
}

// Booklet pages have the same narrow margin in every style, a little more at
// the bottom for the page stamp.
const bookletMargin = 0.6

// The suffixes of the TeX Gyre fonts are in lower case.
func gyreFace(name string) face {
	return texFace("texgyre"+name, ".otf", "regular", "italic", "bold", "bolditalic")
}

func installed(families ...string) []face {
	var faces []face
	for _, f := range families {
		faces = append(faces, face{family: f})
	}
	return faces
}

// chain is the font of TeX, if any, then installed families, then TeX fallbacks.
func chain(first []face, families []face, last ...face) []face {
	return slices.Concat(first, families, last)
}

var styles = []*Style{
	{Name: "book", size: 12, spread: 1.13, margins: [4]float64{1, 1.75, 0.85, 1.35},
		text: chain([]face{texFace("EBGaramond", ".otf")},
			installed("EB Garamond", "Garamond", "Hoefler Text", "Baskerville"), gyreFace("pagella"))},
	{Name: "margin", size: 13, spread: 1.15, margins: [4]float64{1, 2.75, 0.9, 0.75},
		text: chain([]face{texFace("Spectral", ".ttf", "Light", "LightItalic", "SemiBold", "SemiBoldItalic")},
			installed("Spectral", "Charter", "Cambria"), gyreFace("schola"))},
	{Name: "manual", size: 12, spread: 1.13, margins: [4]float64{0.9, 0.85, 0.85, 0.85},
		text: chain([]face{texFace("IBMPlexSans", ".otf")},
			installed("IBM Plex Sans", "Helvetica Neue", "Segoe UI", "Arial"), gyreFace("heros")),
		mono: chain([]face{texFace("IBMPlexMono", ".otf")},
			installed("IBM Plex Mono", "Menlo", "Consolas", "DejaVu Sans Mono"), gyreFace("cursor"))},
	{Name: "journal", size: 13, spread: 1.12, margins: [4]float64{1, 0.8, 0.85, 0.8},
		text: chain([]face{texFace("OldStandard", ".otf")},
			installed("Old Standard TT", "Century Schoolbook"), gyreFace("schola"))},
	{Name: "swiss", size: 12, spread: 1.15, margins: [4]float64{0.8, 0.7, 0.85, 2.55},
		text: chain([]face{texFace("Inter", ".otf")},
			installed("Inter", "Helvetica Neue", "Arial"), gyreFace("heros"))},
	{Name: "typewriter", size: 12, spread: 1.15, margins: [4]float64{1, 1, 1, 1},
		text: chain(nil, installed("Courier Prime", "Courier New"), gyreFace("cursor")),
		mono: chain(nil, installed("Courier Prime", "Courier New"), gyreFace("cursor"))},
	{Name: "quiet", size: 12, spread: 1.55, margins: [4]float64{1.6, 2.6, 1.2, 1.15},
		text: chain(nil, installed("Shippori Mincho", "Hiragino Mincho ProN", "Yu Mincho", "Noto Serif CJK JP"), gyreFace("termes"))},
	{Name: "zine", size: 12, spread: 1.15, margins: [4]float64{0.8, 0.8, 0.85, 0.8},
		text: chain(nil, installed("Special Elite", "American Typewriter", "Courier New"), gyreFace("cursor")),
		head: chain(nil, installed("Anton", "Impact"),
			texFace("texgyreheroscn", ".otf", "bold", "bolditalic", "bold", "bolditalic"))},
}

// NoStyle is the style value that asks for the usual look.
const NoStyle = "none"

// ChooseStyle returns the style of a note: the one it names, else that of the
// vault. It is nil for none. known is false when the note names a style that
// does not exist, and the vault's is used instead.
func ChooseStyle(note, vault string) (style *Style, known bool) {
	note = strings.TrimSpace(note)
	switch {
	case strings.EqualFold(note, NoStyle):
		return nil, true
	case note == "":
		return StyleByName(vault), true
	}
	if s := StyleByName(note); s != nil {
		return s, true
	}
	return StyleByName(vault), false
}

// StyleByName returns the style of that name, or nil.
func StyleByName(s string) *Style {
	s = strings.TrimSpace(s)
	for _, st := range styles {
		if strings.EqualFold(s, st.Name) {
			return st
		}
	}
	return nil
}

// StyleNames lists the names of the styles.
func StyleNames() string {
	names := make([]string, len(styles))
	for i, s := range styles {
		names[i] = s.Name
	}
	return strings.Join(names, ", ")
}

// look is a style with the fonts found on this machine.
type look struct {
	*Style
	name, monoName       string // families, for diagrams; "" for the usual ones
	covered, monoCovered func(rune) bool
	fonts                string // LaTeX that selects them
}

// find returns the first face that is installed or comes with TeX, with the
// path of its regular file when it comes with TeX.
func find(faces []face, have map[string]bool) (face, string, bool) {
	for _, f := range faces {
		if f.stem == "" {
			if have[strings.ToLower(f.family)] {
				return f, "", true
			}
		} else if out, err := exec.Command("kpsewhich", f.stem+"-"+f.suffix[0]+f.ext).Output(); err == nil {
			return f, strings.TrimSpace(string(out)), true
		}
	}
	return face{}, "", false
}

// fontspec returns the arguments that select a face.
func (f face) fontspec() string {
	if f.stem == "" {
		return "{" + f.family + "}"
	}
	return fmt.Sprintf("{%s}[Extension=%s, UprightFont=*-%s, ItalicFont=*-%s, BoldFont=*-%s, BoldItalicFont=*-%s]",
		f.stem, f.ext, f.suffix[0], f.suffix[1], f.suffix[2], f.suffix[3])
}

func fileCoverage(path string) func(rune) bool {
	out, err := exec.Command("fc-query", "--format=%{charset}", path).Output()
	if err != nil {
		return nil
	}
	return charsetPredicate(string(out))
}

// resolve finds the fonts of the style. usualText and usualMono serve where it
// has none of its own, or none that is installed.
func (s *Style) resolve(have map[string]bool, usualText, usualMono string, warnf func(string, ...any)) *look {
	l := &look{Style: s, fonts: fmt.Sprintf("\\setmainfont{%s}\n\\setmonofont{%s}[Scale=%s]\n", usualText, usualMono, monoScale(usualMono))}
	pick := func(command string, faces []face, name *string, covered *func(rune) bool) {
		if faces == nil {
			return
		}
		f, path, ok := find(faces, have)
		if !ok {
			warnf("style %s: none of its fonts is installed; using the usual one", s.Name)
			return
		}
		if name != nil {
			*name = f.family
		}
		if covered != nil {
			if path != "" {
				*covered = fileCoverage(path)
			} else {
				*covered = fontCoverage(f.family)
			}
		}
		spec := f.fontspec()
		if s.head != nil && command == `\newfontfamily\plheadfont` {
			// pandoc would shrink a headline font, with its tall small letters,
			// to the x-height of the text.
			if rest, ok := strings.CutSuffix(spec, "]"); ok {
				spec = rest + ", Scale=1]"
			} else {
				spec += "[Scale=1]"
			}
		}
		l.fonts += command + spec + "\n"
	}
	pick(`\setmainfont`, s.text, &l.name, &l.covered)
	pick(`\setmonofont`, s.mono, &l.monoName, &l.monoCovered)
	if s.head != nil {
		before := len(l.fonts)
		pick(`\newfontfamily\plheadfont`, s.head, nil, nil)
		if len(l.fonts) == before {
			l.fonts += `\newcommand{\plheadfont}{\sffamily}` + "\n"
		}
	}
	return l
}

// geometry is the value of pandoc's geometry variable, for paper in mm.
func (s *Style) geometry(w, h float64, booklet bool) string {
	const inch = 25.4
	m := s.margins
	if booklet {
		m = [4]float64{bookletMargin, bookletMargin, bookletMargin + 0.05, bookletMargin}
	}
	g := fmt.Sprintf("paperwidth=%.2fmm,paperheight=%.2fmm,top=%.2fmm,right=%.2fmm,bottom=%.2fmm,left=%.2fmm",
		w, h, m[0]*inch, m[1]*inch, m[2]*inch, m[3]*inch)
	if !booklet {
		switch s.Name {
		case "margin": // the notes column
			g += ",marginparwidth=48mm,marginparsep=6mm"
		case "swiss": // the section labels, left of the text
			g += ",marginparwidth=40mm,marginparsep=6mm"
		}
	}
	return g
}

// styledTitleBlock puts the title at the head of a styled document; the filter
// draws it. The title is taken literally.
func styledTitleBlock(title string) string {
	long := len([]rune(title)) > 34
	title = latexEscape(strings.Join(strings.Fields(title), " "))
	command := `\pltitle`
	if long {
		command = `\plsmalltitles\pltitle`
	}
	return "```{=latex}\n" + command + "{" + title + "}\n```\n\n"
}

// header is the LaTeX preamble of the style.
func (l *look) header(booklet bool, size int) string {
	var b strings.Builder
	b.WriteString("\n" + l.fonts)
	// \plsize is a size of the design, scaled with the body text.
	fmt.Fprintf(&b, "\\def\\plscale{%.4f}\n", float64(size)/float64(l.size))
	b.WriteString("\\newcommand{\\plsize}[2]{\\fontsize{\\fpeval{#1*\\plscale}}{\\fpeval{#2*\\plscale}}\\selectfont}\n")
	fmt.Fprintf(&b, "\\linespread{%.2f}\\selectfont\n", l.spread)
	b.WriteString(commonStyle)
	b.WriteString(styleHeaders[l.Name])
	if booklet {
		b.WriteString(bookletHeaders[l.Name])
	} else {
		b.WriteString(pageHeaders[l.Name])
	}
	return b.String()
}

const commonStyle = `
\usepackage{xcolor}
\usepackage{booktabs}
\usepackage{longtable,array}
\usepackage{needspace}
\definecolor{plgray}{gray}{0.87}
\setlength{\heavyrulewidth}{0.75pt}\setlength{\lightrulewidth}{0.75pt}
\newif\ifpllong
\newcommand{\plsmalltitles}{\pllongtrue}
\newcommand{\plrule}{\par\noindent\rule{\linewidth}{0.75pt}\par}
`

const indented = `\setlength{\parindent}{1.5em}\setlength{\parskip}{0pt}
`

const ragged = `\AtBeginDocument{\raggedright\setlength{\parskip}{0.6\baselineskip plus 2pt}}
`

// styleHeaders define, for each style, \pltitle, the headings (\plhead with a
// level and a text) and what else sets it apart.
var styleHeaders = map[string]string{
	"book": indented + `\usepackage{lettrine}
\newcommand{\pltitle}[1]{\begin{center}\itshape\plsize{25}{30} #1\end{center}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{1.6\baselineskip}{\centering\ifnum#1=1\addfontfeature{LetterSpace=10}\MakeUppercase{#2}\else\itshape #2\fi\par}\nopagebreak\vspace{0.6\baselineskip}}
`,
	"margin": ragged + `\usepackage{marginnote}
\newcommand{\pltitle}[1]{{\plsize{28}{32} #1\par}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{1.4\baselineskip}{\itshape\ifnum#1=1\Large\else\large\fi #2\par}\nopagebreak\vspace{0.3\baselineskip}}
`,
	"manual": ragged + `\usepackage{tcolorbox}\tcbuselibrary{breakable}
\newcommand{\pltitle}[1]{{\bfseries\plsize{22}{26}\MakeUppercase{#1}\par}\vspace{1mm}\noindent\rule{\linewidth}{2.5pt}\par}
\newtcolorbox{plsection}[1]{breakable, colback=white, colframe=black, colbacktitle=plgray, coltitle=black,
  fonttitle=\ttfamily\bfseries, title={#1}, boxrule=0.6pt, titlerule=0.6pt, arc=0pt, left=3mm, right=3mm,
  before upper={\setlength{\parskip}{0.6\baselineskip}}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\ttfamily\bfseries #2\par}\nopagebreak}
\AtBeginDocument{\ifdefined\plwarning\tcbset{}\renewtcolorbox{plwarning}{breakable, colback=white, colframe=black,
  boxrule=2pt, arc=0pt, left=3mm, right=3mm, before upper={\setlength{\parskip}{0.6\baselineskip}}}\fi}
`,
	"journal": indented + `\usepackage{multicol}\usepackage{fancyhdr}\usepackage{amsmath}
\setlength{\columnseprule}{0.75pt}\setlength{\columnsep}{7mm}
\newcommand{\pltitle}[1]{\markright{#1}\begin{center}\bfseries\itshape\plsize{20}{24} #1\par\vspace{2mm}\rule{18mm}{1.5pt}\end{center}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\centering\scshape #2\par}\nopagebreak\vspace{0.4\baselineskip}}
\pagestyle{fancy}\fancyhf{}\fancyhead[C]{\small\scshape\nouppercase{\rightmark}}
\renewcommand{\headrulewidth}{0.75pt}
`,
	"swiss": ragged + `\usepackage{marginnote}
\newcommand{\plhead}[2]{\par\addvspace{1.4\baselineskip}\plsidelabel{#1}{#2}}
`,
	"typewriter": ragged + `\usepackage[normalem]{ulem}
\newcommand{\pldashes}{\hbox to \linewidth{\cleaders\hbox to 0.6em{\hss-\hss}\hfill}}
\renewcommand{\plrule}{\par\noindent\pldashes\par}
\renewcommand{\toprule}{\noalign{\pldashes}}
\renewcommand{\midrule}{\noalign{\pldashes}}
\renewcommand{\bottomrule}{\noalign{\pldashes}}
\newcommand{\pltitle}[1]{{\uline{#1}\par}\plrule\vspace{\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\ifnum#1=1\uline{\MakeUppercase{#2}}\else\uline{#2}\fi\par}\nopagebreak}
`,
	"quiet": `\AtBeginDocument{\raggedright\setlength{\parskip}{\baselineskip}}
\usepackage{eso-pic}\usepackage{graphicx}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\addfontfeature{LetterSpace=8}#2\par}\nopagebreak}
`,
	"zine": ragged + `\usepackage{graphicx}
% The maths would be shrunk to the letters of the typewriter font.
\AtBeginDocument{\ifdefined\setmathfont\setmathfont{latinmodern-math.otf}[Scale=1]\fi}
\newcommand{\pltilt}[3]{\par\noindent\rotatebox{#1}{\colorbox{black}{\parbox{0.86\linewidth}{\color{white}\plheadfont\raggedright\vspace{2mm}\plsize{#2}{#2}\MakeUppercase{#3}\vspace{2mm}}}}\par}
\newcommand{\pltitle}[1]{\pltilt{2}{40}{#1}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}\pltilt{-1}{18}{#2}\nopagebreak}
`,
}

// pageHeaders are what only full pages have: margin and label columns.
var pageHeaders = map[string]string{
	// Footnotes become notes beside their line.
	"margin": `\newcounter{plnote}
\renewcommand{\footnote}[1]{\stepcounter{plnote}\textsuperscript{\theplnote}\marginnote{\footnotesize\raggedright\textsuperscript{\theplnote}#1}}
`,
	"swiss": `\reversemarginpar
\newcommand{\pltitle}[1]{\begin{addmargin*}[-47mm]{0pt}{\bfseries\ifpllong\plsize{32}{36}\else\plsize{52}{54}\fi\selectfont\raggedright #1\par}\vspace{6mm}\noindent\rule{\linewidth}{4pt}\end{addmargin*}\vspace{\baselineskip}}
\newcounter{pllabel}
\newcommand{\plsidelabel}[2]{\ifnum#1=1\stepcounter{pllabel}\leavevmode\marginnote{\small\bfseries\raggedright\ifnum\value{pllabel}<10 0\fi\thepllabel\ #2}\ignorespaces\else{\bfseries #2\par}\nopagebreak\fi}
`,
	"quiet": `\newcommand{\plvertical}[1]{\rotatebox{-90}{\plsize{24}{24}\addfontfeature{LetterSpace=30}#1}}
\newcommand{\pltitle}[1]{\ifpllong{\plsize{20}{26}\addfontfeature{LetterSpace=8}#1\par}\vspace{2\baselineskip}\else\AddToShipoutPictureFG*{\AtPageUpperLeft{\put(\LenToUnit{\dimexpr\paperwidth-22mm\relax},\LenToUnit{-20mm}){\plvertical{#1}}}}\null\fi}
`,
}

// bookletHeaders replace the columns on the small pages of a booklet.
var bookletHeaders = map[string]string{
	"swiss": `\newcommand{\pltitle}[1]{{\bfseries\plsize{34}{36}\raggedright #1\par}\vspace{3mm}\noindent\rule{\linewidth}{3pt}\par\vspace{\baselineskip}}
\newcounter{pllabel}
\newcommand{\plsidelabel}[2]{\ifnum#1=1\stepcounter{pllabel}{\bfseries\ifnum\value{pllabel}<10 0\fi\thepllabel\ #2\par}\else{\bfseries #2\par}\fi\nopagebreak}
`,
	"quiet": `\newcommand{\pltitle}[1]{{\plsize{20}{24}\addfontfeature{LetterSpace=8}#1\par}\vspace{2\baselineskip}}
`,
}
