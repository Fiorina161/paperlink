package doc

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fiorina161/paperlink/internal/vault"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// rawPDF writes a PDF from its objects, numbered from 1; object 1 is the root.
func rawPDF(objects ...string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.6\n")
	var offsets []int
	for i, o := range objects {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

func stream(dict, content string) string {
	return fmt.Sprintf("<< %s /Length %d >>\nstream\n%s\nendstream", dict, len(content), content)
}

// samplePDF has an ordinary page with a filled form field, and a rotated A3 page.
// The resources are inherited from the page tree.
func samplePDF() []byte {
	text := func(s string) string {
		return fmt.Sprintf("2 w 10 10 575 822 re S BT /F 36 Tf 60 760 Td (%s) Tj ET", s)
	}
	return rawPDF(
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 5 0 R] /Count 2 /Resources << /Font << /F 7 0 R >> >> >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents 4 0 R /Annots [8 0 R] >>",
		stream("", text("A4 page, top left")),
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 842 1191] /Rotate 90 /Contents 6 0 R >>",
		stream("", "4 w 20 20 802 1151 re S BT /F 48 Tf 0 1 -1 0 80 60 Tm (A3 turned: reads upright) Tj ET"),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
		"<< /Type /Annot /Subtype /Widget /F 4 /Rect [60 600 360 640] /AP << /N 9 0 R >> >>",
		stream("/Type /XObject /Subtype /Form /BBox [0 0 150 20] /Resources << /Font << /F 7 0 R >> >>",
			"0.5 w 0 0 150 20 re S BT /F 12 Tf 4 6 Td (Filled form field) Tj ET"),
	)
}

// scan draws a page-like picture with a dark bar along its top and a gray box.
func scan(w, h int) *image.Gray {
	img := image.NewGray(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(215) // grayish paper
			switch {
			case y < h/12:
				v = 40
			case x < w/4 && y > h/2 && y < 3*h/4:
				v = 110
			}
			img.SetGray(x, y, color.Gray{v})
		}
	}
	return img
}

