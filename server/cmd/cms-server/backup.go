package main

// The encrypted backup of the database (FR-ADM-03, SDS §2.7, ADR-024) and its opening. The work is in package
// backup, which cms-auditor uses too.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
)

// backupAccount is the database account of the backup and of the copy of the evidence files.
const backupAccount = "cms_backup"

// makeBackup writes one new backup. The table sessions is left out: cms_backup may not read it.
func makeBackup(ctx context.Context, configPath string, record *backup.Record) error {
	job := backup.Job{Account: backupAccount, Prefix: "cms-", LeaveOut: "--exclude-table=public.sessions"}
	path, sum, err := job.Make(ctx, configPath)
	if err != nil {
		return err
	}
	fmt.Println("cms-server: backup made:", path, "SHA-256", sum)
	made, err := os.Stat(path)
	if err != nil {
		return err
	}
	record.File, record.Size, record.SHA256 = made.Name(), made.Size(), sum
	job.Tidy(os.Stdout, os.Stderr, "cms-server", path)
	return nil
}

// openBackup writes the dump that a backup holds. It needs no database and no configuration.
func openBackup(keyPath, in, out string) (err error) {
	private, err := backup.ReadPrivateKey(keyPath)
	if err != nil {
		return fmt.Errorf("the private key: %w", err)
	}
	if _, err := os.Lstat(out); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s exists already, or cannot be looked at: give a new file name", out)
	}
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	err = backup.WriteNewFile(out, ".backup-open-*", func(w io.Writer) error {
		return backup.Open(w, f, private, filepath.Base(in))
	})
	if err != nil {
		return fmt.Errorf("the backup was not opened: %w", err)
	}
	return nil
}
