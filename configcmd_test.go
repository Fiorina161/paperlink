package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/config"
)

func TestConfigCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new folder", "config.yaml")
	t.Setenv("PAPERLINK_CONFIG", path)
	t.Setenv("PAPERLINK_VAULT", "")
	t.Setenv("PAPERLINK_PAPER", "")
	t.Setenv("VISUAL", "go env") // stands in for an editor on every system

	out, err := paperlink(t, "", "config")
	if err != nil || !strings.Contains(out, path) {
		t.Fatal(err, out)
	}
	if data, _ := os.ReadFile(path); string(data) != configTemplate {
		t.Fatalf("new file holds %q", data)
	}
	// The untouched template is valid and sets nothing.
	if _, err := config.Load("", ""); err == nil || !strings.Contains(err.Error(), "no vault configured") {
		t.Error(err)
	}
	// An existing file, even a broken one, is opened as it is.
	write(t, path, "vault: [broken")
	if out, err := paperlink(t, "", "config"); err != nil {
		t.Fatal(err, out)
	}
	if data, _ := os.ReadFile(path); string(data) != "vault: [broken" {
		t.Errorf("file changed to %q", data)
	}

	t.Setenv("VISUAL", "paperlink-no-such-editor")
	if _, err := paperlink(t, "", "config"); err == nil {
		t.Error("a missing editor should be reported")
	}
}

func TestEditorCommand(t *testing.T) {
	for _, c := range []struct{ visual, editor, goos, want string }{
		{"", "", "darwin", "open -t f"},
		{"", "", "windows", "notepad f"},
		{"", "", "linux", "xdg-open f"},
		{"", "nano", "darwin", "nano f"},
		{"code -w", "nano", "linux", "code -w f"},
	} {
		t.Setenv("VISUAL", c.visual)
		t.Setenv("EDITOR", c.editor)
		if got := strings.Join(editorCommand(c.goos, "f"), " "); got != c.want {
			t.Errorf("%+v: got %q", c, got)
		}
	}
}
