# paperlink

Prints the notes of an Obsidian vault that are marked for printing, as uniform,
numbered PDFs.

Every printout looks the same: a cover sheet, the text of the note, then the
files it lists, each page stamped with the name of the note and its
page number. Paper size and text size are set once for the vault.

## Use

Mark a note for printing with a property:

```yaml
---
print: page        # or booklet; none, or no property, means not printed

# all of the following are optional
files: [invoice.pdf, photo.png]     # files to print after the note, or  files: all
title: Brake replacement            # heads the cover instead of the id or note name
description: Garage visit, invoice  # subtitle on the cover
id: "26-0042"                       # names the note in the page stamps
date: 2026-12-10                    # else the date the file was created
source: Garage Dupuis               # who or where it comes from, on the cover
style: C                            # the look of the text, see Styles
wrap: false                         # keep the line breaks as typed
---
```

Then run paperlink on the vault, or on a folder of it. It makes one PDF for each
marked note, named after the note (`Note.md` becomes `Note.pdf`).

```sh
paperlink                       # the marked notes in the current folder and below
paperlink ~/Vault               # every marked note of the vault
paperlink ~/Vault Documents     # only those under Documents/ (a folder of the vault)
paperlink Documents/Sub         # a folder; the vault is found above it
paperlink Documents/Note.md     # one note, printed even if it is not marked
paperlink --dry-run ~/Vault     # list what would be printed
paperlink --force ~/Vault       # print again even the notes that are up to date
paperlink --init ~/Vault        # write a commented paperlink.yaml
```

The PDFs go to the folder set by `output:` in `paperlink.yaml`. Notes with the
same name get a number (`Note-2.pdf`).

- `print: page` makes full pages. The margins on both sides leave room for hole
  punching. Print double-sided.
- `print: booklet` makes pages of half a sheet, two to a side in booklet order.
  Print double-sided, flipping on the short edge, at actual size, then fold.

A note is skipped when its PDF is already in the output folder and nothing it is
made of has changed: the note, the files it lists, the images it draws, the
settings, or the version of paperlink. paperlink records a fingerprint of these
in the PDF itself, so there is no other state to keep: delete a PDF to print it
again, or use `--force` to print everything again (for example after installing a
font). `--dry-run` shows which notes are `unchanged`.

Each document starts on a front side: it is padded with blank pages, numbered like
the others, to an even number of pages (a multiple of four for a booklet).

## Settings

Everything that should not change from note to note is in `paperlink.yaml` at the
root of the vault. paperlink finds it from the folder you give, going up, like
git finds `.git`; `paperlink --init` writes one. A vault needs it.

```yaml
output: ~/Prints   # folder for the PDFs (required); relative to the vault otherwise
paper: letter      # or a4
fontsize: 10       # body text, 9 to 12
bw: false          # images in pure black and white instead of grays
```

## What is printed

**The cover sheet** is always there. On full pages it is aligned right, so that
fasteners do not hide it; on a booklet it is centred. From top to bottom: the `title` property large (else the `id` property, else
the name of the note); the `description` property as a subtitle; the date; the
`id`, if a title took its place; the source; and, if the note has other files, the list of every file with its
pages. File names start on the left, and notes are listed without `.md`. The
title is 18 pt bold; everything else is at your `fontsize`.
A file that
cannot be printed is listed as not included, with the reason. Video, sound,
archives, programs, fonts and databases are left out without a word.

**The note** is typeset by pandoc and XeLaTeX, as [mdbooklet](https://github.com/Fiorina161/mdbooklet)
does: serif text, headings, lists, tables, quotes, syntax-highlighted code, images
(including `![[embeds]]` found anywhere in the vault), and Mermaid diagrams when
`mmdc` is installed. Obsidian's syntax is handled: wikilinks become their text,
`%%comments%%` and `==highlights==` disappear, callouts become framed boxes with a bold
title, and the "mathematical" bold and italic letters pasted from social networks
become real emphasis. A symbol the text font lacks, such as ★, is taken from
another installed font; colour emoji cannot be printed. LaTeX commands are not interpreted. The properties used are
`id` (identifies the note in the page stamps and on the cover), `title` (replaces
it as the large line of the cover), `description` (the subtitle there), `date`
(else the date the file was created) and `source` (who or
where it comes from, such as the web address a clipper saved). All are optional.

**Line breaks.** A single line break in a note is normally a space, as usual in
Markdown. With `wrap: false` every line break is kept, in the note and in attached
Markdown.

## Styles

`style` changes the look of the typeset text: the note and attached Markdown. The
cover, the page stamps and other files are not affected. Without it, the text is set
in the usual serif at your `fontsize`; a styled text has the size of its style.

| `style` | Or | Look | Font |
| --- | --- | --- | --- |
| `A` | `book` | Justified, indented, centred italic title, drop capital | EB Garamond |
| `B` | `margin` | Footnotes beside their line, in a wide right margin | Spectral Light |
| `C` | `manual` | Numbered sections in boxes, full table grids, heavy warnings | IBM Plex Sans and Mono |
| `D` | `journal` | Two columns, running head, numbered paragraphs and equations | Old Standard |
| `E` | `swiss` | Very large title, section labels in a left column | Inter |
| `F` | `typewriter` | Underlined headings, dashed rules | Courier Prime |
| `G` | `quiet` | Narrow column, airy lines, title down the right edge | Shippori Mincho |
| `H` | `zine` | Tilted black headline bars | Anton and Special Elite |

A styled text opens with its title: the `title` property, else a `# heading` on its
first line, else the name of the note. In a booklet every style has one column and
narrow margins, and margin notes become footnotes.

The fonts of A to E come with a full TeX installation. Courier Prime, Shippori
Mincho, Anton and Special Elite must be installed; on macOS:
`brew install --cask font-courier-prime font-shippori-mincho font-anton font-special-elite`.
A missing font is replaced, with a warning.

**Files** come after the note, which is the first document (a note without text of its
own is left out, and only its files are printed): those listed in `files`, in order, or every file in
the note's folder with `files: all` (the note itself, hidden files and `paperlink.yaml` excepted, in
name order; folders are not entered). Names are relative to the note's folder.

