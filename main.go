// Command paperlink keeps an Obsidian vault of received documents and prints
// numbered PDFs from it.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
)

var version = ""

const usage = `paperlink keeps a numbered, printable record of received documents.

Usage:
  paperlink scan [--dry-run] <directory | file...>   add one entry to the vault
  paperlink print [--separate] [--booklet] [--out PATH] [--bw] <id | id..id>...
                                                     make printable PDFs
  paperlink index [--out PATH]                       make a PDF list of active entries
  paperlink config                                   edit the config file
  paperlink version

Options for every command:
  --vault PATH   vault folder (or PAPERLINK_VAULT, or the config file)
  --paper SIZE   letter (default) or a4 (or PAPERLINK_PAPER, or the config file)
`

type app struct {
	in  *bufio.Reader
	out io.Writer
	err io.Writer
}

func (a *app) warnf(format string, args ...any) {
	fmt.Fprintf(a.err, "warning: "+format+"\n", args...)
}

func main() {
	a := &app{in: bufio.NewReader(os.Stdin), out: os.Stdout, err: os.Stderr}
	if err := a.run(os.Args[1:]); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "paperlink:", err)
			os.Exit(1)
		}
	}
}

func (a *app) run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(a.out, usage)
		return nil
	}
	switch command, rest := args[0], args[1:]; command {
	case "scan":
		return a.scan(rest)
	case "print":
		return a.print(rest)
	case "index":
		return a.index(rest)
	case "config":
		return a.config(rest)
	case "version", "--version":
		v := version
		if info, ok := debug.ReadBuildInfo(); v == "" && ok {
			v = info.Main.Version
		}
		fmt.Fprintln(a.out, "paperlink", v)
		return nil
	case "help", "-h", "--help":
		fmt.Fprint(a.out, usage)
		return nil
	default:
		return fmt.Errorf("unknown command %q (see paperlink help)", command)
	}
}

// parse reads flags wherever they appear and returns the other arguments.
// Everything after "--" is an argument.
func (a *app) parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(a.err)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		if consumed := len(args) - len(rest); consumed > 0 && args[consumed-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// ask prints a prompt and reads one line. An empty answer returns def.
func (a *app) ask(prompt, def string) (string, error) {
	if def != "" {
		prompt += " [" + def + "]"
	}
	fmt.Fprint(a.out, prompt+": ")
	line, err := a.in.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		fmt.Fprintln(a.out)
		return "", errors.New("aborted, nothing written")
	}
	if line = strings.TrimSpace(line); line == "" {
		return def, nil
	}
	return line, nil
}
