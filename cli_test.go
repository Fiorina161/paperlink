package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Fiorina161/paperlink/internal/vault"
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
