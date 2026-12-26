package backup

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
)

// Tell queues one audit event for the backup that the record in dir names, with its SHA-256, so that the Auditor
// server holds it where this server cannot change it. told is the SHA-256 of the backup told last; it returns the
// one to give the next time.
//
// limit: told is kept in memory, so a restart tells the newest backup again, and of two backups made while
// cms-server was stopped only the newer one is told. The job prints each of them into its own log.
func Tell(ctx context.Context, x auditlog.Execer, dir, told string) (string, error) {
	r, err := ReadRecord(dir, "backup")
	switch {
	case errors.Is(err, os.ErrNotExist):
		return told, nil
	case err != nil:
		return told, err
	case r.SHA256 == "" || r.SHA256 == told:
		return told, nil
	}
	err = auditlog.Queue(ctx, x, auditlog.Event{Time: r.Ended, Action: "backup.made",
		Target: fmt.Sprintf("%s %d bytes", r.File, r.Size), Result: "SHA-256 " + r.SHA256})
	if err != nil {
		return told, err
	}
	return r.SHA256, nil
}
