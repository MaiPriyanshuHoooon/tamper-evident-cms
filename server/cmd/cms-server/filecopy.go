package main

// The nightly copy of the evidence files to the second write-once store, and putting a lost file back
// (NFR-AVL-02).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	settings "github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/config"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
)

// copyConfig is the configuration file of the copy. Both folders are required, and the nightly copy needs the
// database too.
type copyConfig struct {
	Database      string `json:"database"`       // signs in as cms_backup
	Storage       string `json:"storage"`        // folder of the evidence files
	SecondStorage string `json:"second_storage"` // folder of the second write-once store
}

func readCopyConfig(path string) (c copyConfig, err error) {
	if err := settings.Read(path, &c); err != nil {
		return c, err
	}
	if c.Storage == "" || c.SecondStorage == "" {
		return c, fmt.Errorf("configuration %s: storage and second_storage are both required", path)
	}
	return c, nil
}

// copyFiles is one night's copy. It ends with an error unless every recorded file is in both stores.
func copyFiles(ctx context.Context, configPath string) (err error) {
	c, err := readCopyConfig(configPath)
	if err != nil {
		return err
	}
	if c.Database == "" {
		return fmt.Errorf("configuration %s: database is required for the copy", configPath)
	}
	conn, hide, err := backup.SignIn(ctx, c.Database, backupAccount)
	if err != nil {
		return err
	}
	defer func() { err = hide(errors.Join(err, conn.Close())) }()
	store := &storage.Store{Dir: c.Storage, DB: conn}
	release, err := lockStore(c.Storage, false)
	if err != nil {
		return fmt.Errorf("filecopy did not finish: %w", err)
	}
	defer release()
	done, err := store.CopyTo(ctx, c.SecondStorage, func(sha string, err error) {
		fmt.Fprintf(os.Stderr, "cms-server: filecopy: file %s: %v\n", sha, err)
	})
	if err != nil {
		return fmt.Errorf("filecopy did not finish: %w", err)
	}
	fmt.Printf("cms-server: filecopy: %d files recorded, %d copied now, %d left out because they were erased\n",
		done.Files, done.New, done.Erased)
	if done.Faults > 0 {
		return fmt.Errorf("filecopy: %d files are not in both stores as recorded; they are named above", done.Faults)
	}
	return nil
}

// restoreFile puts one missing file back from the second store. It needs no database.
func restoreFile(ctx context.Context, configPath, fingerprint string) error {
	c, err := readCopyConfig(configPath)
	if err != nil {
		return err
	}
	raw, err := hex.DecodeString(fingerprint)
	if err != nil || len(raw) != sha256.Size || fingerprint != strings.ToLower(fingerprint) {
		return errors.New("filerestore: -sha256 must be 64 hexadecimal characters in small letters")
	}
	if err := storage.Restore(ctx, c.SecondStorage, c.Storage, [sha256.Size]byte(raw)); err != nil {
		return fmt.Errorf("filerestore: file %s was not restored: %w", fingerprint, err)
	}
	fmt.Println("cms-server: filerestore: the file is back in the storage:", fingerprint)
	return nil
}
