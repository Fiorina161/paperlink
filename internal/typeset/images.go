package typeset

import (
	"fmt"
	"github.com/Fiorina161/paperlink/internal/vault"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// ---- images -------------------------------------------------------------

var (
	reImg     = regexp.MustCompile(`!\[([^\]]*)\]\((<[^>]*>|[^)\s]*)(?:\s+"[^"]*")?\)`)
	reSizeAlt = regexp.MustCompile(`^\d+(x\d+)?$`)
	reRemote  = regexp.MustCompile(`^(?i:https?:|data:|file:)`)
	latexOK   = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".pdf": true}
	convertOK = map[string]bool{".gif": true, ".webp": true, ".tiff": true, ".tif": true, ".bmp": true, ".heic": true, ".avif": true, ".svg": true}
)

// convertImage turns formats LaTeX can't read into PNG.
func convertImage(src, td string, n int) (string, error) {
	dst := filepath.Join(td, fmt.Sprintf("img%d.png", n))
	if strings.ToLower(filepath.Ext(src)) != ".svg" {
		if _, err := exec.LookPath("sips"); err == nil {
			if exec.Command("sips", "-s", "format", "png", src, "--out", dst).Run() == nil {
				return dst, nil
			}
		}
	}
	tools := []string{"magick", "convert"}
	if runtime.GOOS == "windows" {
		tools = tools[:1] // convert.exe is a Windows disk utility
	}
	for _, t := range tools {
		if p, err := exec.LookPath(t); err == nil {
			args := []string{"-density", "200", src + "[0]", dst}
			if exec.Command(p, args...).Run() == nil {
				return dst, nil
			}
		}
	}
	return "", fmt.Errorf("no converter available for %s", filepath.Ext(src))
}

