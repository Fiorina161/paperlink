package vault

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// Property is a property of a note, printed as it is under the title.
type Property struct {
	Name   string   // as written, with a capital
	Values []string // one, or those of a list
	List   bool
	Own    bool // not one that paperlink itself uses
}

// used are the properties that steer paperlink or are on the cover.
var used = []string{"print", "files", "title", "description", "date", "id", "source", "from", "wrap", "style", "fontsize"}

// HasOwnProperties reports whether the note has properties besides those of
// paperlink, which is enough for it to be a document without any text.
func (n Note) HasOwnProperties() bool {
	return slices.ContainsFunc(n.Properties, func(p Property) bool { return p.Own })
}

// properties returns, in the order written, the properties that have a value.
func properties(front string) []Property {
	var doc yaml.Node
	if yaml.Unmarshal([]byte(front), &doc) != nil || len(doc.Content) == 0 {
		return nil
	}
	m := doc.Content[0]
	if m.Kind != yaml.MappingNode {
		return nil
	}
	var list []Property
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, node := m.Content[i].Value, m.Content[i+1]
		if key == "" {
			continue
		}
		values := flatten(node)
		if len(values) == 0 {
			continue
		}
		r, size := utf8.DecodeRuneInString(key)
		list = append(list, Property{Name: string(unicode.ToUpper(r)) + key[size:], Values: values,
			List: node.Kind != yaml.ScalarNode, Own: !slices.Contains(used, key)})
	}
	return list
}

// flatten returns the text of a value: scalars as written, wikilinks as the
// text they show, and nothing for what is empty.
func flatten(n *yaml.Node) []string {
	switch n.Kind {
	case yaml.ScalarNode:
		if v := strings.Join(strings.Fields(plainLinks(n.Value)), " "); v != "" && n.Tag != "!!null" {
			return []string{v}
		}
	case yaml.SequenceNode:
		var out []string
		for _, c := range n.Content {
			out = append(out, flatten(c)...)
		}
		return out
	case yaml.MappingNode:
		var out []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			if v := flatten(n.Content[i+1]); len(v) > 0 {
				out = append(out, n.Content[i].Value+": "+strings.Join(v, ", "))
			}
		}
		return out
	}
	// An alias could expand without end, so it is left out.
	return nil
}

// plainLinks turns [[note]] and [[note|shown]] into the text they show.
func plainLinks(s string) string {
	for {
		before, rest, ok := strings.Cut(s, "[[")
		if !ok {
			return s
		}
		link, after, ok := strings.Cut(rest, "]]")
		if !ok {
			return s
		}
		if _, shown, ok := strings.Cut(link, "|"); ok {
			link = shown
		}
		s = before + link + after
	}
}
