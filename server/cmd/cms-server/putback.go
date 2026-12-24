package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/storage"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// putBack adds to a restored database the records that the backup did not have, from the copy that the Auditor
// server wrote with cms-auditor copy-out (NFR-AVL-01, ADR-043). It is run by hand, with cms-server stopped. It
// uses the database account of cms-server and needs no other right.
func putBack(ctx context.Context, configPath, in string) error {
	s, err := load(ctx, configPath)
	if err != nil {
		return err
	}
	defer s.close()
	// A server that runs writes blocks of its own under the numbers of the ones that are missing.
	if err := notServing(ctx, s.Listen); err != nil {
		return fmt.Errorf("put-back: %w", err)
	}
	// Files are only added to the record with what the store holds of them, and a row cannot be corrected later: a
	// disk that is not mounted must not look like lost files.
	if _, err := os.Lstat(filepath.Join(s.Storage, storage.MarkName)); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("put-back: %s does not hold the mark of the store: is the disk mounted?", s.Storage)
	} else if err != nil {
		return fmt.Errorf("put-back: %w", err)
	}
	f, err := os.Open(in)
	if err != nil {
		return fmt.Errorf("put-back: %w", err)
	}
	defer f.Close()
	copied, err := ledger.ReadCopy(f, s.auditorKey)
	if err != nil {
		return fmt.Errorf("put-back: %s: %w", in, err)
	}
	// The lists of cancelled DSCs of the folder, as serve reads them when it starts.
	s.lists.Load(ctx, &auth.RevocationLists{DB: s.db}, time.Now())
	done, err := workflow.PutBack(ctx, s.db, copied, workflow.PutBackOptions{Roots: s.roots, AuditorKey: s.auditorKey,
		Files: &storage.Store{Dir: s.Storage, DB: s.db}, Second: s.SecondStorage, NeedSecond: true,
		Now: time.Now})
	if err != nil {
		return fmt.Errorf("put-back: %w", err)
	}
	report(copied, done)
	return nil
}

// notServing fails when something answers on the address that cms-server listens on.
func notServing(ctx context.Context, listen string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "localhost"
	}
	c, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err == nil {
		return errors.Join(fmt.Errorf("cms-server answers on %s: stop it first", listen), c.Close())
	}
	return nil
}

// report prints what was put back and what a person has to do about it.
func report(copied ledger.Copy, done workflow.PutBackReport) {
	say := func(format string, a ...any) { fmt.Printf("cms-server: put-back: "+format+"\n", a...) }
	if done.From == 0 {
		say("no block is missing: this database has all %d blocks of the Auditor's copy", len(copied.Blocks))
	} else {
		say("%d blocks put back, from block %d to block %d", done.To-done.From+1, done.From, done.To)
	}
	if done.Receipts > 0 {
		say("%d receipts put back", done.Receipts)
	}
	if done.ErasedFiles > 0 {
		say("%d files of erased cases are recorded as removed again", done.ErasedFiles)
	}
	list := func(heading string, lines []string) {
		if len(lines) > 0 {
			say("%s", heading)
			for _, line := range lines {
				say("  %s", line)
			}
		}
	}
	list("WARNING: a record names these files and the storage does not hold them. Put each one back with "+
		"cms-server filerestore from the second store:", done.MissingFiles)
	list("WARNING: the lock code of these items was stored after the backup and is lost. The officer who holds the "+
		"device has to give the code again:", done.LockCodes)
	list("WARNING: these officers set a password and an authenticator after the backup. This database has the older "+
		"ones, or none. Each must set them up again:", done.Accounts)
	if done.From != 0 {
		say("next: start cms-server, let the Auditor run a full check, and release the hold with its two signatures")
	}
}
