package vault

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func date(s string) time.Time {
	t, err := time.ParseInLocation(DateLayout, s, time.Local)
	if err != nil {
		panic(err)
	}
	return t
}

func TestNextIDLooksAtBothFolders(t *testing.T) {
	v := Vault{t.TempDir()}
	for _, p := range []string{"Documents/26-0002", "Archive/26-0007", "Documents/25-0040", "Documents/.26-0099-tmp"} {
		if err := os.MkdirAll(filepath.Join(v.Root, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for year, want := range map[int]string{2026: "26-0008", 2025: "25-0041", 2027: "27-0001", 2005: "05-0001"} {
		if got, err := v.NextID(year); err != nil || got != want {
			t.Errorf("NextID(%d) = %q, %v; want %q", year, got, err, want)
		}
	}
}

func TestStoredNames(t *testing.T) {
	if got := StoredNames([]string{"/a/x.pdf", "y.jpg"}); !slices.Equal(got, []string{"01_x.pdf", "02_y.jpg"}) {
		t.Error(got)
	}
	many := make([]string, 100)
	for i := range many {
		many[i] = "f"
	}
	if got := StoredNames(many); got[0] != "001_f" || got[99] != "100_f" {
		t.Error(got[0], got[99])
	}
}

func TestNoteRoundTrip(t *testing.T) {
	n := Note{ID: "26-0012", Title: `Brakes: "front" # 2`, Date: date("2026-12-10"), From: "true",
		Tags: []string{"car", "2026"}, Files: []string{"01_a: b.pdf", "02_[x].jpg"}}
	data, err := n.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, line := range strings.Split(string(data), "\n") {
		if k, _, ok := strings.Cut(line, ":"); ok && !strings.HasPrefix(line, " ") {
			keys = append(keys, k)
		}
	}
	want := []string{"id", "year", "seq", "title", "date", "from", "tags", "files"}
	if !slices.Equal(keys, want) {
		t.Errorf("fields %v", keys)
	}
	for _, s := range []string{`id: "26-0012"`, "year: 26\n", "seq: 12\n", "date: 2026-12-10\n"} {
		if !strings.Contains(string(data), s) {
			t.Errorf("missing %q in\n%s", s, data)
		}
	}
	got, err := parseNote("26-0012", data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != n.Title || got.From != n.From || !got.Date.Equal(n.Date) ||
		!slices.Equal(got.Tags, n.Tags) || !slices.Equal(got.Files, n.Files) {
		t.Errorf("got %+v", got)
	}
}

func TestParseEditedNote(t *testing.T) {
	n, err := parseNote("26-0001", []byte("\ufeff---\r\nid: 26-0001\r\ntitle: 1e3\r\ndate: \r\ntags: solo\r\nfiles:\r\n  - 01_a.pdf\r\n---\r\nbody\r\n"))
	if err != nil || n.Title != "1e3" || !n.Date.IsZero() || !slices.Equal(n.Tags, []string{"solo"}) || len(n.Files) != 1 {
		t.Errorf("%+v %v", n, err)
	}
}

func TestCreateLeavesNothingOnFailure(t *testing.T) {
	v := Vault{t.TempDir()}
	src := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(src, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := v.Create(context.Background(), Note{Date: date("2026-01-01")}, []string{src, src + ".missing"}); err == nil {
		t.Fatal("expected an error")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := v.Create(cancelled, Note{Date: date("2026-01-01")}, []string{src}); err == nil {
		t.Fatal("expected an error")
	}
	if list, _ := os.ReadDir(filepath.Join(v.Root, Documents)); len(list) != 0 {
		t.Errorf("left behind: %v", list)
	}
}

func TestWithin(t *testing.T) {
	v := Vault{t.TempDir()}
	if !v.Within(filepath.Join(v.Root, "new", "x.pdf")) || !v.Within(v.Root) || v.Within(t.TempDir()) {
		t.Error("Within is wrong")
	}
}

func TestBases(t *testing.T) {
	v := Vault{t.TempDir()}
	if err := v.EnsureSkeleton(); err != nil {
		t.Fatal(err)
	}
	for name := range BaseFiles() {
		data, err := os.ReadFile(filepath.Join(v.Root, Index, name))
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			Filters map[string]any
			Views   []struct {
				Type, Name string
				Order      []string
			}
		}
		if err := yaml.Unmarshal(data, &parsed); err != nil || len(parsed.Views) == 0 || parsed.Filters == nil {
			t.Fatal(name, err, string(data))
		}
		for _, view := range parsed.Views {
			if view.Type != "table" || !slices.Equal(view.Order, []string{"id", "date", "title", "from", "tags"}) {
				t.Error(name, view)
			}
		}
	}
	// A customized file is not overwritten.
	custom := filepath.Join(v.Root, Index, "Active.base")
	if err := os.WriteFile(custom, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := v.EnsureSkeleton(); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(custom); string(data) != "mine" {
		t.Error("overwritten")
	}
}
