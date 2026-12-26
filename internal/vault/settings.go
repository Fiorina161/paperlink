package vault

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ConfigFile is the name of the settings file at the root of a vault.
const ConfigFile = "paperlink.yaml"

// ConfigTemplate is what --init writes: every setting, commented out.
const ConfigTemplate = `# paperlink settings for this vault. Remove the "#" to change a value.

# Paper size: letter (default) or a4.
# paper: letter

# Size of the body text in points, from 9 to 12.
# fontsize: 10

# Look of the typeset text: none (default), book, margin, manual, journal,
# swiss, typewriter, quiet or zine. A note's style property overrides it.
# style: none

# Print images in pure black and white instead of grays.
# bw: false

# Folder for the PDFs, ~ allowed, relative to the vault otherwise. Required.
output: ~/Documents/Prints
`

// Settings are the vault-wide options. They are the same for every note, so
// that all printouts look alike.
type Settings struct {
	Paper    string `yaml:"paper"`
	FontSize int    `yaml:"fontsize"`
	BW       bool   `yaml:"bw"`
	Style    string `yaml:"style"` // of notes that name none; "" or "none" for no style
	Output   string `yaml:"output"`

	Root string `yaml:"-"` // folder holding paperlink.yaml; "" without a vault
}

// Defaults are the settings of a folder that has no paperlink.yaml.
func Defaults() Settings { return Settings{Paper: "letter", FontSize: 10} }

// FindRoot returns the nearest folder at or above dir holding paperlink.yaml,
// or "" when there is none.
func FindRoot(dir string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, ConfigFile)); err == nil && info.Mode().IsRegular() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// LoadSettings reads paperlink.yaml in root. An empty root gives the defaults.
func LoadSettings(root string) (Settings, error) {
	s := Defaults()
	if root == "" {
		return s, nil
	}
	path := filepath.Join(root, ConfigFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return s, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a misspelled setting is an error, not silently ignored
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return s, fmt.Errorf("%s: %w", path, err)
	}
	s.Root = root
	s.Paper = strings.ToLower(strings.TrimSpace(s.Paper))
	if s.Paper == "" {
		s.Paper = "letter"
	}
	if s.Paper != "letter" && s.Paper != "a4" {
		return s, fmt.Errorf("%s: paper must be letter or a4, not %q", path, s.Paper)
	}
	if s.FontSize == 0 {
		s.FontSize = 10
	}
	if s.FontSize < 9 || s.FontSize > 12 {
		return s, fmt.Errorf("%s: fontsize must be between 9 and 12, not %d", path, s.FontSize)
	}
	if s.Output != "" {
		if s.Output, err = expandOutput(s.Output, root); err != nil {
			return s, err
		}
	}
	return s, nil
}

func expandOutput(path, root string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, path[1:]), nil
	}
	if !filepath.IsAbs(path) {
		return filepath.Join(root, path), nil
	}
	return path, nil
}

// WriteConfig creates paperlink.yaml in dir unless it exists. It returns the path.
func WriteConfig(dir string) (string, error) {
	path := filepath.Join(dir, ConfigFile)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return path, fmt.Errorf("%s already exists", path)
	}
	if err != nil {
		return path, err
	}
	_, err = f.WriteString(ConfigTemplate)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return path, err
}