| File | Handling |
| --- | --- |
| PDF | Pages kept, shrunk to fit inside the margins |
| JPEG, PNG, GIF, WebP, TIFF | One page per image (per page for TIFF), grayscale, contrast normalized |
| Plain text | Typeset in monospace |
| Markdown | Typeset like a note, under its file name (without `.md`) as a centred 18 pt title |
| Word, Excel, ODF | Converted through LibreOffice |
| HEIC, `.eml`, HTML and other documents | Not converted; listed on the cover |
| Video, audio, archives, programs, fonts, databases | Ignored |

In a booklet, pages of other documents are shrunk to the half page, and paperlink
warns when that makes them much smaller. Use `print: page` for scans.

Stamps read `Name · p. 2/5`, counting the cover and any blank page.

## Install

Download the archive for your system from the
[releases page](https://github.com/Fiorina161/paperlink/releases), unpack it and
put `paperlink` (`paperlink.exe` on Windows) somewhere on your `PATH`. Each is a
single static binary. Releases up to v0.1.0 have the earlier `scan`, `print` and
`index` commands, which are not described here.

| System | Archive |
| --- | --- |
| macOS, Apple silicon | `paperlink-<version>-macos-arm64.tar.gz` |
| macOS, Intel | `paperlink-<version>-macos-amd64.tar.gz` |
| Windows | `paperlink-<version>-windows-amd64.zip` (or `arm64`) |
| Linux | `paperlink-<version>-linux-amd64.tar.gz` (or `arm64`) |

The binaries are not signed with a developer certificate. If macOS refuses to run
a downloaded copy, remove the quarantine mark:

```sh
xattr -d com.apple.quarantine paperlink
```

Or build from source with Go:

```sh
git clone https://github.com/Fiorina161/paperlink.git
cd paperlink
go build -o paperlink .        # on Windows: go build -o paperlink.exe .
```

`scripts/release.sh <version>` builds the release archives into `dist/`. GitHub
Actions tests every push on Linux, Windows and macOS; pushing a tag such as
`v0.2.0` also builds the archives and publishes them as a release.

## Dependencies

| | |
| --- | --- |
| To build | Go 1.26 or newer |
| To run | The `paperlink` binary |
| Text of notes | [pandoc](https://pandoc.org) 3 or newer, and XeLaTeX with KOMA-Script (TeX Live, MacTeX or MiKTeX) |
| Mermaid diagrams | [mermaid-cli](https://github.com/mermaid-js/mermaid-cli) (`mmdc`) and a Chromium-based browser; without them, diagrams print as code |
| Images other than PNG, JPEG, PDF inside notes | ImageMagick (macOS also uses `sips`) |
| Word, Excel, ODF files | LibreOffice |

Notes without text, only a list of files, need none of the above but LibreOffice for
office files. Without pandoc and XeLaTeX, a note with text is reported as failed.

Fonts: everything is set in a serif. The text of a note uses the first installed
of Times New Roman, Libertinus Serif, Charter, ...; the cover and stamps use Times
New Roman, Liberation Serif or DejaVu Serif. Code and plain text files are in a
monospace: the first installed of IBM Plex Mono, Menlo, Inconsolata, Consolas, ...
paperlink prints which serif it chose for the cover.

Installing the requirements:

```sh
brew install pandoc && brew install --cask mactex-no-gui libreoffice   # macOS
winget install JohnMacFarlane.Pandoc MiKTeX.MiKTeX TheDocumentFoundation.LibreOffice   # Windows
sudo apt install pandoc texlive-xetex texlive-latex-extra fonts-liberation libreoffice  # Debian, Ubuntu
sudo dnf install pandoc texlive-xetex liberation-fonts libreoffice                      # Fedora
```

paperlink looks for LibreOffice on the `PATH` and in its usual install folder. Set
`PAPERLINK_SOFFICE` to the program to use another one, or to `none` to disable it.

## Development

```sh
go test ./...
```

Tests that need a system font, pandoc with XeLaTeX or LibreOffice are skipped when it is missing. Set
`PAPERLINK_KEEP` to a folder to keep the PDFs the tests produce.
