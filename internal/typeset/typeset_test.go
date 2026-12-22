package typeset

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fiorina161/paperlink/internal/vault"
)

func TestObsidian(t *testing.T) {
	in := strings.Join([]string{
		"A [[Note]] and [[Note|an alias]] and [[Note#Heading]] and [[#Local]].",
		"Hidden %%comment%% text, and a %%multi",
		"line comment%% end.",
		"==marked== text.",
		"![[pic.png|300]] ![[scan.pdf]] ![[Some note]]",
		"> [!tip]- Folded title",
		"> [!note]",
		"> body",
		"```",
		"[[not a link]] %%not a comment%% ==nor this==",
		"```",
		"after",
	}, "\n")
	want := strings.Join([]string{
		"A Note and an alias and Note and Local.",
		"Hidden  text, and a  end.",
		"marked text.",
		"![](<pic.png>) ![](<scan.pdf>) ",
		"> **Folded title**  ",
		"> **Note**  ",
		"> body",
		"```",
		"[[not a link]] %%not a comment%% ==nor this==",
		"```",
		"after",
	}, "\n")
	if got := obsidian(in); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestDemath(t *testing.T) {
	in := "𝗯𝗼𝗹𝗱 and 𝘪𝘵𝘢𝘭𝘪𝘤 words, 𝟭𝟮𝟯, 𝑩𝒐𝒕𝒉! plain 𝙼𝚘𝚗𝚘"
	want := "**bold** and *italic* words, **123**, ***Both***! plain Mono"
	if got := demath(in); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestFallbackBlocks(t *testing.T) {
	text := "before\n```\nplain\n```\n```\n┌─┐\n```\nafter"
	got := fallbackBlocks(text, func(r rune) bool { return r < 0x2500 })
	if strings.Count(got, `\fallbackmono`) != 1 || !strings.Contains(got, "┌─┐") || strings.Index(got, `\begingroup`) < strings.Index(got, "plain") {
		t.Errorf("only the block with box drawing should use the fallback:\n%s", got)
	}
}

func TestProcessImages(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Attachments"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Attachments", "a b.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	var warnings []string
	warnf := func(f string, a ...any) { warnings = append(warnings, f) }
	text := "![](<a%20b.png>)\ntext ![300](a%20b.png) and ![](https://example.com/x.png) ![](gone.png) ![](x.heic)\n```\n![](code.png)\n```"
	got := processImages(text, filepath.Join(root, "Notes"), t.TempDir(), vault.NewResolver(root), warnf)
	abs := filepath.ToSlash(filepath.Join(root, "Attachments", "a b.png"))
	for _, want := range []string{"![](<" + abs + ">)\n\ntext", "![](https://example.com/x.png)", "*[missing image: gone.png]*", "![](code.png)"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is not in\n%s", want, got)
		}
	}
	if len(warnings) < 1 {
		t.Error("no warning for the missing image")
	}
}

func TestRender(t *testing.T) {
	if err := Available(); err != nil {
		t.Skip(err)
	}
	if have := installedFamilies(); have == nil {
		t.Skip("no fontconfig")
	}
	var warnings []string
	data, err := Render(Options{
		Text: "# Title\n\nSome **text** with a [[wikilink]] and 𝗯𝗼𝗹𝗱.\n\n```\n┌─┐\n```\n", Dir: t.TempDir(),
		Res: vault.NewResolver(""), Work: t.TempDir(), PaperW: 139.7, PaperH: 215.9, Side: 11, Top: 11, Bottom: 15,
		FontSize: 10, Warnf: func(f string, a ...any) { warnings = append(warnings, f) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "%PDF") {
		t.Error("not a PDF")
	}
	if len(warnings) > 0 {
		t.Log(warnings)
	}
}

func TestTitleBlock(t *testing.T) {
	got := titleBlock("R&D_notes  50% #1 {a}", true)
	want := "```{=latex}\n\\begingroup\\renewcommand*{\\raggedsection}{\\centering}\\section*{{\\blackfont\\mdseries R\\&D\\_notes 50\\% \\#1 \\{a\\}}}\\endgroup\n```\n\n"
	if got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
	if got := titleBlock("Plain", false); got != "```{=latex}\n\\begingroup\\renewcommand*{\\raggedsection}{\\centering}\\section*{Plain}\\endgroup\n```\n\n" {
		t.Errorf("without Arial Black: %q", got)
	}
}
