package main

// The removal of the files of erased cases (FR-RET-02, ADR-037). It is run by hand on the main server after an
// erasure order, and again until it ends with exit code 0.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func eraseFiles(ctx context.Context, configPath string) error {
	s, err := load(ctx, configPath)
	if err != nil {
		return err
	}
	defer s.close()
	if s.SecondStorage == "" {
		return errors.New(`configuration: erase removes the files of both stores: the entry "second_storage" is missing`)
	}
	// A disk that is not mounted looks like a store with nothing left to remove.
	for _, dir := range []string{s.Storage, s.SecondStorage} {
		if _, err := os.Lstat(filepath.Join(dir, storage.MarkName)); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("erase: %s does not hold the mark of the store (is the disk mounted? has filecopy run?)", dir)
		} else if err != nil {
			return fmt.Errorf("erase: %w", err)
		}
	}
	release, err := lockStore(s.Storage, true)
	if err != nil {
		return fmt.Errorf("erase: %w", err)
	}
	defer release()
	sender, err := feed.New(s.db, s.AuditorURL, feed.ClientTLS(s.cert, s.fingerprint), s.auditorKey, time.Now)
	if err != nil {
		return fmt.Errorf("configuration: auditor_url: %w", err)
	}
	guard := workflow.Guard{DB: s.db, Auditor: sender, Files: &storage.Store{Dir: s.Storage, DB: s.db}, Roots: s.roots,
		Lists: &auth.RevocationLists{DB: s.db}, Now: time.Now, Who: auditlog.Event{Role: "cms-server erase"}}
	done, err := guard.Erase(ctx, s.SecondStorage)
	for _, e := range done {
		if e.Refused {
			fmt.Printf("cms-server: erase: case %s: nothing was removed; the reason is named below\n", e.CaseRef)
			continue
		}
		fmt.Printf("cms-server: erase: case %s: %d files removed now, %d still to remove\n", e.CaseRef, e.Removed, e.Left)
		if e.Kept > 0 {
			fmt.Printf("cms-server: erase: case %s: %d files stay because another case names them\n", e.CaseRef, e.Kept)
		}
	}
	if err != nil {
		return fmt.Errorf("erase did not finish; correct what is named below and run it again: %w", err)
	}
	fmt.Println("cms-server: erase: nothing is left to remove")
	return nil
}
