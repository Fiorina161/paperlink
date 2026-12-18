package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/Fiorina161/paperlink/internal/config"
	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

func (a *app) scan(args []string) error {
	fs := flag.NewFlagSet("scan", flag.ContinueOnError)
	vaultFlag := fs.String("vault", "", "vault folder")
	dryRun := fs.Bool("dry-run", false, "show the proposal, write nothing")
	operands, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	cfg, err := config.Load(*vaultFlag, "")
	if err != nil {
		return err
	}
	v := vault.Vault{Root: cfg.Vault}
	if runtime.GOOS == "windows" {
		if operands, err = expandWildcards(operands); err != nil {
			return err
		}
	}
	sources, err := a.collect(operands)
	if err != nil {
		return err
	}

	n := vault.Note{}
	for _, s := range sources {
		t, err := vault.CreationTime(s)
		if err != nil {
			return err
		}
		if t.After(n.Date) {
			n.Date = t.Local()
		}
	}
	y, m, d := n.Date.Date()
	n.Date = time.Date(y, m, d, 0, 0, 0, 0, time.Local)

	if err := a.propose(v, n, sources); err != nil {
		return err
	}
	if *dryRun {
		fmt.Fprintln(a.out, "\nDry run: nothing was written.")
		return nil
	}
	fmt.Fprintln(a.out)

	for confirmed := false; !confirmed; {
		if n.Title, err = a.ask("Title", n.Title); err != nil {
			return err
		}
		if n.From, err = a.ask("From", n.From); err != nil {
			return err
		}
		tags, err := a.ask("Tags (comma-separated)", strings.Join(n.Tags, ", "))
		if err != nil {
			return err
		}
		n.Tags = splitTags(tags)
		if n.Date, err = a.askDate(n.Date); err != nil {
			return err
		}
		if len(sources) > 1 {
			if sources, err = a.askOrder(sources); err != nil {
				return err
			}
		}
		fmt.Fprintln(a.out)
		if err := a.propose(v, n, sources); err != nil {
			return err
		}
		answer, err := a.ask("\nCreate this entry? [y]es, [e]dit, [n]o", "")
		if err != nil {
			return err
		}
		switch strings.ToLower(answer) {
		case "y", "yes":
			confirmed = true
		case "e", "edit":
		default:
			return errors.New("aborted, nothing written")
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	id, dir, err := v.Create(ctx, n, sources)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "\nCreated %s\n%s\n", id, dir)
	return nil
}

// expandWildcards does what a Unix shell would have done: Windows shells pass
// "*.jpg" through unchanged. Matches are sorted by name.
func expandWildcards(operands []string) ([]string, error) {
	var out []string
	for _, operand := range operands {
		if _, err := os.Stat(operand); err == nil || !strings.ContainsAny(operand, "*?") {
			out = append(out, operand)
			continue
		}
		// "[" is an ordinary character in Windows file names.
		matches, err := filepath.Glob(strings.ReplaceAll(operand, "[", "[[]"))
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("no file matches %s", operand)
		}
		out = append(out, matches...)
	}
	return out, nil
}

// collect turns the operands into the list of source files, in page order.
func (a *app) collect(operands []string) ([]string, error) {
	if len(operands) == 0 {
		return nil, errors.New("scan needs a directory or a list of files")
	}
	if len(operands) == 1 {
		if info, err := os.Stat(operands[0]); err == nil && info.IsDir() {
			return a.collectDir(operands[0])
		}
	}
	for _, path := range operands {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			return nil, fmt.Errorf("%s is a directory: give one directory, or only files", path)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s is not a regular file", path)
		}
	}
	return operands, nil
}

// collectDir lists the files directly in dir, sorted by name. Hidden files and
// system clutter are left out and reported.
func (a *app) collectDir(dir string) ([]string, error) {
	list, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return nil, err
	}
	var files, skipped []string
	for _, e := range list {
		path := filepath.Join(dir, e.Name())
		info, err := os.Stat(path) // follows symlinks
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		lower := strings.ToLower(e.Name())
		if strings.HasPrefix(lower, ".") || lower == "thumbs.db" || lower == "desktop.ini" {
			skipped = append(skipped, e.Name())
			continue
		}
		files = append(files, path)
	}
	if len(skipped) > 0 {
		fmt.Fprintf(a.out, "Ignoring hidden or system files: %s\n", strings.Join(skipped, ", "))
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no files in %s", dir)
	}
	return files, nil
}

// propose shows the number, the files and the date.
func (a *app) propose(v vault.Vault, n vault.Note, sources []string) error {
	id, err := v.NextID(n.Date.Year())
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Vault:  %s\nNumber: %s\nDate:   %s\n", v.Root, id, n.DateString())
	if n.Title != "" {
		fmt.Fprintf(a.out, "Title:  %s\n", n.Title)
	}
	if n.From != "" {
		fmt.Fprintf(a.out, "From:   %s\n", n.From)
	}
	if len(n.Tags) > 0 {
		fmt.Fprintf(a.out, "Tags:   %s\n", strings.Join(n.Tags, ", "))
	}
	fmt.Fprintln(a.out, "Files:")
	for i, name := range vault.StoredNames(sources) {
		fmt.Fprintf(a.out, "  %s\n", name)
		if reason := doc.Unprintable(sources[i]); reason != "" {
			fmt.Fprintf(a.out, "    WARNING: %s; it is copied but will not be in the printout\n", reason)
		}
	}
	return nil
}

func (a *app) askDate(current time.Time) (time.Time, error) {
	for {
		answer, err := a.ask("Date", current.Format(vault.DateLayout))
		if err != nil {
			return current, err
		}
		t, err := time.ParseInLocation(vault.DateLayout, answer, time.Local)
		if err == nil && t.Year() >= 1900 && t.Year() <= 2099 {
			return t, nil
		}
		fmt.Fprintln(a.out, "  Enter a date as YYYY-MM-DD.")
	}
}

func (a *app) askOrder(sources []string) ([]string, error) {
	for {
		example := make([]string, len(sources))
		for i := range example {
			example[i] = strconv.Itoa(len(sources) - i)
		}
		if len(example) > 5 {
			example = example[len(example)-5:]
		}
		answer, err := a.ask(fmt.Sprintf("New page order, as positions such as %q, or Enter to keep", strings.Join(example, " ")), "")
		if err != nil || answer == "" {
			return sources, err
		}
		if ordered, ok := reorder(sources, answer); ok {
			return ordered, nil
		}
		fmt.Fprintf(a.out, "  Give each position from 1 to %d exactly once.\n", len(sources))
	}
}

// reorder applies a permutation such as "3 1 2" to the list.
func reorder(list []string, order string) ([]string, bool) {
	fields := strings.FieldsFunc(order, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	if len(fields) != len(list) {
		return nil, false
	}
	var out []string
	var seen []int
	for _, f := range fields {
		i, err := strconv.Atoi(f)
		if err != nil || i < 1 || i > len(list) || slices.Contains(seen, i) {
			return nil, false
		}
		seen = append(seen, i)
		out = append(out, list[i-1])
	}
	return out, true
}

// splitTags reads a comma-separated list. Obsidian tags hold no spaces or "#".
func splitTags(s string) []string {
	var tags []string
	for _, t := range strings.Split(s, ",") {
		t = strings.Join(strings.Fields(strings.TrimLeft(strings.TrimSpace(t), "#")), "-")
		if t != "" && !slices.Contains(tags, t) {
			tags = append(tags, t)
		}
	}
	return tags
}
