// Package config resolves settings from flags, the environment and a config file.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config holds the resolved settings.
type Config struct {
	Vault string // absolute path of the vault
	Paper string // "letter" or "a4"
}

type file struct {
	Vault string `yaml:"vault"`
	Paper string `yaml:"paper"`
}

// Path returns the config file location.
func Path() (string, error) {
	if p := os.Getenv("PAPERLINK_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "paperlink", "config.yaml"), nil
}

// Load resolves settings. Priority: flag, environment variable, config file.
func Load(vaultFlag, paperFlag string) (Config, error) {
	var f file
	path, pathErr := Path()
	if pathErr == nil {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			if err := yaml.Unmarshal(data, &f); err != nil {
				return Config{}, fmt.Errorf("config file %s: %w", path, err)
			}
		case !errors.Is(err, fs.ErrNotExist):
			return Config{}, fmt.Errorf("config file: %w", err)
		}
	}
	c := Config{
		Vault: first(vaultFlag, os.Getenv("PAPERLINK_VAULT"), f.Vault),
		Paper: strings.ToLower(first(paperFlag, os.Getenv("PAPERLINK_PAPER"), f.Paper, "letter")),
	}
	if c.Paper != "letter" && c.Paper != "a4" {
		return Config{}, fmt.Errorf("unknown paper size %q (use letter or a4)", c.Paper)
	}
	if c.Vault == "" {
		return Config{}, fmt.Errorf("no vault configured: use --vault, set PAPERLINK_VAULT, or add 'vault: <path>' to %s", path)
	}
	if c.Vault == "~" || strings.HasPrefix(c.Vault, "~/") || strings.HasPrefix(c.Vault, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return Config{}, err
		}
		c.Vault = filepath.Join(home, c.Vault[1:])
	}
	abs, err := filepath.Abs(c.Vault)
	if err != nil {
		return Config{}, err
	}
	c.Vault = abs
	return c, nil
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
