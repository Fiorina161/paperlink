package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"codeberg.org/go-pdf/fpdf"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

func TestUpToDateInPrinted(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "n.pdf")
	moved := filepath.Join(dir, printedDir, "n.pdf")
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	var blank bytes.Buffer
	if err := pdf.Output(&blank); err != nil {
		t.Fatal(err)
	}
	write := func(p, fp string) {
		data, err := doc.Stamp(blank.Bytes(), fp, vault.Page)
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, fp string, want bool) {
		if got := upToDate(path, fp); got != want {
			t.Errorf("%s: up to date is %t", what, got)
		}
	}
	check("no PDF at all", "a", false)
	write(moved, "a")
	check("moved to Printed", "a", true)
	check("changed since it was printed", "b", false)
	write(path, "b")
	check("new one waiting", "b", true)
	check("back to what was printed, with another waiting", "a", false)
}
