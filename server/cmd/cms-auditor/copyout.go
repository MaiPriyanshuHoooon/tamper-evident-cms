package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
)

// copyOutCommand writes the Auditor's whole copy of the ledger, signed, to a new file. After the main server was
// restored from a backup, cms-server put-back adds from it the records that the backup did not have (NFR-AVL-01,
// ADR-043). It reads the Auditor's database only, and opens no connection to the main server.
func copyOutCommand(ctx context.Context, flags *flag.FlagSet, args []string) (err error) {
	path := flags.String("config", "", "configuration file (JSON)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || flags.NArg() != 1 {
		return errors.New("copy-out: give -config and one new file")
	}
	file := flags.Arg(0)
	c, err := readConfig(*path)
	if err != nil {
		return err
	}
	key, err := auditor.LoadKey(c.SigningKey)
	if err != nil {
		return err
	}
	roots, err := settings.ReadRoots(c.Roots)
	if err != nil {
		return fmt.Errorf("root certificates: %w", err)
	}
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()

	aud := auditor.New(conn, key, time.Now, roots)
	if err := oldKeys(c, aud); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	// A file that was not finished is removed: nothing may be taken for the copy that is not the whole copy.
	defer func() {
		if err != nil {
			err = errors.Join(err, os.Remove(file))
		}
	}()
	w := bufio.NewWriter(f)
	s, err := aud.CopyOut(ctx, w)
	if err == nil {
		err = w.Flush()
	}
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(file))
	if err != nil {
		return err
	}
	if err := errors.Join(dir.Sync(), dir.Close()); err != nil {
		return err
	}
	fmt.Printf("the copy of the ledger is written to %s: blocks 1 to %d\n  root: %s\n", file, s.Blocks, s.Root)
	return nil
}
