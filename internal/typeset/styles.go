package typeset

import (
	_ "embed"
	"fmt"
	"os/exec"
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
	Letter string
	name   string
	text   []face // the first that is there wins
	mono   []face // nil for the usual code font
	head   []face // headline font, or nil
	size   int    // body size in points
	spread float64
	// Margins of full pages in inches: top, right, bottom, left.
	margins [4]float64
}

// Booklet pages have the same narrow margin in every style, a little more at
// the bottom for the page stamp.
const bookletMargin = 0.6

var (
	garamond  = texFace("EBGaramond", ".otf")
	spectral  = texFace("Spectral", ".ttf", "Light", "LightItalic", "SemiBold", "SemiBoldItalic")
	plexSans  = texFace("IBMPlexSans", ".otf")
	plexMono  = texFace("IBMPlexMono", ".otf")
	oldStd    = texFace("OldStandard", ".otf")
	inter     = texFace("Inter", ".otf")
	gyreMono  = texFace("texgyrecursor", ".otf", "regular", "italic", "bold", "bolditalic")
	gyreSerif = texFace("texgyretermes", ".otf", "regular", "italic", "bold", "bolditalic")
)

func installed(family string) face { return face{family: family} }

var styles = []*Style{
	{Letter: "A", name: "book", text: []face{garamond, installed("EB Garamond")}, size: 12, spread: 1.13,
		margins: [4]float64{1, 1.75, 0.85, 1.35}},
	{Letter: "B", name: "margin", text: []face{spectral, installed("Spectral")}, size: 13, spread: 1.15,
		margins: [4]float64{1, 2.75, 0.9, 0.75}},
	{Letter: "C", name: "manual", text: []face{plexSans, installed("IBM Plex Sans")}, mono: []face{plexMono, installed("IBM Plex Mono")},
		size: 12, spread: 1.13, margins: [4]float64{0.9, 0.85, 0.85, 0.85}},
	{Letter: "D", name: "journal", text: []face{oldStd, installed("Old Standard TT")}, size: 13, spread: 1.12,
		margins: [4]float64{1, 0.8, 0.85, 0.8}},
	{Letter: "E", name: "swiss", text: []face{inter, installed("Inter")}, size: 12, spread: 1.15,
		margins: [4]float64{0.8, 0.7, 0.85, 2.55}},
	{Letter: "F", name: "typewriter", text: []face{installed("Courier Prime"), gyreMono}, mono: []face{installed("Courier Prime"), gyreMono},
		size: 12, spread: 1.15, margins: [4]float64{1, 1, 1, 1}},
	{Letter: "G", name: "quiet", text: []face{installed("Shippori Mincho"), gyreSerif}, size: 12, spread: 1.55,
		margins: [4]float64{1.6, 2.6, 1.2, 1.15}},
	{Letter: "H", name: "zine", text: []face{installed("Special Elite"), gyreMono}, head: []face{installed("Anton"), installed("Impact"), inter},
		size: 12, spread: 1.15, margins: [4]float64{0.8, 0.8, 0.85, 0.8}},
}

