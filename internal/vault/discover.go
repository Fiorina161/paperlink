package vault

import (
	"io/fs"
	"path/filepath"
	"strings"
)

// Printable returns the notes under target whose print property asks for a
// printout, in path order. Hidden folders such as .obsidian are skipped.
func Printable(target string, warnf func(format string, args ...any)) ([]Note, error) {
	target = filepath.Clean(target)
	var notes []Note
	err := filepath.WalkDir(target, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			warnf("%s: %v", path, err)
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if path != target && strings.HasPrefix(d.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(path), ".md") || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		n, err := ReadNote(path)
		if err != nil {
			warnf("%s: %v", path, err)
			return nil
		}
		for _, w := range n.Warnings {
			warnf("%s: %s", path, w)
		}
		if n.Print != None {
			notes = append(notes, n)
		}
		return nil
	})
	return notes, err
}
