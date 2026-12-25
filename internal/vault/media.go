package vault

import (
	"path/filepath"
	"strings"
)

// noPaper lists the extensions of files that obviously cannot be put on paper.
// They are left out of printouts without a word. Documents that could be printed
// by other means (HEIC, HTML, .eml...) are not here: leaving those out is worth
// telling.
var noPaper = func() map[string]bool {
	m := map[string]bool{}
	for _, ext := range strings.Fields(`
		mp4 m4v mov avi mkv webm wmv flv mpg mpeg 3gp mts m2ts vob ogv
		mp3 m4a m4b wav aac flac ogg oga opus wma aif aiff amr caf mid midi
		zip gz tgz bz2 xz zst 7z rar tar iso dmg img
		exe msi dll so dylib bin jar apk ipa deb rpm pkg app
		ttf otf ttc woff woff2 db sqlite kdbx`) {
		m["."+ext] = true
	}
	return m
}()

// NoPaper reports whether a file is video, sound, an archive, a program, a font
// or a database.
func NoPaper(name string) bool { return noPaper[strings.ToLower(filepath.Ext(name))] }