// StyleByName returns the style for a letter from A to H or for its name, such
// as "book" or "swiss", or nil.
func StyleByName(s string) *Style {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, st := range styles {
		if s == strings.ToLower(st.Letter) || s == st.name {
			return st
		}
	}
	return nil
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
		wanted := faces[0].family
		if !ok {
			warnf("style %s: no font like %s is installed; using the usual one", s.Letter, wanted)
			return
		}
		if f.family != wanted && f.family != faces[len(faces)-1].family || strings.HasPrefix(f.stem, "texgyre") {
			warnf("style %s: %s is not installed; using %s", s.Letter, wanted, f.family)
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
		l.fonts += command + f.fontspec() + "\n"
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
		switch s.Letter {
		case "B": // the notes column
			g += ",marginparwidth=48mm,marginparsep=6mm"
		case "E": // the section labels, left of the text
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
func (l *look) header(booklet bool) string {
	var b strings.Builder
	b.WriteString("\n" + l.fonts)
	fmt.Fprintf(&b, "\\linespread{%.2f}\\selectfont\n", l.spread)
	b.WriteString(commonStyle)
	b.WriteString(styleHeaders[l.Letter])
	if booklet {
		b.WriteString(bookletHeaders[l.Letter])
	} else {
		b.WriteString(pageHeaders[l.Letter])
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
	"A": indented + `\usepackage{lettrine}
\newcommand{\pltitle}[1]{\begin{center}\itshape\fontsize{25}{30}\selectfont #1\end{center}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{1.6\baselineskip}{\centering\ifnum#1=1\addfontfeature{LetterSpace=10}\MakeUppercase{#2}\else\itshape #2\fi\par}\nopagebreak\vspace{0.6\baselineskip}}
`,
	"B": ragged + `\usepackage{marginnote}
\newcommand{\pltitle}[1]{{\fontsize{28}{32}\selectfont #1\par}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{1.4\baselineskip}{\itshape\ifnum#1=1\Large\else\large\fi #2\par}\nopagebreak\vspace{0.3\baselineskip}}
`,
	"C": ragged + `\usepackage{tcolorbox}\tcbuselibrary{breakable}
\newcommand{\pltitle}[1]{{\bfseries\fontsize{22}{26}\selectfont\MakeUppercase{#1}\par}\vspace{1mm}\noindent\rule{\linewidth}{2.5pt}\par}
\newtcolorbox{plsection}[1]{breakable, colback=white, colframe=black, colbacktitle=plgray, coltitle=black,
  fonttitle=\ttfamily\bfseries, title={#1}, boxrule=0.6pt, titlerule=0.6pt, arc=0pt, left=3mm, right=3mm,
  before upper={\setlength{\parskip}{0.6\baselineskip}}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\ttfamily\bfseries #2\par}\nopagebreak}
\AtBeginDocument{\ifdefined\plwarning\tcbset{}\renewtcolorbox{plwarning}{breakable, colback=white, colframe=black,
  boxrule=2pt, arc=0pt, left=3mm, right=3mm, before upper={\setlength{\parskip}{0.6\baselineskip}}}\fi}
`,
	"D": indented + `\usepackage{multicol}\usepackage{fancyhdr}\usepackage{amsmath}
\setlength{\columnseprule}{0.75pt}\setlength{\columnsep}{7mm}
\newcommand{\pltitle}[1]{\markright{#1}\begin{center}\bfseries\itshape\fontsize{20}{24}\selectfont #1\par\vspace{2mm}\rule{18mm}{1.5pt}\end{center}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\centering\scshape #2\par}\nopagebreak\vspace{0.4\baselineskip}}
\pagestyle{fancy}\fancyhf{}\fancyhead[C]{\small\scshape\nouppercase{\rightmark}}
\renewcommand{\headrulewidth}{0.75pt}
`,
	"E": ragged + `\usepackage{marginnote}
\newcommand{\plhead}[2]{\par\addvspace{1.4\baselineskip}\plsidelabel{#1}{#2}}
`,
	"F": ragged + `\usepackage[normalem]{ulem}
\newcommand{\pldashes}{\hbox to \linewidth{\cleaders\hbox to 0.6em{\hss-\hss}\hfill}}
\renewcommand{\plrule}{\par\noindent\pldashes\par}
\renewcommand{\toprule}{\noalign{\pldashes}}
\renewcommand{\midrule}{\noalign{\pldashes}}
\renewcommand{\bottomrule}{\noalign{\pldashes}}
\newcommand{\pltitle}[1]{{\uline{#1}\par}\plrule\vspace{\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\ifnum#1=1\uline{\MakeUppercase{#2}}\else\uline{#2}\fi\par}\nopagebreak}
`,
	"G": `\AtBeginDocument{\raggedright\setlength{\parskip}{\baselineskip}}
\usepackage{eso-pic}\usepackage{graphicx}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}{\addfontfeature{LetterSpace=8}#2\par}\nopagebreak}
`,
	"H": ragged + `\usepackage{graphicx}
\newcommand{\pltilt}[3]{\par\noindent\rotatebox{#1}{\colorbox{black}{\parbox{0.86\linewidth}{\color{white}\plheadfont\raggedright\vspace{2mm}\fontsize{#2}{#2}\selectfont\MakeUppercase{#3}\vspace{2mm}}}}\par}
\newcommand{\pltitle}[1]{\pltilt{2}{40}{#1}\vspace{1.5\baselineskip}}
\newcommand{\plhead}[2]{\par\addvspace{\baselineskip}\pltilt{-1}{18}{#2}\nopagebreak}
`,
}

// pageHeaders are what only full pages have: margin and label columns.
var pageHeaders = map[string]string{
	// Footnotes become notes beside their line.
	"B": `\newcounter{plnote}
\renewcommand{\footnote}[1]{\stepcounter{plnote}\textsuperscript{\theplnote}\marginnote{\footnotesize\raggedright\textsuperscript{\theplnote}#1}}
`,
	"E": `\reversemarginpar
\newcommand{\pltitle}[1]{\begin{addmargin*}[-47mm]{0pt}{\bfseries\ifpllong\fontsize{32}{36}\else\fontsize{52}{54}\fi\selectfont\raggedright #1\par}\vspace{6mm}\noindent\rule{\linewidth}{4pt}\end{addmargin*}\vspace{\baselineskip}}
\newcounter{pllabel}
\newcommand{\plsidelabel}[2]{\ifnum#1=1\stepcounter{pllabel}\leavevmode\marginnote{\small\bfseries\raggedright\ifnum\value{pllabel}<10 0\fi\thepllabel\ #2}\ignorespaces\else{\bfseries #2\par}\nopagebreak\fi}
`,
	"G": `\newcommand{\plvertical}[1]{\rotatebox{-90}{\fontsize{24}{24}\selectfont\addfontfeature{LetterSpace=30}#1}}
\newcommand{\pltitle}[1]{\ifpllong{\fontsize{20}{26}\selectfont\addfontfeature{LetterSpace=8}#1\par}\vspace{2\baselineskip}\else\AddToShipoutPictureFG*{\AtPageUpperLeft{\put(\LenToUnit{\dimexpr\paperwidth-22mm\relax},\LenToUnit{-20mm}){\plvertical{#1}}}}\null\fi}
`,
}

// bookletHeaders replace the columns on the small pages of a booklet.
var bookletHeaders = map[string]string{
	"E": `\newcommand{\pltitle}[1]{{\bfseries\fontsize{34}{36}\selectfont\raggedright #1\par}\vspace{3mm}\noindent\rule{\linewidth}{3pt}\par\vspace{\baselineskip}}
\newcounter{pllabel}
\newcommand{\plsidelabel}[2]{\ifnum#1=1\stepcounter{pllabel}{\bfseries\ifnum\value{pllabel}<10 0\fi\thepllabel\ #2\par}\else{\bfseries #2\par}\fi\nopagebreak}
`,
	"G": `\newcommand{\pltitle}[1]{{\fontsize{20}{24}\selectfont\addfontfeature{LetterSpace=8}#1\par}\vspace{2\baselineskip}}
`,
}
