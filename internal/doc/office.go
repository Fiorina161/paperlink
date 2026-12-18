package doc

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// officePDF converts an office document with LibreOffice. It works on a copy in
// work, because LibreOffice writes lock files next to what it opens.
func officePDF(source, work string) ([]byte, error) {
	program := FindOffice()
	if program == "" {
		return nil, fmt.Errorf("LibreOffice is not installed")
	}
	dir, err := os.MkdirTemp(work, "office-*")
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(source)
	if err != nil {
		return nil, err
	}
	input := filepath.Join(dir, "input"+strings.ToLower(filepath.Ext(source)))
	if err := os.WriteFile(input, data, 0o600); err != nil {
		return nil, err
	}
	// A private profile lets the conversion run while LibreOffice is open.
	profile := filepath.ToSlash(filepath.Join(work, "profile"))
	if !strings.HasPrefix(profile, "/") {
		profile = "/" + profile
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program,
		"-env:UserInstallation="+(&url.URL{Scheme: "file", Path: profile}).String(),
		"--headless", "--convert-to", "pdf", "--outdir", dir, input)
	cmd.WaitDelay = 5 * time.Second
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("LibreOffice failed: %v", err)
	}
	pdf, err := os.ReadFile(filepath.Join(dir, "input.pdf"))
	if err != nil {
		return nil, fmt.Errorf("LibreOffice produced no PDF: %s", strings.TrimSpace(string(output)))
	}
	return pdf, nil
}
