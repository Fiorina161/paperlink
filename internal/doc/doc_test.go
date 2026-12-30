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
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/typeset"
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

func testOptions(t *testing.T, warnings *[]string) Options {
	t.Helper()
	font, err := FindFont()
	if err != nil {
		t.Skip(err)
	}
	return Options{Font: font, Paper: Letter, FontSize: 10, Work: t.TempDir(), Res: vault.NewResolver(""),
		Warnf: func(f string, a ...any) { *warnings = append(*warnings, fmt.Sprintf(f, a...)) }}
}

// writeNote stores a note and its files, and returns the note.
func writeNote(t *testing.T, dir, name, content string, files map[string][]byte) vault.Note {
	t.Helper()
	for file, data := range files {
		path := filepath.Join(dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	note, err := vault.ReadNote(path)
	if err != nil {
		t.Fatal(err)
	}
	return note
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

const richNote = `---
id: "26-0012"
title: Mechanic visit, brake replacement — écrou
date: 2026-12-10
source: Garage Dupuis
print: page
files: all
---
`

func richFiles(t *testing.T) map[string][]byte {
	var locked bytes.Buffer
	if err := api.Encrypt(context.Background(), bytes.NewReader(samplePDF()), &locked, model.NewAESConfiguration("", "owner", 256)); err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{
		"01_invoice.pdf":   samplePDF(),
		"02_locked.pdf":    locked.Bytes(),
		"03_photo.jpg":     sidewaysJPEG(t),
		"04_fax.tiff":      twoPageTIFF(),
		"05_notes.txt":     []byte("caf\xe9 (Windows-1252)\n\tindented\n" + strings.Repeat("long line ", 40) + "\fsecond page\n"),
		"06_brakes.html":   []byte("movie"),
		"07_broken.pdf":    []byte("this is not a PDF"),
		"08_letter.docx":   []byte("needs LibreOffice"),
		"09_truncated.jpg": sidewaysJPEG(t)[:200],
		".hidden.pdf":      samplePDF(),
		vault.ConfigFile:   []byte("output: x\n"), // the settings are not a file of a note
		"Sub/inside.pdf":   samplePDF(),           // a folder is not a file of the note
	}
}

func needTypeset(t *testing.T) {
	t.Helper()
	if err := typeset.Available(); err != nil {
		t.Skip(err)
	}
}

// files: all takes every file of the folder of the note; a note without text is not printed itself.
func TestBuildAllFiles(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	t.Setenv("PAPERLINK_SOFFICE", "none")
	n := writeNote(t, t.TempDir(), "Brakes.md", richNote, richFiles(t))
	if !n.All || n.Files != nil {
		t.Fatalf("%+v", n)
	}

	data, pages, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "page.pdf", data)
	// cover 1, invoice 2, locked 2, jpg 1, tiff 2, txt 2 = 10; the note has no text, so it is not listed
	check(t, data, Letter, 10)
	if pages != 10 {
		t.Errorf("Build says %d pages", pages)
	}
	all := strings.Join(warnings, "\n")
	for _, name := range []string{"06_brakes.html", "07_broken.pdf", "08_letter.docx", "09_truncated.jpg"} {
		if !strings.Contains(all, name) {
			t.Errorf("no warning for %s in\n%s", name, all)
		}
	}
	for _, name := range []string{"hidden", "inside", "Brakes.md", vault.ConfigFile} {
		if strings.Contains(all, name) {
			t.Errorf("%s was taken as a file of the note:\n%s", name, all)
		}
	}
	if len(warnings) != 4 {
		t.Errorf("warnings:\n%s", all)
	}

	o.BW, o.Paper = true, A4
	data, _, err = Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "bw-a4.pdf", data)
	check(t, data, A4, 10)
}

func TestListedFiles(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	n := writeNote(t, t.TempDir(), "Mix.md", "---\nfiles: [b.pdf, a.pdf, gone.pdf, ../escape.txt, b.pdf]\n---\n",
		map[string][]byte{"a.pdf": samplePDF(), "b.pdf": samplePDF(), "c.pdf": samplePDF()})
	data, _, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	check(t, data, Letter, 6) // cover, b (2), a (2), padded
	all := strings.Join(warnings, "\n")
	if len(warnings) != 2 || !strings.Contains(all, "gone.pdf") || !strings.Contains(all, "../escape.txt") {
		t.Errorf("warnings:\n%s", all)
	}
}

const richText = `# Repair report

The **front brakes** were *replaced*; see [[Brakes|the garage page]] and [the site](https://example.com).
%% a comment, not printed %%
The ==price== was agreed in advance. 𝗕𝗼𝗹𝗱 letters from a social network. Straße, œuvre, “quotes”.

> [!warning] Heads up
> Kept for the warranty.

- [x] pads
- [ ] discs

![[receipt.png]]

` + "```" + `
qty  part      price
┌──┐ box drawing
` + "```" + `

| Part | Price |
|------|-------|
| Pads | 45,00 € |
`

func TestBuildNoteText(t *testing.T) {
	needTypeset(t)
	var warnings []string
	o := testOptions(t, &warnings)
	dir := t.TempDir()
	o.Res = vault.NewResolver(dir)
	var receipt bytes.Buffer
	if err := pngEncode(&receipt, scan(400, 300)); err != nil {
		t.Fatal(err)
	}
	// the picture lives elsewhere in the vault and is found by name
	n := writeNote(t, filepath.Join(dir, "Documents"), "Brakes.md", "---\nprint: page\nfiles: [a.pdf]\n---\n"+richText,
		map[string][]byte{"a.pdf": samplePDF(), "../Attachments/receipt.png": receipt.Bytes()})
	data, _, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "text.pdf", data)
	check(t, data, Letter, 4) // cover, text, a.pdf (2)
	if len(warnings) != 0 {
		t.Error(warnings)
	}
}

