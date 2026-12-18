package main

import (
	"errors"
	"flag"
	"fmt"
	"strconv"
	"time"

	"github.com/Fiorina161/paperlink/internal/config"
	"github.com/Fiorina161/paperlink/internal/doc"
	"github.com/Fiorina161/paperlink/internal/vault"
)

func (a *app) index(args []string) error {
	fs := flag.NewFlagSet("index", flag.ContinueOnError)
	vaultFlag := fs.String("vault", "", "vault folder")
	paper := fs.String("paper", "", "letter or a4")
	out := fs.String("out", "index.pdf", "output file")
	operands, err := a.parse(fs, args)
	if err != nil {
		return err
	}
	if len(operands) > 0 {
		return fmt.Errorf("index takes no arguments, got %q", operands[0])
	}
	cfg, err := config.Load(*vaultFlag, *paper)
	if err != nil {
		return err
	}
	v := vault.Vault{Root: cfg.Vault}
	if err := outsideVault(v, *out); err != nil {
		return err
	}
	ids, err := v.ActiveIDs()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return errors.New("no active entry in " + v.Root)
	}
	var rows []doc.IndexRow
	for _, id := range ids {
		dir, err := v.Find(id)
		if err != nil {
			return err
		}
		n, err := vault.ReadNote(dir)
		if err != nil {
			a.warnf("%s: %v", id, err)
			rows = append(rows, doc.IndexRow{ID: id, Title: "(the note cannot be read)"})
			continue
		}
		rows = append(rows, doc.IndexRow{ID: id, Date: n.DateString(), Title: n.Title, From: n.From,
			Files: strconv.Itoa(len(n.Files))})
	}
	options, cleanup, err := a.renderOptions(cfg)
	if err != nil {
		return err
	}
	defer cleanup()
	data, err := doc.Index(rows, time.Now(), options)
	if err != nil {
		return err
	}
	if err := writeFile(*out, data); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "Wrote", *out)
	return nil
}
