package doc

import (
	"bytes"
	"errors"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// decodeText reads UTF-8, UTF-16 with a byte order mark, or Windows-1252.
func decodeText(data []byte) (string, error) {
	var s string
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		out, err := unicode.UTF16(unicode.BigEndian, unicode.UseBOM).NewDecoder().Bytes(data)
		if err != nil {
			return "", err
		}
		s = string(out)
	case bytes.IndexByte(data, 0) >= 0:
		return "", errors.New("not a text file")
	case utf8.Valid(data):
		s = strings.TrimPrefix(string(data), "\ufeff")
	default:
		out, err := charmap.Windows1252.NewDecoder().Bytes(data)
		if err != nil {
			return "", err
		}
		s = string(out)
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n"), nil
}

// expandTabs moves each tab to the next multiple of eight characters.
func expandTabs(line string) string {
	var b strings.Builder
	n := 0
	for _, r := range line {
		if r == '\t' {
			spaces := 8 - n%8
			b.WriteString(strings.Repeat(" ", spaces))
			n += spaces
			continue
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// textPages typesets plain text in monospace, so that columns line up. A form
// feed starts a new page.
func textPages(data []byte, f *Font, lay Layout) ([]byte, error) {
	text, err := decodeText(data)
	if err != nil {
		return nil, err
	}
	s := newSheet(f, lay)
	for i, page := range strings.Split(strings.TrimRight(text, "\n\f"), "\f") {
		if i > 0 {
			s.newPage()
		}
		for _, line := range strings.Split(page, "\n") {
			s.flow([]run{{expandTabs(line), "M"}}, 0, lay.FontSize*0.9, nil)
		}
	}
	return s.bytes()
}
