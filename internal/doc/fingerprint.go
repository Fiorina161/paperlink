package doc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"

	"github.com/Fiorina161/paperlink/internal/typeset"
	"github.com/Fiorina161/paperlink/internal/vault"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// fingerprintKey is the document property that holds the fingerprint.
const fingerprintKey = "PaperlinkFingerprint"

// formatKey is the document property that says whether the PDF is printed as
// pages or as a booklet, for whatever handles it next.
const formatKey = "paperlink-format"

// Fingerprint identifies what a printout is made of: the note, the files it
// lists, the images it draws, the settings and the version of paperlink. When it
// is the same, the PDF would come out the same. Fonts and the tools used to
// typeset are not part of it; print again with --force after changing them.
func Fingerprint(n vault.Note, format vault.Format, s vault.Settings, res *vault.Resolver, version string) string {
	h := sha256.New()
	field := func(parts ...any) { fmt.Fprintln(h, parts...) }
	field("paperlink", version)
	field("settings", format, s.Paper, s.FontSize, s.BW, s.Style)
	field("note", n.Digest)
	file := func(label, path string) {
		sum, err := sumFile(path)
		if err != nil {
			sum = "missing"
		}
		field(label, path, sum)
	}
	if attachments, err := listFiles(n); err == nil {
		for _, a := range attachments {
			if a.missing != "" {
				field("file", a.name, a.missing)
			} else {
				file("file", a.path)
			}
		}
	} else {
		field("files", err)
	}
	for _, path := range typeset.ImagePaths(n.Body, n.Dir, res) {
		if len(path) > 9 && path[:9] == "missing: " {
			field("image", path)
		} else {
			file("image", path)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

func sumFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Stamp records a fingerprint and the format, page or booklet, in a PDF.
func Stamp(data []byte, fingerprint string, format vault.Format) (result []byte, err error) {
	defer recoverAsError(&err)
	var out bytes.Buffer
	err = api.AddProperties(context.Background(), bytes.NewReader(data), &out,
		map[string]string{fingerprintKey: fingerprint, formatKey: format.String()}, nil)
	return out.Bytes(), err
}

// StoredFingerprint returns the fingerprint recorded in the PDF at path, or ""
// when there is no such file, or it has none.
func StoredFingerprint(path string) (fingerprint string) {
	defer func() {
		if recover() != nil {
			fingerprint = ""
		}
	}()
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	props, err := api.Properties(context.Background(), f, nil)
	if err != nil {
		return ""
	}
	return props[fingerprintKey]
}
