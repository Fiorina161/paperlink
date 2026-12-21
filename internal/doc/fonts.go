package doc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"codeberg.org/go-pdf/fpdf"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/text/unicode/norm"
)

// Families in order of preference.
var families = []string{"Helvetica Neue", "Helvetica", "Arial", "Liberation Sans", "DejaVu Sans"}

// The entry number on the cover is set in this family where it is installed.
const numberFamily = "Arial Black"

// Monospace families for code and plain text, in order of preference.
var monoFamilies = []string{"Menlo", "Consolas", "Courier New", "Liberation Mono", "DejaVu Sans Mono"}

var styles = []string{"", "B", "I", "BI"}

// Font is the sans-serif embedded in every PDF.
type Font struct {
	Family string
	Path   string // file of the regular face
	faces  map[string][]byte
	number *extraFace // numberFamily, or nil
	mono   *extraFace // the first of monoFamilies installed, or nil
	glyphs *sfnt.Font
}

// extraFace is a single regular face used for one purpose.
type extraFace struct {
	data   []byte
	glyphs *sfnt.Font
}

type face struct {
	path   string
	offset int64
}

func fontDirs() []string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return []string{"/System/Library/Fonts", "/Library/Fonts", filepath.Join(home, "Library", "Fonts")}
	case "windows":
		return []string{
			filepath.Join(os.Getenv("WINDIR"), "Fonts"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Windows", "Fonts"),
		}
	}
	return []string{"/usr/share/fonts", "/usr/local/share/fonts",
		filepath.Join(home, ".fonts"), filepath.Join(home, ".local", "share", "fonts")}
}

// FindFont picks the preferred sans-serif that can be embedded.
func FindFont() (*Font, error) { return findFont(fontDirs()) }

func findFont(dirs []string) (*Font, error) {
	found := map[string]map[string]face{} // family -> style -> face
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil // unreadable folders are skipped
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".ttf", ".ttc", ".otf":
				indexFonts(path, found)
			}
			return nil
		})
	}
	for _, family := range families {
		f, err := loadFont(family, found[family])
		if err == nil {
			f.number = f.loadExtra(found[numberFamily], numberID)
			for _, family := range monoFamilies {
				if f.mono = f.loadExtra(found[family], monoID); f.mono != nil {
					break
				}
			}
			return f, nil
		}
	}
	return nil, fmt.Errorf("no usable sans-serif font found (looked for %s in %s); install Liberation Sans or DejaVu Sans",
		strings.Join(families, ", "), strings.Join(dirs, ", "))
}

var styleNames = map[string]string{
	"regular": "", "book": "", "roman": "",
	"bold": "B", "italic": "I", "oblique": "I",
	"bold italic": "BI", "bold oblique": "BI",
}

func indexFonts(path string, found map[string]map[string]face) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()
	offsets := []int64{0}
	var header [12]byte
	if _, err := file.ReadAt(header[:], 0); err != nil {
		return
	}
	if string(header[:4]) == "ttcf" {
		n := binary.BigEndian.Uint32(header[8:])
		if n > 512 {
			return
		}
		table := make([]byte, 4*n)
		if _, err := file.ReadAt(table, 12); err != nil {
			return
		}
		offsets = offsets[:0]
		for i := range n {
			offsets = append(offsets, int64(binary.BigEndian.Uint32(table[4*i:])))
		}
	}
	for _, off := range offsets {
		family, sub, ok := fontName(file, off)
		if !ok || !wantedFamily(family) {
			continue
		}
		style, ok := styleNames[strings.ToLower(sub)]
		if !ok {
			continue
		}
		if found[family] == nil {
			found[family] = map[string]face{}
		}
		if _, dup := found[family][style]; !dup {
			found[family][style] = face{path, off}
		}
	}
}

type table struct {
	tag            string
	checksum       uint32
	offset, length uint32
}

func tables(r io.ReaderAt, off int64) (version []byte, list []table, err error) {
	var header [12]byte
	if _, err := r.ReadAt(header[:], off); err != nil {
		return nil, nil, err
	}
	n := int(binary.BigEndian.Uint16(header[4:]))
	dir := make([]byte, 16*n)
	if _, err := r.ReadAt(dir, off+12); err != nil {
		return nil, nil, err
	}
	for i := range n {
		e := dir[16*i:]
		list = append(list, table{string(e[:4]), binary.BigEndian.Uint32(e[4:]),
			binary.BigEndian.Uint32(e[8:]), binary.BigEndian.Uint32(e[12:])})
	}
	return header[:4], list, nil
}

// fontName reads the English family and subfamily names of one face.
func fontName(r io.ReaderAt, off int64) (family, sub string, ok bool) {
	_, list, err := tables(r, off)
	if err != nil {
		return "", "", false
	}
	for _, t := range list {
		if t.tag != "name" || t.length < 6 || t.length > 1<<20 {
			continue
		}
		data := make([]byte, t.length)
		if _, err := r.ReadAt(data, int64(t.offset)); err != nil {
			return "", "", false
		}
		count, strOff := int(binary.BigEndian.Uint16(data[2:])), int(binary.BigEndian.Uint16(data[4:]))
		names := map[uint16]string{}
		for i := range count {
			if 6+12*i+12 > len(data) {
				break
			}
			rec := data[6+12*i:]
			platform, lang := binary.BigEndian.Uint16(rec), binary.BigEndian.Uint16(rec[4:])
			id := binary.BigEndian.Uint16(rec[6:])
			start := strOff + int(binary.BigEndian.Uint16(rec[10:]))
			end := start + int(binary.BigEndian.Uint16(rec[8:]))
			if (id != 1 && id != 2) || end > len(data) {
				continue
			}
			raw := data[start:end]
			switch {
			case platform == 3 && lang == 0x409: // Windows, US English
				u := make([]uint16, len(raw)/2)
				for j := range u {
					u[j] = binary.BigEndian.Uint16(raw[2*j:])
				}
				names[id] = string(utf16.Decode(u))
			case platform == 1 && lang == 0: // Macintosh, English
				if _, have := names[id]; !have {
					names[id] = string(raw)
				}
			}
		}
		return names[1], names[2], names[1] != ""
	}
	return "", "", false
}

