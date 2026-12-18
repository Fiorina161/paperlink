package vault

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// An entry note is the Markdown file named like its folder; this keeps Markdown
// documents that were scanned into an entry out of the lists.
const entryNote = `    - file.ext == "md"
    - 'file.folder.endsWith("/" + file.basename)'
`

const columns = `    order:
      - id
      - date
      - title
      - from
      - tags
    sort:
      - property: id
        direction: DESC
`

func view(name, groupBy, direction string) string {
	s := "  - type: table\n    name: " + name + "\n"
	if groupBy != "" {
		s += "    groupBy:\n      property: " + groupBy + "\n      direction: " + direction + "\n"
	}
	return s + columns
}

func base(folders []string, views ...string) string {
	s := "filters:\n  and:\n"
	if len(folders) == 1 {
		s += `    - file.inFolder("` + folders[0] + `")` + "\n"
	} else {
		s += "    - or:\n"
		for _, f := range folders {
			s += `        - file.inFolder("` + f + `")` + "\n"
		}
	}
	return s + entryNote + "views:\n" + strings.Join(views, "")
}

// BaseFiles returns the Obsidian Bases shipped in the Index folder.
func BaseFiles() map[string]string {
	all := []string{Documents, Archive}
	return map[string]string{
		"Active.base":  base([]string{Documents}, view("Active", "", "")),
		"Archive.base": base([]string{Archive}, view("Archive", "", "")),
		"All entries.base": base(all,
			view("By year", "year", "DESC"),
			view("By sender", "from", "ASC")),
	}
}

// writeBases adds the missing Bases files. Existing ones may have been
// customized in Obsidian and are left alone.
func (v Vault) writeBases() error {
	for name, content := range BaseFiles() {
		f, err := os.OpenFile(filepath.Join(v.Root, Index, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(content)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
