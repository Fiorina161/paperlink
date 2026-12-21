package vault

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	Path   string // absolute path of the .md file
	Dir    string
	Name   string // file name without ".md"
	ID     string // the id property, or ""
	Title  string // the title property, else the first heading, else Name
	From   string
	Date   time.Time // the date property, else the creation date of the file
	Print  Format
	Files  []string // the files property: attachments in the note's folder, in page order
	All    bool     // files: * , every file of the note's folder
	Body   string   // the text after the properties
	Digest string   // SHA-256 of the whole file, in hex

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
	n.ID, n.From = text("id"), text("from")
	if node := fields["files"]; node.Kind == yaml.SequenceNode {
		for _, c := range node.Content {
			if c.Kind == yaml.ScalarNode && c.Tag != "!!null" {
				n.Files = append(n.Files, c.Value)
			}
		}
	} else if v := text("files"); v != "" {
		n.Files = []string{v}
	}
	if i := slices.Index(n.Files, "*"); i >= 0 {
		n.All = true
		if n.Files = slices.Delete(n.Files, i, i+1); len(n.Files) == 0 {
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

	if n.Title = text("title"); n.Title == "" {
		if n.Title = firstHeading(body); n.Title == "" {
			n.Title = n.Name
		}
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

var reFenceLine = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")

// firstHeading returns the text of the first level-one heading outside code.
func firstHeading(body string) string {
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		if m := reFenceLine.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
			case strings.HasPrefix(m[1], fence):
				fence = ""
			}
			continue
		}
		if fence == "" && strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[2:]), "#"))
		}
	}
	return ""
}