// extract returns one face as a standalone TrueType file, also from a collection.
func extract(f face) ([]byte, error) {
	data, err := os.ReadFile(f.path)
	if err != nil {
		return nil, err
	}
	version, list, err := tables(bytes.NewReader(data), f.offset)
	if err != nil {
		return nil, err
	}
	if string(version) == "OTTO" {
		return nil, errors.New("PostScript outlines are not supported")
	}
	out := make([]byte, 12+16*len(list))
	copy(out, data[f.offset:f.offset+12])
	for i, t := range list {
		if uint64(t.offset)+uint64(t.length) > uint64(len(data)) {
			return nil, errors.New("truncated font")
		}
		e := out[12+16*i:]
		copy(e, t.tag)
		binary.BigEndian.PutUint32(e[4:], t.checksum)
		binary.BigEndian.PutUint32(e[8:], uint32(len(out)))
		binary.BigEndian.PutUint32(e[12:], t.length)
		out = append(out, data[t.offset:t.offset+t.length]...)
		for len(out)%4 != 0 {
			out = append(out, 0)
		}
	}
	return out, nil
}

// loadFont loads a family and checks that the PDF library can embed it.
func loadFont(family string, faces map[string]face) (f *Font, err error) {
	if _, ok := faces[""]; !ok {
		return nil, errors.New("not installed")
	}
	if _, ok := faces["B"]; !ok {
		return nil, errors.New("no bold face")
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("unreadable font: %v", r)
		}
	}()
	f = &Font{Family: family, Path: faces[""].path, faces: map[string][]byte{}}
	for _, style := range styles {
		source, ok := faces[style]
		if !ok { // a missing italic falls back to the upright face
			source = faces[strings.TrimSuffix(style, "I")]
		}
		if f.faces[style], err = extract(source); err != nil {
			return nil, err
		}
	}
	if f.glyphs, err = sfnt.Parse(unicodeCMap(f.faces[""])); err != nil {
		return nil, err
	}
	probe := f.newPDF(Letter)
	probe.AddPage()
	for _, style := range styles {
		probe.SetFont(fontID, style, 10)
		probe.Cell(50, 5, "Probe 26-0012 éàç")
	}
	return f, probe.Output(io.Discard)
}

// unicodeCMap returns a copy of a font in which the older Unicode character map
// identifiers read as Unicode BMP. Helvetica Neue has only such a map, which the
// sfnt package would otherwise reject.
func unicodeCMap(data []byte) []byte {
	data = slices.Clone(data)
	_, list, err := tables(bytes.NewReader(data), 0)
	if err != nil {
		return data
	}
	for _, t := range list {
		start := int(t.offset)
		if t.tag != "cmap" || start+4 > len(data) {
			continue
		}
		for i := range int(binary.BigEndian.Uint16(data[start+2:])) {
			record := start + 4 + 8*i
			if record+4 > len(data) {
				break
			}
			platform := binary.BigEndian.Uint16(data[record:])
			if platform == 0 && binary.BigEndian.Uint16(data[record+2:]) < 3 {
				binary.BigEndian.PutUint16(data[record+2:], 3)
			}
		}
	}
	return data
}

// loadExtra returns the regular face of a family, or nil when it is not
// installed or cannot be embedded.
func (f *Font) loadExtra(faces map[string]face, id string) (e *extraFace) {
	source, ok := faces[""]
	if !ok {
		return nil
	}
	defer func() {
		if recover() != nil {
			e = nil
		}
	}()
	data, err := extract(source)
	if err != nil {
		return nil
	}
	glyphs, err := sfnt.Parse(unicodeCMap(data))
	if err != nil {
		return nil
	}
	probe := f.newPDF(Letter)
	probe.AddPage()
	probe.AddUTF8FontFromBytes(id, "", slices.Clone(data))
	probe.SetFont(id, "", 10)
	probe.Cell(50, 5, "26-0012 Probe")
	if probe.Output(io.Discard) != nil {
		return nil
	}
	return &extraFace{data, glyphs}
}

func wantedFamily(family string) bool {
	return family == numberFamily || slices.Contains(families, family) || slices.Contains(monoFamilies, family)
}

const (
	numberID = "number"
	monoID   = "mono"
)

const fontID = "body"

// newPDF starts a document of the given paper with the font registered.
func (f *Font) newPDF(p Paper) *fpdf.Fpdf {
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: p.W, Ht: p.H}})
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetCellMargin(0)
	for _, style := range styles {
		pdf.AddUTF8FontFromBytes(fontID, style, slices.Clone(f.faces[style]))
	}
	return pdf
}

// Clean makes a string safe to draw: composed accents, and "?" for characters
// the font does not have.
func (f *Font) Clean(s string) string { return f.clean(s, f.glyphs) }

func (f *Font) clean(s string, glyphs *sfnt.Font) string {
	var buf sfnt.Buffer
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r) || r == '\ufeff' || r == '\u200b':
			return -1
		case r > 0xFFFF:
			return '?'
		}
		if g, err := glyphs.GlyphIndex(&buf, r); err != nil || g == 0 {
			return '?'
		}
		return r
	}, norm.NFC.String(s))
}
