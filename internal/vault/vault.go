// Package vault reads an Obsidian vault: its settings, its notes and the files
// they refer to.
package vault

import (
	"path/filepath"
	"strings"
)

// Within reports whether path lies inside root.
func Within(root, path string) bool {
	root, path = resolve(root), resolve(path)
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolve follows symlinks in the longest existing part of a path.
func resolve(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	rest := ""
	for p := abs; ; p = filepath.Dir(p) {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		if filepath.Dir(p) == p {
			return abs
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}