func TestBuildBooklet(t *testing.T) {
	needTypeset(t)
	var warnings []string
	o := testOptions(t, &warnings)
	n := writeNote(t, t.TempDir(), "Guide.md", "---\nprint: booklet\nfiles: [page.pdf]\n---\n# Guide\n\n"+strings.Repeat("Some text in the booklet. ", 400)+"\n",
		map[string][]byte{"page.pdf": samplePDF()})
	data, pages, err := Build(n, vault.Booklet, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "booklet.pdf", data)
	if pages%4 != 0 {
		t.Errorf("%d pages is not a multiple of four", pages)
	}
	check(t, data, Paper{Letter.H, Letter.W}, pages/2) // two pages a side, landscape
	if !strings.Contains(strings.Join(warnings, "\n"), "shrunk") {
		t.Errorf("no warning about the PDF page shrunk to half size: %v", warnings)
	}
}

func TestNoteWithoutProperties(t *testing.T) {
	needTypeset(t)
	var warnings []string
	o := testOptions(t, &warnings)
	n := writeNote(t, t.TempDir(), "Plain note.md", "Just some text.\n", nil)
	data, pages, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	check(t, data, Letter, 2) // cover and text
	if pages != 2 || len(warnings) != 0 {
		t.Error(pages, warnings)
	}
}

func TestEveryNoteStartsOnAFrontSide(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	many := ""
	for i := range 120 {
		many += fmt.Sprintf("  - %03d_page.html\n", i+1)
	}
	n := writeNote(t, t.TempDir(), "Clips.md", "---\nfiles:\n"+many+"---\n", nil)
	data, _, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "clips.pdf", data)
	check(t, data, Letter, 4)
}

