package vault

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// DateLayout is the format of the date field.
const DateLayout = "2006-01-02"

// Note is the frontmatter of an entry. Date is zero when unknown.
type Note struct {
	ID    string
	Title string
	Date  time.Time
	From  string
	Tags  []string
	Files []string
}

// DateString formats the date, or returns "" when there is none.
func (n Note) DateString() string {
	if n.Date.IsZero() {
		return ""
	}
	return n.Date.Format(DateLayout)
}

// Marshal writes the eight frontmatter fields in their fixed order.
func (n Note) Marshal() ([]byte, error) {
	year, seq, ok := ParseID(n.ID)
	if !ok {
		return nil, fmt.Errorf("invalid entry number %q", n.ID)
	}
	scalar := func(tag, value string) *yaml.Node {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value}
	}
	str := func(s string) *yaml.Node { return scalar("!!str", s) }
	list := func(items []string) *yaml.Node {
		node := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		if len(items) == 0 {
			node.Style = yaml.FlowStyle
		}
		for _, item := range items {
			node.Content = append(node.Content, str(item))
		}
		return node
	}
	id := str(n.ID)
	id.Style = yaml.DoubleQuotedStyle
	tags := list(n.Tags)
	tags.Style = yaml.FlowStyle
	date := scalar("!!null", "")
	if !n.Date.IsZero() {
		date = scalar("!!timestamp", n.DateString())
	}

	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, f := range []struct {
		key   string
		value *yaml.Node
	}{
		{"id", id},
		{"year", scalar("!!int", strconv.Itoa(year))},
		{"seq", scalar("!!int", strconv.Itoa(seq))},
		{"title", str(n.Title)},
		{"date", date},
		{"from", str(n.From)},
		{"tags", tags},
		{"files", list(n.Files)},
	} {
		root.Content = append(root.Content, str(f.key), f.value)
	}

	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(root); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	buf.WriteString("---\n\n")
	return buf.Bytes(), nil
}

// ReadNote reads the note of the entry stored in dir. It accepts the variations
// that editing a note by hand or in Obsidian can produce.
func ReadNote(dir string) (Note, error) {
	id := filepath.Base(dir)
	data, err := os.ReadFile(filepath.Join(dir, id+".md"))
	if err != nil {
		return Note{ID: id}, err
	}
	return parseNote(id, data)
}

func parseNote(id string, data []byte) (Note, error) {
	n := Note{ID: id}
	text := strings.ReplaceAll(strings.TrimPrefix(string(data), "\ufeff"), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return n, errors.New("note has no frontmatter")
	}
	end := strings.Index("\n"+rest, "\n---")
	if end < 0 {
		return n, errors.New("note frontmatter is not closed")
	}
	var fields map[string]yaml.Node
	if err := yaml.Unmarshal([]byte(rest[:end]), &fields); err != nil {
		return n, fmt.Errorf("note frontmatter: %w", err)
	}
	// Scalars are taken as written, so a title such as 2026 or 1e3 is unchanged.
	text1 := func(key string) string {
		node := fields[key]
		if node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
			return ""
		}
		return node.Value
	}
	list := func(key string) []string {
		node := fields[key]
		var out []string
		switch {
		case node.Kind == yaml.SequenceNode:
			for _, c := range node.Content {
				if c.Kind == yaml.ScalarNode && c.Tag != "!!null" {
					out = append(out, c.Value)
				}
			}
		case node.Kind == yaml.ScalarNode && node.Tag != "!!null" && node.Value != "":
			out = []string{node.Value}
		}
		return out
	}
	n.Title, n.From = text1("title"), text1("from")
	n.Tags, n.Files = list("tags"), list("files")
	if d := text1("date"); len(d) >= len(DateLayout) {
		if t, err := time.ParseInLocation(DateLayout, d[:len(DateLayout)], time.Local); err == nil {
			n.Date = t
		}
	}
	return n, nil
}
