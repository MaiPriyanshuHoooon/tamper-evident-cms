package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

var india = time.FixedZone("IST", 5*3600+30*60)

// checkpointCommand writes the newest checkpoint to a new file for the removable media, or with -compare checks
// such a file against this server's records (FR-AUD-13).
func checkpointCommand(ctx context.Context, flags *flag.FlagSet, args []string) (err error) {
	path := flags.String("config", "", "configuration file (JSON)")
	compare := flags.Bool("compare", false, "check the file against the records here, and write nothing")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *path == "" || flags.NArg() != 1 {
		return errors.New("checkpoint: give -config and one file")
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
	conn, err := sql.Open("pgx", c.Database)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	aud := auditor.New(conn, key, time.Now, nil)
	if err := oldKeys(c, aud); err != nil {
		return err
	}

	var cp auditor.Checkpoint
	if *compare {
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if cp, err = aud.CompareCheckpoint(ctx, raw); err != nil {
			return err
		}
		fmt.Println("the records here agree with the checkpoint:")
	} else {
		var raw []byte
		if raw, cp, err = aud.ExportCheckpoint(ctx); err != nil {
			return err
		}
		if err := writeNew(file, raw); err != nil {
			return err
		}
		fmt.Println("the newest checkpoint is written to", file)
	}
	fmt.Printf("  number of records: %d\n  root: %s\n  signed at: %s\n", cp.Size, hex.EncodeToString(cp.Root[:]),
		cp.Time.In(india).Format("2 Jan 2006 15:04:05 MST"))
	return nil
}

// writeNew writes data to a file that is not there yet, and has it on the disk before it returns.
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
