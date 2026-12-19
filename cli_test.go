package main

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// paperlink runs a command with the given keyboard input.
func paperlink(t *testing.T, input string, args ...string) (string, error) {
	t.Helper()
	var out strings.Builder
	a := &app{in: bufio.NewReader(strings.NewReader(input)), out: &out, err: &out}
	err := a.run(args)
	return out.String(), err
}

func isolate(t *testing.T) string {
	t.Helper()
	t.Setenv("PAPERLINK_CONFIG", filepath.Join(t.TempDir(), "none.yaml"))
	t.Setenv("PAPERLINK_VAULT", "")
	t.Setenv("PAPERLINK_PAPER", "")
	return filepath.Join(t.TempDir(), "Vault")
}

func write(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScan(t *testing.T) {
	root := isolate(t)
	src := t.TempDir()
	write(t, filepath.Join(src, "b.mov"), "movie")
	write(t, filepath.Join(src, "a.txt"), "text")
	write(t, filepath.Join(src, ".DS_Store"), "x")
	if err := os.Mkdir(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		input string
		args  []string
	}{
		{"", []string{"scan", src, "--dry-run", "--vault", root}},
		{"", []string{"scan", "--vault", root, src}},                // end of input
		{"T\nF\n\n\n\nn\n", []string{"scan", "--vault", root, src}}, // refused
		{"T\nF\n\n\n\n\n", []string{"scan", "--vault", root, src}},  // no answer
	} {
		paperlink(t, c.input, c.args...)
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatalf("%q %v wrote to the vault", c.input, c.args)
		}
	}

	out, err := paperlink(t, "Title\nGarage\ncar, two words\n2025-03-04\n2 1\ny\n", "scan", src, "--vault", root)
	if err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out, "WARNING") || !strings.Contains(out, "Created 25-0001") {
		t.Error(out)
	}
	n, err := vault.ReadNote(filepath.Join(root, "Documents", "25-0001"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(n.Files, " ") != "01_b.mov 02_a.txt" || strings.Join(n.Tags, " ") != "car two-words" || n.DateString() != "2025-03-04" {
		t.Errorf("%+v", n)
	}
	if data, _ := os.ReadFile(filepath.Join(root, "Documents", "25-0001", "02_a.txt")); string(data) != "text" {
		t.Errorf("copy is %q", data)
	}

	// The default date is the creation date of the newest file.
	out, err = paperlink(t, "\n\n\n\ny\n", "scan", "--vault", root, filepath.Join(src, "a.txt"))
	if want := vault.FormatID(time.Now().Year(), 1); err != nil || !strings.Contains(out, "Created "+want) {
		t.Error(err, out)
	}
}

// vaultWith scans one text file into each of n entries of 2026.
func vaultWith(t *testing.T, n int) string {
	t.Helper()
	root := isolate(t)
	src := write(t, filepath.Join(t.TempDir(), "a.txt"), "text")
	for range n {
		if out, err := paperlink(t, "Title\nSender\n\n2026-05-01\ny\n", "scan", "--vault", root, src); err != nil {
			t.Fatal(err, out)
		}
	}
	return root
}

func TestPrint(t *testing.T) {
	if _, err := doc.FindFont(); err != nil {
		t.Skip(err)
	}
	root := vaultWith(t, 3)
	// An archived entry can still be printed, and a gap in a range is skipped.
	if err := os.Rename(filepath.Join(root, "Documents", "26-0001"), filepath.Join(root, "Archive", "26-0001")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "Documents", "26-0002")); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	exists := func(name string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !strings.HasPrefix(string(data), "%PDF") {
			t.Error(name, err)
		}
	}

	out, err := paperlink(t, "", "print", "26-0001..26-0003", "--vault", root)
	if err != nil || !strings.Contains(out, "skipped: 26-0002") || !strings.Contains(out, "Font: ") {
		t.Error(err, out)
	}
	exists("26-0001_26-0003.pdf")
	if out, err := paperlink(t, "", "print", "26-0003", "26-0001", "--separate", "--out", "sep", "--vault", root); err != nil {
		t.Error(err, out)
	}
	exists("sep/26-0001.pdf")
	exists("sep/26-0003.pdf")
	if out, err := paperlink(t, "", "print", "26-0003", "--out", "one.pdf", "--vault", root); err != nil {
		t.Error(err, out)
	}
	exists("one.pdf")
	if out, err := paperlink(t, "", "print", "26-0001", "26-0003", "--booklet", "--vault", root); err != nil || !strings.Contains(out, "short edge") {
		t.Error(err, out)
	}
	exists("26-0001_26-0003-booklet.pdf")
	// Two entries of two pages each fill one sheet: two landscape sides.
	sides, err := api.PageDimsFile(context.Background(), "26-0001_26-0003-booklet.pdf")
	if err != nil || len(sides) != 2 || sides[0].Width <= sides[0].Height {
		t.Error("booklet sides:", sides, err)
	}

	for _, args := range [][]string{
		{"print"},
		{"print", "26-9999"},
		{"print", "26-0003..26-0001"},
		{"print", "../x"},
		{"print", "26-0003", "--separate", "--out", "x.pdf"},
		{"print", "26-0003", "--out", filepath.Join(root, "x.pdf")},
	} {
		if out, err := paperlink(t, "", append(args, "--vault", root)...); err == nil {
			t.Errorf("%v succeeded: %s", args, out)
		}
	}
	t.Chdir(filepath.Join(root, "Documents"))
	if _, err := paperlink(t, "", "print", "26-0003", "--vault", root); err == nil {
		t.Error("wrote into the vault")
	}
}

func TestIndex(t *testing.T) {
	if _, err := doc.FindFont(); err != nil {
		t.Skip(err)
	}
	root := vaultWith(t, 2)
	out := filepath.Join(t.TempDir(), "list.pdf")
	if log, err := paperlink(t, "", "index", "--out", out, "--vault", root); err != nil {
		t.Fatal(err, log)
	}
	if data, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(data), "%PDF") {
		t.Fatal(err)
	}
	t.Chdir(root)
	if _, err := paperlink(t, "", "index", "--vault", root); err == nil {
		t.Error("wrote into the vault")
	}
}

func TestExpandWildcards(t *testing.T) {
	t.Chdir(t.TempDir())
	write(t, "b.jpg", "")
	write(t, "a.jpg", "")
	write(t, "c.txt", "")
	got, err := expandWildcards([]string{"c.txt", "*.jpg"})
	if err != nil || strings.Join(got, " ") != "c.txt a.jpg b.jpg" {
		t.Error(got, err)
	}
	if _, err := expandWildcards([]string{"*.png"}); err == nil {
		t.Error("no match should fail")
	}
}
