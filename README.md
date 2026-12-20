# paperlink

Manages paper documents from an Obsidian vault.

paperlink keeps a digital copy of every document you receive in a vault of plain
files, and prints uniform, numbered, black-and-white-friendly PDFs from it. The
vault is the master; print PDFs are made only when you ask for them.

| Command | Purpose |
| --- | --- |
| `scan` | Read a directory or a list of files into the vault as one numbered entry |
| `print` | Create the printable PDF(s) for one or more entries |
| `index` | Create a PDF index of the active entries |

## Install

Download the archive for your system from the
[releases page](https://github.com/Fiorina161/paperlink/releases), unpack it and
put `paperlink` (`paperlink.exe` on Windows) somewhere on your `PATH`. Each is a
single static binary.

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

`scripts/release.sh <version>` builds the release archives into `dist/`.

GitHub Actions tests every push on Linux, Windows and macOS. Pushing a tag such
as `v0.2.0` also builds the archives and publishes them as a release.

## Dependencies

|  | Windows | macOS | Linux |
| --- | --- | --- | --- |
| To build | Go 1.26 or newer | Go 1.26 or newer | Go 1.26 or newer |
| To run | The `paperlink` binary only; no Go needed | The binary only | The binary only |
| Fonts | Arial is present; Helvetica Neue only if installed by the user | Helvetica Neue ships with the system | Install Liberation Sans or DejaVu Sans if no Helvetica or Arial is present |
| Optional | LibreOffice, for Word, Excel and ODF files | LibreOffice | LibreOffice |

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
are still copied into the vault, and the cover sheet lists them as not included.

paperlink looks for LibreOffice on the `PATH` and in its usual install folder.
Set `PAPERLINK_SOFFICE` to the program to use another one, or to `none` to
disable it.

## Configuration

The vault path comes from, in order of priority:

1. the `--vault PATH` option;
2. the `PAPERLINK_VAULT` environment variable;
3. the config file.

| System | Config file |
| --- | --- |
| Windows | `%AppData%\paperlink\config.yaml` |
| macOS | `~/Library/Application Support/paperlink/config.yaml` |
| Linux | `~/.config/paperlink/config.yaml` |

```yaml
vault: ~/Documents/Vault
paper: letter          # or a4
```

Paper size is also set with `--paper` or `PAPERLINK_PAPER`. `PAPERLINK_CONFIG`
names another config file.

`paperlink config` opens the config file in `$VISUAL` or `$EDITOR`, or else in
the system's text editor (Notepad on Windows). It creates the file first if there
is none.

## Use

```sh
paperlink scan mydir                    # all files directly in mydir, sorted by name
paperlink scan file1 file2 file3        # the listed files, in this order
paperlink scan --dry-run mydir          # show the proposal, write nothing

paperlink print 26-0012                 # one entry
paperlink print 26-0012 26-0015         # several, in one PDF
paperlink print 26-0001..26-0020        # a range within one year
paperlink print 26-0012 26-0015 --separate --out prints/
paperlink print 26-0012 --bw            # images in pure black and white
paperlink print 26-0012 --booklet       # a folded booklet

paperlink index                         # writes index.pdf
paperlink index --out list.pdf
```

`scan` shows the number, the files and the date it proposes, asks for a title,
sender, tags, date and page order, and writes only after you confirm. It never
changes the source files. Hidden files in a scanned directory (such as
`.DS_Store`) are ignored.

`print` and `index` write to the current directory unless `--out` says otherwise,
and refuse to write inside the vault.

### What gets printed

| Source | Handling |
| --- | --- |
| PDF | Pages kept, shrunk to fit inside the margins |
| JPEG, PNG, TIFF | One page per image, grayscale, contrast normalized |
| Plain text, Markdown | Typeset |
| Word, Excel, ODF | Converted through LibreOffice |
| Anything else (HEIC, `.eml`, HTML, video, audio, ...) | Not converted; listed on the cover |

Every page is stamped `26-0012 · p. 2/5`. Each entry starts with a cover sheet
(aligned right, clear of fasteners, with the number in Arial Black if installed)
and is padded to an even number of pages, so it begins on a front side when
printed on both sides. Both side margins are at least 15 mm, so the pages can be
hole-punched on either side of the sheet.

With `--booklet`, the same pages are placed two to a side on landscape sheets, in
booklet order, at about two thirds of their size (65% on letter, 71% on A4).
Print double-sided, **flipped on the short edge**, then fold the stack in half.
Blank pages are added at the end to fill the last sheet. The file is named
`26-0012-booklet.pdf`.

## The vault

```
Vault/
  Documents/          active entries
    26-0012/
      26-0012.md      note: frontmatter and description
      01_scan_001.pdf
      02_IMG_2041.jpg
  Archive/            entries moved here whole
  Index/              Obsidian Bases
```

Entries are numbered `YY-NNNN`. To archive an entry, move its folder from
`Documents/` to `Archive/`. `[[26-0012]]` links keep working.

Each note has the fields `id`, `year`, `seq`, `title`, `date`, `from`, `tags`
and `files`. `files` is the page order used by `print`. Spaces in a tag are
replaced with hyphens, as Obsidian tags cannot contain them.

`Index/` holds the Bases for active, archived and all entries (by year and by
sender). They need the Bases core plugin of a recent Obsidian, with the vault
folder itself opened as the Obsidian vault. Files you have changed are not
overwritten; delete one to get the original back on the next scan.

## Development

```sh
go test ./...
```

Tests that need a system font or LibreOffice are skipped when it is missing. Set
`PAPERLINK_KEEP` to a folder to keep the PDFs the tests produce.
