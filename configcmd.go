package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Fiorina161/paperlink/internal/config"
)

// configTemplate is what a new config file holds: every setting, commented out.
const configTemplate = `# paperlink configuration. Remove the "#" to set a value.

# Vault folder.
# vault: ~/Documents/Vault

# Paper size: letter (default) or a4.
# paper: letter
`

// config opens the config file in an editor, creating it first if needed. It
// does not read the file, so that a broken one can be repaired.
func (a *app) config(args []string) error {
	flags := flag.NewFlagSet("config", flag.ContinueOnError)
	operands, err := a.parse(flags, args)
	if err != nil {
		return err
	}
	if len(operands) > 0 {
		return fmt.Errorf("config takes no arguments, got %q", operands[0])
	}
	path, err := config.Path()
	if err != nil {
		return err
	}
	if err := createConfig(path); err != nil {
		return err
	}
	fmt.Fprintln(a.out, path)

	command := editorCommand(runtime.GOOS, path)
	cmd := exec.Command(command[0], command[1:]...)
	// Editors such as vim or nano take over the terminal.
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("could not open the editor (%s): %w", command[0], err)
	}
	return nil
}

// createConfig writes the template unless the file already exists.
func createConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString(configTemplate)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

// editorCommand is $VISUAL or $EDITOR, which may carry options such as
// "code -w", and otherwise the system's text editor.
func editorCommand(goos, path string) []string {
	for _, name := range []string{"VISUAL", "EDITOR"} {
		value := strings.TrimSpace(os.Getenv(name))
		if value == "" {
			continue
		}
		if _, err := exec.LookPath(value); err == nil { // a path with spaces
			return []string{value, path}
		}
		return append(strings.Fields(value), path)
	}
	switch goos {
	case "darwin":
		return []string{"open", "-t", path}
	case "windows":
		return []string{"notepad", path}
	}
	return []string{"xdg-open", path}
}
