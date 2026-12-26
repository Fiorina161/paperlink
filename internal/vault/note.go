package vault

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DateLayout is the format of the date property.
const DateLayout = "2006-01-02"

// Format says how a note is printed.
type Format int

// The values of the print property.
const (
	None    Format = iota // not printed (the default)
	Page                  // full pages
	Booklet               // two pages a side, to fold
)

func (f Format) String() string { return [...]string{"none", "page", "booklet"}[f] }

// Note is a Markdown note. Every property is optional.
type Note struct {
	Path        string // absolute path of the .md file
	Dir         string
	Name        string    // file name without ".md"
	ID          string    // the id property, or ""
	Title       string    // the title property: replaces the label on the cover
	Description string    // the description property: the subtitle on the cover
	Source      string    // the source property: who or where it comes from
	Date        time.Time // the date property, else the creation date of the file
	Print       Format
	Files       []string   // the files property: attachments in the note's folder, in page order
	All         bool       // files: all, every file of the note's folder
	Wrap        bool       // the wrap property; false keeps every line break of the text
	Style       string     // the style property: the look of the typeset text, or ""
	FontSize    int        // the fontsize property, in points; 0 for the usual size
	Body        string     // the text after the properties
	Properties  []Property // those paperlink does not use, to print under the title
	Digest      string     // SHA-256 of the whole file, in hex

	Warnings []string // problems found while reading
}

// Label is what identifies the note on paper: its id, else its name.
func (n Note) Label() string {
	if n.ID != "" {
		return n.ID
	}
	return n.Name
}

// DateString formats the date, or returns "" when there is none.
func (n Note) DateString() string {
	if n.Date.IsZero() {
		return ""
	}
	return n.Date.Format(DateLayout)
}

var reAllFiles = regexp.MustCompile(`(?m)^files:[ \t]*(?:\*|\[[ \t]*\*[ \t]*\])[ \t]*$`)

// ReadNote reads a note from disk.
func ReadNote(path string) (Note, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Note{}, err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Note{}, err
	}
	return ParseNote(abs, data), nil
}

// ParseNote reads the properties and the body of a note. It accepts whatever
// editing by hand or in Obsidian can produce, including no properties at all.
func ParseNote(path string, data []byte) Note {
	n := Note{Path: path, Dir: filepath.Dir(path),
		Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))}
	front, body := splitFrontMatter(string(data))
	n.Body = body
	sum := sha256.Sum256(data)
	n.Digest = hex.EncodeToString(sum[:])
	front = reAllFiles.ReplaceAllString(front, `files: "*"`) // a bare * is a YAML alias

	var fields map[string]yaml.Node
	if front != "" {
		if err := yaml.Unmarshal([]byte(front), &fields); err != nil {
			n.Warnings = append(n.Warnings, "the properties are not valid YAML, so they are ignored")
			fields = nil
		} else {
			n.Properties = otherProperties(front)
		}
	}
	// Scalars are taken as written, so a title such as 2026 or 1e3 is unchanged.
	text := func(key string) string {
		node := fields[key]
		if node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
			return ""
		}
		return strings.TrimSpace(node.Value)
	}
	// "from" is the older name of source.
	n.ID, n.Source = text("id"), cmp.Or(text("source"), text("from"))
	if node := fields["files"]; node.Kind == yaml.SequenceNode {
		for _, c := range node.Content {
			if c.Kind == yaml.ScalarNode && c.Tag != "!!null" {
				n.Files = append(n.Files, c.Value)
			}
		}
	} else if v := text("files"); v != "" {
		n.Files = []string{v}
	}
	// "all" stands for the whole folder; * is its older spelling.
	isAll := func(name string) bool { return strings.EqualFold(name, "all") || name == "*" }
	if slices.ContainsFunc(n.Files, isAll) {
		n.All = true
		if n.Files = slices.DeleteFunc(n.Files, isAll); len(n.Files) == 0 {
			n.Files = nil
		}
	}

	switch v := strings.ToLower(text("print")); v {
	case "", "none", "false", "no":
	case "page", "true", "yes":
		n.Print = Page
	case "booklet":
		n.Print = Booklet
	default:
		n.Warnings = append(n.Warnings, fmt.Sprintf("print: %q is not page, booklet or none", v))
	}

	n.Title, n.Description = text("title"), text("description")
	n.Style = text("style")
	if v := text("fontsize"); v != "" {
		if size, err := strconv.Atoi(strings.TrimSpace(strings.TrimSuffix(v, "pt"))); err == nil && size >= 8 && size <= 14 {
			n.FontSize = size
		} else {
			n.Warnings = append(n.Warnings, fmt.Sprintf("fontsize: %q is not a size from 8 to 14", v))
		}
	}
	switch v := strings.ToLower(text("wrap")); v {
	case "", "true", "yes":
		n.Wrap = true
	case "false", "no":
		n.Wrap = false
	default:
		n.Wrap = true
		n.Warnings = append(n.Warnings, fmt.Sprintf("wrap: %q is not true or false", v))
	}
	if d := text("date"); len(d) >= len(DateLayout) {
		if t, err := time.ParseInLocation(DateLayout, d[:len(DateLayout)], time.Local); err == nil {
			n.Date = t
		}
	}
	if n.Date.IsZero() {
		if t, err := CreationTime(path); err == nil {
			y, m, d := t.Local().Date()
			n.Date = time.Date(y, m, d, 0, 0, 0, 0, time.Local)
		}
	}
	return n
}

// splitFrontMatter separates the properties from the text.
func splitFrontMatter(text string) (front, body string) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", text
	}
	lines := strings.SplitAfter(rest, "\n")
	for i, line := range lines {
		if t := strings.TrimRight(line, " \t\n"); t == "---" || t == "..." {
			return strings.Join(lines[:i], ""), strings.Join(lines[i+1:], "")
		}
	}
	return "", text // never closed: Obsidian shows it as text too
}
