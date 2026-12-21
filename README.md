# paperlink

Prints the notes of an Obsidian vault that are marked for printing, as uniform,
numbered, black-and-white-friendly PDFs.

Every printout looks the same: a cover sheet, the text of the note, then the
files it lists or embeds, each page stamped with the name of the note and its
page number. Paper size and text size are set once for the vault.

## Use

Mark a note for printing with a property:

```yaml
---
print: page        # or booklet; none, or no property, means not printed
---
```

Then run paperlink on the vault, or on a folder of it. It makes one PDF for each
marked note.

```sh
paperlink                       # the marked notes in the current folder and below
paperlink ~/Vault               # every marked note of the vault
paperlink ~/Vault Documents     # only those under Documents/ (a folder of the vault)
paperlink Documents/Sub         # a folder; the vault is found above it
paperlink Documents/Note.md     # one note, printed even if it is not marked
paperlink --dry-run ~/Vault     # list what would be printed
paperlink --init ~/Vault        # write a commented paperlink.yaml
paperlink --out ~/Prints ...    # choose the folder for the PDFs
```

The PDFs are named after the notes (`Note.pdf`, `Note-booklet.pdf`). Notes with the
same name get a number. They go to `--out`, else to `output:` in the settings,
else to the current folder, which must then be outside the vault.

- `print: page` makes full pages. The margins on both sides leave room for hole
  punching. Print double-sided.
- `print: booklet` makes pages of half a sheet, two to a side in booklet order.
  Print double-sided, flipping on the short edge, at actual size, then fold.

Each document starts on a front side: it is padded with blank pages, numbered like
the others, to an even number of pages (a multiple of four for a booklet).

## Settings

Everything that should not change from note to note is in `paperlink.yaml` at the
root of the vault. paperlink finds it from the folder you give, going up, like
git finds `.git`. Without one, the defaults apply.

```yaml
paper: letter      # or a4
fontsize: 10       # body text, 9 to 12
bw: false          # images in pure black and white instead of grays
output: ~/Prints   # folder for the PDFs
```

## What is printed

**The cover sheet** is always there, aligned right so that fasteners do not hide it:
the name of the note (or its `id` property) large, in Arial Black if installed, the
date, the title and the sender, and the list of every file with its pages. A file
that cannot be printed is listed as not included, with the reason.

**The note** is typeset with its headings, lists, tables, quotes, code (in
monospace), task lists and pictures. The properties used are `id` (printed instead
of the note name, if present), `title` (else the first heading), `date` (else the
date the file was created) and `from`. All are optional.

Obsidian's own syntax is handled: `[[wikilinks]]` become their text, `%%comments%%`
and `==highlight==` marks disappear, callouts become quotes with a bold title,
and the "mathematical" bold and italic letters pasted from social networks become
real emphasis. Mermaid diagrams are printed as code.

**Files** come after the note, in this order: the `files` property (names of files
in the note's folder), then the files embedded in the note that are not pictures
(`![[invoice.pdf]]`). Pictures embedded in the text (`![[photo.jpg]]` or
`![](photo.jpg)`) are drawn where they are. Embedded files are found as Obsidian
finds them: next to the note, from the root of the vault, or by name anywhere in it.

| File | Handling |
| --- | --- |
| PDF | Pages kept, shrunk to fit inside the margins |
| JPEG, PNG, GIF, WebP, TIFF | One page per image (per page for TIFF), grayscale, contrast normalized |
| Plain text, Markdown | Typeset |
| Word, Excel, ODF | Converted through LibreOffice |
| Anything else (HEIC, `.eml`, HTML, video, audio, ...) | Not converted; listed on the cover |

In a booklet, pages of other documents are shrunk to the half page, and paperlink
warns when that makes them much smaller. Use `print: page` for scans.

Stamps read `Name · p. 2/5`, counting the cover and any blank page. Lines are never
thinner than 0.5 pt, and nothing is lighter than a gray that prints solid.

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

|  | Windows | macOS | Linux |
| --- | --- | --- | --- |
| To build | Go 1.26 or newer | Go 1.26 or newer | Go 1.26 or newer |
| To run | The `paperlink` binary only; no Go needed | The binary only | The binary only |
| Fonts | Arial is present; Helvetica Neue only if installed by the user | Helvetica Neue ships with the system | Install Liberation Sans or DejaVu Sans if no Helvetica or Arial is present |
| Optional | LibreOffice, for Word, Excel and ODF files | LibreOffice | LibreOffice |

The text font is the first installed of Helvetica Neue, Helvetica, Arial, Liberation
Sans and DejaVu Sans; code and plain text use Menlo, Consolas, Courier New,
Liberation Mono or DejaVu Sans Mono. The fonts used are embedded in the PDF, and
paperlink prints which one it chose.

Fonts on Linux, if needed:

```sh
sudo apt install fonts-liberation            # Debian, Ubuntu
sudo dnf install liberation-sans-fonts       # Fedora
sudo pacman -S ttf-liberation                # Arch
```

LibreOffice (optional):

```sh
winget install TheDocumentFoundation.LibreOffice   # Windows
brew install --cask libreoffice                    # macOS
sudo apt install libreoffice                       # Debian, Ubuntu
sudo dnf install libreoffice                       # Fedora
sudo pacman -S libreoffice-fresh                   # Arch
```

Without LibreOffice, only the conversion of office documents stops working: they
are listed on the cover as not included. paperlink looks for LibreOffice on the
`PATH` and in its usual install folder. Set `PAPERLINK_SOFFICE` to the program to
use another one, or to `none` to disable it.

## Development

```sh
go test ./...
```

Tests that need a system font or LibreOffice are skipped when it is missing. Set
`PAPERLINK_KEEP` to a folder to keep the PDFs the tests produce.