// sidewaysJPEG is stored turned left, with the EXIF tag asking to turn it back.
func sidewaysJPEG(t *testing.T) []byte {
	upright := scan(600, 800)
	stored := orient(upright, 8)
	var b bytes.Buffer
	if err := jpeg.Encode(&b, stored, nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	out := []byte{0xff, 0xd8, 0xff, 0xe1, 0, byte(len(exif) + 2)}
	return append(append(out, exif...), b.Bytes()[2:]...)
}

// twoPageTIFF builds an uncompressed grayscale TIFF with two directories.
func twoPageTIFF() []byte {
	le := binary.LittleEndian
	b := []byte("II*\x00\x00\x00\x00\x00")
	link := 4
	for page := range 2 {
		const w, h = 100, 140
		data := len(b)
		for y := range h {
			for x := range w {
				v := byte(255)
				if y/20 <= page && x > 10 && x < 90 && y%20 < 10 {
					v = 0
				}
				b = append(b, v)
			}
		}
		le.PutUint32(b[link:], uint32(len(b)))
		entries := [][2]uint32{{256, w}, {257, h}, {258, 8}, {259, 1}, {262, 1}, {273, uint32(data)}, {277, 1}, {278, h}, {279, w * h}}
		b = le.AppendUint16(b, uint16(len(entries)))
		for _, e := range entries {
			b = le.AppendUint16(b, uint16(e[0]))
			b = le.AppendUint16(b, 4)
			b = le.AppendUint32(b, 1)
			b = le.AppendUint32(b, e[1])
		}
		link = len(b)
		b = le.AppendUint32(b, 0)
	}
	return b
}

const sampleMarkdown = "# Repair report\n\nThe **front brakes** were *replaced*; see [the site](https://example.com) &amp; `code`.\n\n" +
	"- pads\n- discs\n    1. left\n    2. right\n\n> Kept for the warranty.\n\n```\nqty  part      price\n  2  disc     80.00\n```\n\n" +
	"| Part | Price |\n|------|-------|\n| Pads | 45,00 € |\n| A very long description that has to wrap inside its cell of the table | 1 |\n\n---\n\n<div>raw</div>\n"

func testOptions(t *testing.T, warnings *[]string) Options {
	t.Helper()
	font, err := FindFont()
	if err != nil {
		t.Skip(err)
	}
	return Options{Font: font, Paper: Letter, Work: t.TempDir(), Warnf: func(f string, a ...any) {
		*warnings = append(*warnings, fmt.Sprintf(f, a...))
	}}
}

func entryOf(t *testing.T, id string, files map[string][]byte, extra ...string) Entry {
	t.Helper()
	dir := filepath.Join(t.TempDir(), id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	n := vault.Note{ID: id, Title: "Mechanic visit, brake replacement — écrou 🔧", From: "Garage Dupuis",
		Date: time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local)}
	for name, data := range files {
		n.Files = append(n.Files, name)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(n.Files)
	n.Files = append(n.Files, extra...)
	return Entry{n, dir}
}

// check reads a result back and requires every page to have the paper size.
func check(t *testing.T, data []byte, p Paper, pages int) {
	t.Helper()
	conf := model.NewDefaultConfiguration()
	ctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(data), conf)
	if err != nil {
		t.Fatal(err)
	}
	if err := ctx.EnsurePageCount(); err != nil {
		t.Fatal(err)
	}
	if ctx.PageCount != pages {
		t.Errorf("%d pages, want %d", ctx.PageCount, pages)
	}
	dims, err := ctx.PageDims(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range dims {
		if d.Width < p.W/ptToMM-1 || d.Width > p.W/ptToMM+1 || d.Height < p.H/ptToMM-1 || d.Height > p.H/ptToMM+1 {
			t.Errorf("page %d is %.0f x %.0f points", i+1, d.Width, d.Height)
		}
	}
}

// keep saves a result for inspection when PAPERLINK_KEEP names a folder.
func keep(t *testing.T, name string, data []byte) {
	if dir := os.Getenv("PAPERLINK_KEEP"); dir != "" {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBuild(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	t.Setenv("PAPERLINK_SOFFICE", "none")

	var pngData bytes.Buffer
	if err := png.Encode(&pngData, scan(850, 1100)); err != nil {
		t.Fatal(err)
	}
	var encrypted bytes.Buffer
	conf := model.NewAESConfiguration("", "owner", 256)
	if err := api.Encrypt(context.Background(), bytes.NewReader(samplePDF()), &encrypted, conf); err != nil {
		t.Fatal(err)
	}
	e := entryOf(t, "26-0012", map[string][]byte{
		"01_invoice.pdf":   samplePDF(),
		"02_locked.pdf":    encrypted.Bytes(),
		"03_photo.jpg":     sidewaysJPEG(t),
		"04_receipt.png":   pngData.Bytes(),
		"05_fax.tiff":      twoPageTIFF(),
		"06_report.md":     []byte(sampleMarkdown),
		"07_notes.txt":     []byte("caf\xe9 (Windows-1252)\n\tindented\n" + strings.Repeat("long line ", 40) + "\n" + strings.Repeat("x", 300) + "\fsecond page\n"),
		"08_brakes.mov":    []byte("movie"),
		"09_broken.pdf":    []byte("this is not a PDF"),
		"10_letter.docx":   []byte("needs LibreOffice"),
		"11_truncated.jpg": sidewaysJPEG(t)[:200],
	}, "12_gone.pdf", "../escape.txt")

	data, err := Build([]Entry{e}, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "full.pdf", data)
	// cover 1, pdf 2, locked 2, jpg 1, png 1, tiff 2, md 1, txt 2 = 12
	check(t, data, Letter, 12)
	all := strings.Join(warnings, "\n")
	for _, name := range []string{"08_brakes.mov", "09_broken.pdf", "10_letter.docx", "11_truncated.jpg", "12_gone.pdf", "../escape.txt"} {
		if !strings.Contains(all, name) {
			t.Errorf("no warning for %s", name)
		}
	}
	if len(warnings) != 6 {
		t.Errorf("warnings:\n%s", all)
	}

	o.BW, o.Paper = true, A4
	data, err = Build([]Entry{e}, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "bw-a4.pdf", data)
	check(t, data, A4, 12)
}

func TestEveryEntryStartsOnAFrontSide(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	one := entryOf(t, "26-0001", map[string][]byte{"01_a.txt": []byte("a\fb")}) // 3 pages, padded to 4
	two := entryOf(t, "26-0002", map[string][]byte{"01_a.txt": []byte("a")})    // 2 pages
	many := map[string][]byte{}
	for i := range 120 {
		many[fmt.Sprintf("%03d_clip.mp4", i+1)] = nil
	}
	three := entryOf(t, "26-0003", many) // the manifest needs several cover pages
	data, err := Build([]Entry{one, two, three}, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "three.pdf", data)
	check(t, data, Letter, 4+2+4)
}

func TestLibreOffice(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	if FindOffice() == "" {
		t.Skip("LibreOffice is not installed")
	}
	e := entryOf(t, "26-0004", map[string][]byte{"01_table.odt": nil})
	// LibreOffice reads a flat text file under an office extension as text.
	e.Note.Files = []string{"01_memo.doc"}
	if err := os.WriteFile(filepath.Join(e.Dir, "01_memo.doc"), []byte(`{\rtf1 A memo converted by LibreOffice.}`), 0o644); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(e.Dir, "01_table.odt"))
	data, err := Build([]Entry{e}, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "office.pdf", data)
	check(t, data, Letter, 2)
	if len(warnings) != 0 {
		t.Error(warnings)
	}
	if list, _ := os.ReadDir(e.Dir); len(list) != 1 {
		t.Error("LibreOffice wrote into the entry:", list)
	}
}

func TestIndex(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	var rows []IndexRow
	for i := range 60 {
		rows = append(rows, IndexRow{vault.FormatID(26, i+1), "2026-12-10", "Mechanic visit, brake replacement", "Garage Dupuis", "3"})
	}
	rows[1].Title = strings.Repeat("A title long enough to wrap over several lines. ", 4)
	rows[1].From = "An extremely long sender name that wraps too"
	data, err := Index(rows, time.Date(2026, 12, 18, 0, 0, 0, 0, time.Local), o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "index.pdf", data)
	check(t, data, Letter, 2)
}

func TestMacUsesHelveticaNeue(t *testing.T) {
	if _, err := os.Stat("/System/Library/Fonts/HelveticaNeue.ttc"); err != nil {
		t.Skip("no Helvetica Neue")
	}
	font, err := FindFont()
	if err != nil || font.Family != "Helvetica Neue" {
		t.Fatal(font, err)
	}
	if _, err := os.Stat("/System/Library/Fonts/Supplemental/Arial Black.ttf"); err == nil && font.number == nil {
		t.Error("Arial Black is installed but not used for the entry number")
	}
	if got := font.Clean("éàç € 🔧 漢"); got != "éàç € ? ?" {
		t.Errorf("Clean = %q", got)
	}
}

func TestFontFallsThrough(t *testing.T) {
	if _, err := findFont([]string{t.TempDir()}); err == nil {
		t.Error("expected an error without fonts")
	}
}