// processImages resolves every local image to an absolute path (searching the
// Obsidian vault by file name when needed), converts unsupported formats, drops
// Obsidian size hints used as alt text, and puts image-only lines in their own
// paragraph so they become centred figures.
func processImages(text, srcDir, td string, res *vault.Resolver, warnf func(string, ...any)) string {
	n := 0
	lines := strings.Split(text, "\n")
	var out []string
	inFence := false
	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if inFence || !strings.Contains(line, "![") {
			out = append(out, line)
			continue
		}
		whole := false
		if loc := reImg.FindStringIndex(strings.TrimSpace(line)); loc != nil &&
			loc[0] == 0 && loc[1] == len(strings.TrimSpace(line)) {
			whole = true
		}
		line = reImg.ReplaceAllStringFunc(line, func(m string) string {
			g := reImg.FindStringSubmatch(m)
			alt, dest := g[1], strings.Trim(g[2], "<>")
			if reRemote.MatchString(dest) {
				return m
			}
			if vault.NoPaper(dest) {
				return ""
			}
			if reSizeAlt.MatchString(strings.TrimSpace(alt)) {
				alt = ""
			}
			if i := strings.Index(alt, "|"); i >= 0 { // alt|300
				alt = alt[:i]
			}
			path := dest
			if !strings.HasPrefix(filepath.ToSlash(dest), filepath.ToSlash(td)+"/") { // not one of our own diagrams
				path, _ = res.Find(srcDir, dest)
			}
			if path == "" {
				warnf("image not found: %s", dest)
				return "*[missing image: " + filepath.Base(dest) + "]*"
			}
			ext := strings.ToLower(filepath.Ext(path))
			if !latexOK[ext] {
				if !convertOK[ext] {
					warnf("unsupported image type: %s", path)
					return "*[unsupported image: " + filepath.Base(path) + "]*"
				}
				n++
				p2, err := convertImage(path, td, n)
				if err != nil {
					warnf("cannot convert %s: %v", path, err)
					return "*[unsupported image: " + filepath.Base(path) + "]*"
				}
				path = p2
			}
			return "![" + alt + "](<" + filepath.ToSlash(path) + ">)"
		})
		if whole {
			out = append(out, "", line, "")
		} else {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// ---- mermaid ------------------------------------------------------------

var reMermaid = regexp.MustCompile("(?ms)^```[ \\t]*mermaid[ \\t]*\\n(.*?)^```[ \\t]*$")

// renderMermaid replaces ```mermaid blocks with vector PDF images produced by
// a Mermaid CLI (mmdc, or the command given with --mermaid-cmd). If no renderer
// is available, or one diagram fails, the block is left as a code block.
func renderMermaid(text, td, font string, warnf func(string, ...any)) string {
	if !reMermaid.MatchString(text) {
		return text
	}
	var argv []string
	if p, err := exec.LookPath("mmdc"); err == nil {
		argv = []string{p}
	}
	if len(argv) == 0 {
		warnf("mermaid diagram(s) found but mermaid-cli (mmdc) is not installed; printed as code")
		return text
	}
	cfg := filepath.Join(td, "mermaid.json")
	conf := fmt.Sprintf(`{"theme":"neutral","themeVariables":{"fontFamily":%q}}`, font)
	os.WriteFile(cfg, []byte(conf), 0o644)
	// older mmdc needs --pdfFit to crop the PDF to the diagram; v11+ does it by default
	fit := false
	if o, err := exec.Command(argv[0], append(append([]string{}, argv[1:]...), "--help")...).CombinedOutput(); err == nil {
		fit = strings.Contains(string(o), "--pdfFit")
	}
	env := os.Environ()
	if b := mermaidBrowser(); b != "" {
		env = append(env, "PUPPETEER_EXECUTABLE_PATH="+b)
	}
	n := 0
	return reMermaid.ReplaceAllStringFunc(text, func(m string) string {
		n++
		g := reMermaid.FindStringSubmatch(m)
		in := filepath.Join(td, fmt.Sprintf("mermaid%d.mmd", n))
		out := filepath.Join(td, fmt.Sprintf("mermaid%d.pdf", n))
		os.WriteFile(in, []byte(g[1]), 0o644)
		args := append(append([]string{}, argv[1:]...), "-i", in, "-o", out, "-q", "-c", cfg, "-b", "transparent")
		if fit {
			args = append(args, "--pdfFit")
		}
		c := exec.Command(argv[0], args...)
		c.Env = env
		if o, err := c.CombinedOutput(); err != nil {
			warnf("mermaid diagram %d failed (kept as code): %v\n%s", n, err, tail(string(o), 400))
			return m
		}
		if _, err := os.Stat(out); err != nil {
			warnf("mermaid diagram %d produced no output (kept as code)", n)
			return m
		}
		return "\n![](<" + filepath.ToSlash(out) + ">)\n"
	})
}

// mermaidBrowser picks a Chromium-based browser for mmdc when the user hasn't
// set PUPPETEER_EXECUTABLE_PATH and Puppeteer has no browser of its own.
func mermaidBrowser() string {
	if os.Getenv("PUPPETEER_EXECUTABLE_PATH") != "" {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil {
		if st, err := os.Stat(filepath.Join(home, ".cache", "puppeteer")); err == nil && st.IsDir() {
			return ""
		}
	}
	for _, p := range browserPaths(runtime.GOOS, os.Getenv) {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}

// browserPaths lists the usual locations of Chromium-based browsers.
func browserPaths(goos string, env func(string) string) []string {
	switch goos {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		}
	case "windows":
		var out []string
		for _, root := range []string{env("ProgramFiles"), env("ProgramFiles(x86)"), env("LocalAppData")} {
			if root == "" {
				continue
			}
			for _, p := range []string{`Google\Chrome\Application\chrome.exe`, `BraveSoftware\Brave-Browser\Application\brave.exe`, `Microsoft\Edge\Application\msedge.exe`} {
				out = append(out, filepath.Join(root, p))
			}
		}
		return out
	}
	var out []string
	for _, n := range []string{"google-chrome", "chromium", "chromium-browser", "brave-browser", "microsoft-edge"} {
		out = append(out, "/usr/bin/"+n, "/snap/bin/"+n)
	}
	return out
}

// ImagePaths lists the local images a text draws: the files found, and for those
// that are not, "missing: " and the reference. The result is sorted.
func ImagePaths(text, srcDir string, res *vault.Resolver) []string {
	found := map[string]bool{}
	inFence := false
	for _, line := range strings.Split(obsidian(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
		}
		if inFence {
			continue
		}
		for _, g := range reImg.FindAllStringSubmatch(line, -1) {
			dest := strings.Trim(g[2], "<>")
			if reRemote.MatchString(dest) || vault.NoPaper(dest) {
				continue
			}
			if path, ok := res.Find(srcDir, dest); ok {
				found[path] = true
			} else {
				found["missing: "+dest] = true
			}
		}
	}
	list := make([]string, 0, len(found))
	for p := range found {
		list = append(list, p)
	}
	slices.Sort(list)
	return list
}
