package vault

import (
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Resolver finds the files a note refers to, the way Obsidian does: next to the
// note, from the root of the vault, or by name anywhere in the vault.
type Resolver struct {
	root   string
	once   sync.Once
	byName map[string][]string // lower-case file name -> paths
}

// NewResolver makes a resolver for the vault at root ("" for none).
func NewResolver(root string) *Resolver { return &Resolver{root: root} }

// Find returns the path of ref as written in the note stored in noteDir.
func (r *Resolver) Find(noteDir, ref string) (string, bool) {
	if r == nil {
		r = &Resolver{}
	}
	ref = strings.TrimSpace(ref)
	if strings.Contains(ref, "%") {
		if u, err := url.PathUnescape(ref); err == nil {
			ref = u
		}
	}
	ref, _, _ = strings.Cut(ref, "#")
	if ref == "" || filepath.IsAbs(ref) {
		return "", false
	}
	ref = filepath.FromSlash(ref)
	// References may go up with "..", but never out of the vault (or, without
	// one, out of the folder being printed).
	limit := r.root
	if limit == "" {
		limit = noteDir
	}
	bases := []string{noteDir}
	if r.root != "" {
		bases = append(bases, r.root)
	}
	for _, base := range bases {
		path := filepath.Join(base, ref)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && Within(limit, path) {
			return path, true
		}
	}
	if r.root == "" {
		return "", false
	}
	r.once.Do(r.index)
	var matches []string
	suffix := string(filepath.Separator) + strings.ToLower(ref)
	for _, path := range r.byName[strings.ToLower(filepath.Base(ref))] {
		if strings.HasSuffix(strings.ToLower(path), suffix) {
			matches = append(matches, path)
		}
	}
	if len(matches) == 0 {
		return "", false
	}
	// Obsidian prefers the shortest path; ties are broken by name.
	slices.SortFunc(matches, func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return matches[0], true
}

func (r *Resolver) index() {
	r.byName = map[string][]string{}
	filepath.WalkDir(r.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != r.root && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasPrefix(d.Name(), ".") {
			key := strings.ToLower(d.Name())
			r.byName[key] = append(r.byName[key], path)
		}
		return nil
	})
}
