// Package doc turns vault files into printable PDF pages.
package doc

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Kind is how a file is rendered.
type Kind int

// The kinds of files.
const (
	Unsupported Kind = iota
	PDF
	Image
	Text
	Markdown
	Office
)

var kinds = map[string]Kind{
	".pdf": PDF,
	".jpg": Image, ".jpeg": Image, ".png": Image, ".tif": Image, ".tiff": Image, ".gif": Image, ".webp": Image,
	".txt": Text, ".text": Text,
	".md": Markdown, ".markdown": Markdown,
	".doc": Office, ".docx": Office, ".dot": Office, ".dotx": Office,
	".xls": Office, ".xlsx": Office, ".xlsm": Office, ".xlt": Office, ".xltx": Office,
	".odt": Office, ".ods": Office, ".odp": Office, ".odg": Office,
}

// KindOf classifies a file by its extension.
func KindOf(name string) Kind { return kinds[strings.ToLower(filepath.Ext(name))] }

// Unprintable says why print cannot render a file, or returns "".
func Unprintable(name string) string {
	switch KindOf(name) {
	case Unsupported:
		return "file type cannot be printed"
	case Office:
		if FindOffice() == "" {
			return "LibreOffice is not installed"
		}
	}
	return ""
}

// FindOffice returns the LibreOffice program, or "" when it is not installed.
// PAPERLINK_SOFFICE overrides the search; "none" disables LibreOffice.
func FindOffice() string {
	if p := os.Getenv("PAPERLINK_SOFFICE"); p != "" {
		if p == "none" {
			return ""
		}
		found, _ := exec.LookPath(p)
		return found
	}
	for _, name := range []string{"soffice", "libreoffice"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	var candidates []string
	switch runtime.GOOS {
	case "darwin":
		candidates = []string{"/Applications/LibreOffice.app/Contents/MacOS/soffice"}
		if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, candidates[0]))
		}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)"} {
			if root := os.Getenv(env); root != "" {
				candidates = append(candidates, filepath.Join(root, "LibreOffice", "program", "soffice.exe"))
			}
		}
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}
