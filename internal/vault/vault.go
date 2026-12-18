// Package vault implements the on-disk layout: entries, numbering and notes.
package vault

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Folder names inside the vault.
const (
	Documents = "Documents"
	Archive   = "Archive"
	Index     = "Index"
)

var idPattern = regexp.MustCompile(`^(\d{2})-(\d{4})$`)

// Vault is a vault rooted at Root.
type Vault struct{ Root string }

// ParseID splits an entry number such as 26-0012.
func ParseID(id string) (year, seq int, ok bool) {
	m := idPattern.FindStringSubmatch(id)
	if m == nil {
		return 0, 0, false
	}
	year, _ = strconv.Atoi(m[1])
	seq, _ = strconv.Atoi(m[2])
	return year, seq, true
}

// FormatID builds an entry number.
func FormatID(year, seq int) string { return fmt.Sprintf("%02d-%04d", year%100, seq) }

// entryNames lists the entry folders of one top-level folder.
func (v Vault) entryNames(folder string) ([]string, error) {
	list, err := os.ReadDir(filepath.Join(v.Root, folder))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range list {
		if idPattern.MatchString(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	slices.Sort(ids)
	return ids, nil
}

// ActiveIDs returns the entries in Documents, in ID order.
func (v Vault) ActiveIDs() ([]string, error) { return v.entryNames(Documents) }

// AllIDs returns the entries of both Documents and Archive, in ID order.
func (v Vault) AllIDs() ([]string, error) {
	active, err := v.entryNames(Documents)
	if err != nil {
		return nil, err
	}
	archived, err := v.entryNames(Archive)
	if err != nil {
		return nil, err
	}
	ids := append(active, archived...)
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

// NextID returns the next free number of a year, looking at both folders.
func (v Vault) NextID(year int) (string, error) {
	ids, err := v.AllIDs()
	if err != nil {
		return "", err
	}
	highest := 0
	for _, id := range ids {
		if y, s, _ := ParseID(id); y == year%100 && s > highest {
			highest = s
		}
	}
	if highest >= 9999 {
		return "", fmt.Errorf("no number left for year %02d", year%100)
	}
	return FormatID(year, highest+1), nil
}

// Find returns the folder of an entry, in Documents or Archive.
func (v Vault) Find(id string) (string, error) {
	var found []string
	for _, folder := range []string{Documents, Archive} {
		dir := filepath.Join(v.Root, folder, id)
		info, err := os.Stat(dir)
		if err == nil && info.IsDir() {
			found = append(found, dir)
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("entry %s not found in %s", id, v.Root)
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("entry %s exists in both %s and %s; remove one", id, Documents, Archive)
}

// EnsureSkeleton creates the vault folders and any missing Bases file.
func (v Vault) EnsureSkeleton() error {
	for _, folder := range []string{Documents, Archive, Index} {
		if err := os.MkdirAll(filepath.Join(v.Root, folder), 0o755); err != nil {
			return err
		}
	}
	return v.writeBases()
}

// StoredNames returns the names files get inside an entry: NN_original.
func StoredNames(sources []string) []string {
	width := max(2, len(strconv.Itoa(len(sources))))
	names := make([]string, len(sources))
	for i, s := range sources {
		names[i] = fmt.Sprintf("%0*d_%s", width, i+1, filepath.Base(s))
	}
	return names
}

// Create copies the sources into a new entry and writes its note. The number is
// taken from the year of n.Date. The entry is assembled in a hidden folder and
// renamed into place, so a failure or interruption leaves no half-built entry.
func (v Vault) Create(ctx context.Context, n Note, sources []string) (id, dir string, err error) {
	if err := v.EnsureSkeleton(); err != nil {
		return "", "", err
	}
	id, err = v.NextID(n.Date.Year())
	if err != nil {
		return "", "", err
	}
	tmp, err := os.MkdirTemp(filepath.Join(v.Root, Documents), "."+id+"-*")
	if err != nil {
		return "", "", err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(tmp)
		}
	}()
	if err = os.Chmod(tmp, 0o755); err != nil {
		return "", "", err
	}

	n.ID = id
	n.Files = StoredNames(sources)
	for i, src := range sources {
		if err = copyFile(ctx, src, filepath.Join(tmp, n.Files[i])); err != nil {
			return "", "", fmt.Errorf("copying %s: %w", src, err)
		}
	}
	data, err := n.Marshal()
	if err != nil {
		return "", "", err
	}
	if err = os.WriteFile(filepath.Join(tmp, id+".md"), data, 0o644); err != nil {
		return "", "", err
	}
	if err = ctx.Err(); err != nil {
		return "", "", err
	}

	dir = filepath.Join(v.Root, Documents, id)
	for _, folder := range []string{Documents, Archive} {
		if _, statErr := os.Lstat(filepath.Join(v.Root, folder, id)); !errors.Is(statErr, fs.ErrNotExist) {
			err = fmt.Errorf("number %s was taken while copying; run the scan again", id)
			return "", "", err
		}
	}
	if err = os.Rename(tmp, dir); err != nil {
		return "", "", err
	}
	return id, dir, nil
}

// copyFile copies src to a new file dst, keeping the modification time.
func copyFile(ctx context.Context, src, dst string) (err error) {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, ctxReader{ctx, in})
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Chtimes(dst, info.ModTime(), info.ModTime())
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// Within reports whether path lies inside the vault.
func (v Vault) Within(path string) bool {
	root, path := resolve(v.Root), resolve(path)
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
