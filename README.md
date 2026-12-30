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
style: manual                       # the look of the text, see Styles
fontsize: 12                        # text size for this note, 8 to 14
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

PDFs that you are done with can be moved to a `Printed` folder inside the output
folder: paperlink looks there too, so only new and changed notes come out. To
print one again, delete it from `Printed`. A new version of paperlink still makes
them all again.

Each PDF also has a property `paperlink-format`, `page` or `booklet`, so that a
print script can choose the printer settings. For example,
`exiftool -s3 -paperlink-format note.pdf` shows it.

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
style: none        # look of the text: none, or one of the styles below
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

## Properties on paper

The properties of a note are printed under its title, followed by a rule: your own
and those paperlink uses, such as `print`, `style` or `source`. Each has a line of
its own, aligned left, in the order written. Empty properties are left out.

```yaml
rendement: 8 portions
preparation: 20 min
cuisson: 2 h
```

> **Sauce à spaghetti**<br>
> Rendement: 8 portions<br>
> Preparation: 20 min<br>
> Cuisson: 2 h

A note with properties opens with its title. A note without text is printed as a
page of its own only when it has properties besides those paperlink uses. Attached
Markdown shows its properties under its file name.

## Text size: `fontsize`

The `fontsize` of `paperlink.yaml` can be overridden for one note with a `fontsize`
property, from 8 to 14. It applies to the whole printout of the note: the cover,
the text and attached text files, with or without a `style`.

## Line breaks: `wrap`

In Markdown a single line break is a space: lines typed one under the other are
joined into one paragraph, and a blank line starts a new one. That is what happens
when `wrap` is absent or `true`. With `wrap: false`, every line break is printed as
typed, which suits addresses, poems and lists written without bullets.

| In the note | `wrap: true` | `wrap: false` |
| --- | --- | --- |
| `12 Harbour Road`<br>`Old Town` | 12 Harbour Road Old Town | 12 Harbour Road<br>Old Town |

`wrap` applies to the note and to attached Markdown. Code blocks always keep their
line breaks.

## Styles: `style`

`style` gives the typeset text one of eight looks, for the note and for attached
Markdown. The cover, the page stamps and other files do not change.

Set it for the whole vault in `paperlink.yaml`, for one note in its properties,
or both. The note wins:

| In `paperlink.yaml` | In the note | The note is printed |
| --- | --- | --- |
| nothing, or `none` | nothing | without a style |
| nothing, or `none` | `style: book` | as `book` |
| `style: manual` | nothing | as `manual` |
| `style: manual` | `style: book` | as `book` |
| `style: manual` | `style: none` | without a style |

```yaml
---
print: page
style: book
---
```

Styled or not, the text has your `fontsize`: that of the note, else that of
`paperlink.yaml`, else 10. A style keeps its proportions at every size: titles and
headings grow and shrink with the text. The styles were designed for a body text of
12 pt (13 pt for `margin` and `journal`).

| `style` | Suits | Look |
| --- | --- | --- |
| `book` | Stories, essays | Justified and indented, centred italic title, spaced capitals, drop capital |
| `margin` | Mixed text | Footnotes beside their line in a wide right margin |
| `manual` | Technical text | Numbered sections in boxes, full table grids, heavy boxes for warnings |
| `journal` | Dense technical text | Two justified columns, running head, numbered paragraphs and equations |
| `swiss` | Reports, overviews | Very large title over a heavy rule, section labels in a left column |
| `typewriter` | Drafts, memos | Underlined headings, dashed rules |
| `quiet` | Short literary pieces | Narrow column, airy lines, title down the right edge |
| `zine` | For fun | Tilted black bars behind the headlines |

### Samples

One note, [sample.md](docs/styles/sample.md), printed in each style. Click a page
for the whole PDF.

<table>
<tr>
<td align="center"><a href="docs/styles/book.pdf"><img src="docs/styles/book.png" width="200" alt="The book style"><br><code>book</code></a></td>
<td align="center"><a href="docs/styles/margin.pdf"><img src="docs/styles/margin.png" width="200" alt="The margin style"><br><code>margin</code></a></td>
<td align="center"><a href="docs/styles/manual.pdf"><img src="docs/styles/manual.png" width="200" alt="The manual style"><br><code>manual</code></a></td>
<td align="center"><a href="docs/styles/journal.pdf"><img src="docs/styles/journal.png" width="200" alt="The journal style"><br><code>journal</code></a></td>
</tr>
<tr>
<td align="center"><a href="docs/styles/swiss.pdf"><img src="docs/styles/swiss.png" width="200" alt="The swiss style"><br><code>swiss</code></a></td>
<td align="center"><a href="docs/styles/typewriter.pdf"><img src="docs/styles/typewriter.png" width="200" alt="The typewriter style"><br><code>typewriter</code></a></td>
<td align="center"><a href="docs/styles/quiet.pdf"><img src="docs/styles/quiet.png" width="200" alt="The quiet style"><br><code>quiet</code></a></td>
<td align="center"><a href="docs/styles/zine.pdf"><img src="docs/styles/zine.png" width="200" alt="The zine style"><br><code>zine</code></a></td>
</tr>
</table>

A styled text opens with its title: the `title` property, else a `# heading` on its
first line, else the name of the note. In `quiet`, a title of more than 34
characters is set across the page instead of down its edge. In a booklet every
style has one column and narrow margins, and margin notes become footnotes.

**Warnings.** A `> [!warning]`, `[!caution]`, `[!danger]` or `[!attention]` callout
gets a heavier frame in `manual`.

**Fonts.** Each style takes the first of these that your computer has, so it works
without installing anything. The first name is the font the style was designed
with; the others are look-alikes, the last of which comes with TeX.

| `style` | Fonts, best first |
| --- | --- |
| `book` | EB Garamond, Garamond, Hoefler Text, Baskerville, TeX Gyre Pagella |
| `margin` | Spectral Light, Charter, Cambria, TeX Gyre Schola |
| `manual` | IBM Plex Sans, Helvetica Neue, Segoe UI, Arial, TeX Gyre Heros |
| `journal` | Old Standard, Century Schoolbook, TeX Gyre Schola |
| `swiss` | Inter, Helvetica Neue, Arial, TeX Gyre Heros |
| `typewriter` | Courier Prime, Courier New, TeX Gyre Cursor |
| `quiet` | Shippori Mincho, Hiragino Mincho, Yu Mincho, Noto Serif CJK, TeX Gyre Termes |
| `zine` | Special Elite, American Typewriter, Courier New, TeX Gyre Cursor; headlines in Anton, Impact or TeX Gyre Heros Condensed |

A full TeX installation brings EB Garamond, Spectral, IBM Plex, Old Standard and
Inter. The others can be added for the exact look; on macOS:
`brew install --cask font-courier-prime font-shippori-mincho font-anton font-special-elite`.
The designs are described in [DESIGN.md](DESIGN.md), with samples in
[style-reference.pdf](style-reference.pdf).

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