func TestLibreOffice(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	if FindOffice() == "" {
		t.Skip("LibreOffice is not installed")
	}
	// LibreOffice reads RTF under any office extension.
	n := writeNote(t, t.TempDir(), "Memo.md", "---\nfiles: [memo.doc]\n---\n",
		map[string][]byte{"memo.doc": []byte(`{\rtf1 A memo converted by LibreOffice.}`)})
	data, _, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	keep(t, "office.pdf", data)
	check(t, data, Letter, 2)
	if len(warnings) != 0 {
		t.Error(warnings)
	}
	if list, _ := os.ReadDir(n.Dir); len(list) != 2 {
		t.Error("LibreOffice wrote into the folder of the note:", list)
	}
}

func TestMacFonts(t *testing.T) {
	if _, err := os.Stat("/System/Library/Fonts/Supplemental/Times New Roman.ttf"); err != nil {
		t.Skip("no Times New Roman")
	}
	font, err := FindFont()
	if err != nil || font.Family != "Times New Roman" {
		t.Fatal(font, err)
	}
	if font.mono == nil {
		t.Error("no monospace font found")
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

func pngEncode(w *bytes.Buffer, img image.Image) error { return png.Encode(w, img) }

func TestFingerprint(t *testing.T) {
	root := t.TempDir()
	res := vault.NewResolver(root)
	s := vault.Defaults()
	note := func(text string) vault.Note {
		return writeNote(t, root, "Note.md", text, nil)
	}
	set := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(root, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set("a.pdf", []byte("one"))
	set("pic.png", []byte("picture"))
	text := "---\nfiles: [a.pdf, gone.pdf]\n---\nText ![[pic.png]] ![](missing.png)\n"
	base := Fingerprint(note(text), vault.Page, s, res, "v1")
	if again := Fingerprint(note(text), vault.Page, s, res, "v1"); again != base {
		t.Error("the fingerprint is not stable")
	}
	changed := func(why, got string) {
		t.Helper()
		if got == base {
			t.Errorf("%s does not change the fingerprint", why)
		}
	}
	changed("the format", Fingerprint(note(text), vault.Booklet, s, res, "v1"))
	changed("the version", Fingerprint(note(text), vault.Page, s, res, "v2"))
	styled := s
	styled.Style = "book"
	changed("the style of the vault", Fingerprint(note(text), vault.Page, styled, res, "v1"))
	for name, mod := range map[string]func(*vault.Settings){
		"paper": func(s *vault.Settings) { s.Paper = "a4" }, "font size": func(s *vault.Settings) { s.FontSize = 11 },
		"bw": func(s *vault.Settings) { s.BW = true },
	} {
		other := s
		mod(&other)
		changed(name, Fingerprint(note(text), vault.Page, other, res, "v1"))
	}
	if same := Fingerprint(note(text), vault.Page, func() vault.Settings { o := s; o.Output = "/elsewhere"; return o }(), res, "v1"); same != base {
		t.Error("the output folder is part of the fingerprint")
	}
	changed("the text", Fingerprint(note(text+"more"), vault.Page, s, res, "v1"))
	set("a.pdf", []byte("two"))
	changed("a listed file", Fingerprint(note(text), vault.Page, s, res, "v1"))
	set("a.pdf", []byte("one"))
	set("pic.png", []byte("another picture"))
	changed("an embedded picture", Fingerprint(note(text), vault.Page, s, res, "v1"))
	set("pic.png", []byte("picture"))
	if got := Fingerprint(note(text), vault.Page, s, res, "v1"); got != base {
		t.Error("restoring the files does not restore the fingerprint")
	}
	set("gone.pdf", []byte("now here"))
	changed("a missing file appearing", Fingerprint(note(text), vault.Page, s, res, "v1"))
}

func TestStamp(t *testing.T) {
	out := filepath.Join(t.TempDir(), "x.pdf")
	if StoredFingerprint(out) != "" {
		t.Error("a fingerprint without a file")
	}
	data, err := Stamp(samplePDF(), "abc123", vault.Booklet)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(data), model.NewDefaultConfiguration())
	if err != nil || ctx.EnsurePageCount() != nil || ctx.PageCount != 2 {
		t.Fatal("the stamped PDF is damaged:", err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := StoredFingerprint(out); got != "abc123" {
		t.Errorf("stored %q", got)
	}
	os.WriteFile(out, []byte("not a pdf"), 0o644)
	if StoredFingerprint(out) != "" {
		t.Error("a fingerprint in a file that is not a PDF")
	}
	if StoredFingerprint(filepath.Join(filepath.Dir(out), "none.pdf")) != "" {
		t.Error("a fingerprint in a missing file")
	}
	props, err := api.Properties(context.Background(), bytes.NewReader(data), nil)
	if err != nil || props[formatKey] != "booklet" {
		t.Errorf("format recorded as %q, %v", props[formatKey], err)
	}
}

func TestNoteWithoutText(t *testing.T) {
	var warnings []string
	o := testOptions(t, &warnings)
	n := writeNote(t, t.TempDir(), "Empty.md", "---\nprint: page\n---\n\n", nil)
	data, _, err := Build(n, vault.Page, o)
	if err != nil {
		t.Fatal(err)
	}
	check(t, data, Letter, 2) // the cover, padded: nothing else
	if len(warnings) != 1 || !strings.Contains(warnings[0], "nothing to print") {
		t.Error(warnings)
	}
}

func TestCoverAlignment(t *testing.T) {
	page := &sheet{lay: PageLayout(Letter, 10)}
	booklet := &sheet{lay: BookletLayout(Letter, 10)}
	if got := page.start(10, 100, 40); got != 70 {
		t.Errorf("a full page is aligned right, got %v", got)
	}
	if got := booklet.start(10, 100, 40); got != 40 {
		t.Errorf("a booklet is centred, got %v", got)
	}
}

func TestListedName(t *testing.T) {
	for name, want := range map[string]string{
		"Brakes.md": "Brakes", "Sub/Notes v1.2.MD": "Sub/Notes v1.2", "scan.pdf": "scan.pdf",
		"readme.txt": "readme.txt", "no extension": "no extension",
	} {
		if got := listedName(name); got != want {
			t.Errorf("%q is listed as %q, want %q", name, got, want)
		}
	}
}

func TestHasFiles(t *testing.T) {
	note := manifestItem{name: "N.md", isNote: true}
	for name, c := range map[string]struct {
		items []manifestItem
		want  bool
	}{
		"nothing":          {nil, false},
		"the note alone":   {[]manifestItem{note}, false},
		"a file":           {[]manifestItem{note, {name: "a.pdf"}}, true},
		"files, no text":   {[]manifestItem{{name: "a.pdf"}}, true},
		"only a lost file": {[]manifestItem{note, {name: "gone.pdf", reason: "missing"}}, true},
	} {
		if got := hasFiles(c.items); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestListFilesLeavesOutMedia(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.pdf", "clip.MP4", "song.mp3", "photo.heic"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list, err := listFiles(vault.Note{Dir: dir, Files: []string{"gone.mov", "../out.wav", "a.pdf"}, All: true})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range list {
		names = append(names, a.name)
	}
	if got := strings.Join(names, " "); got != "a.pdf photo.heic" {
		t.Errorf("listed: %s", got)
	}
}

func TestDocumentTitle(t *testing.T) {
	for name, c := range map[string]struct{ title, body, wantTitle, wantBody string }{
		"note name":       {"", "Text", "N", "Text"},
		"property":        {"T", "Text", "T", "Text"},
		"heading":         {"", "\n# H\nText", "H", "Text"},
		"both the same":   {"H", "# h\nText", "h", "Text"},
		"both, different": {"T", "# H\nText", "T", "# H\nText"},
	} {
		title, body := documentTitle(vault.Note{Name: "N", Title: c.title, Body: c.body})
		if title != c.wantTitle || body != c.wantBody {
			t.Errorf("%s: %q %q", name, title, body)
		}
	}
}
