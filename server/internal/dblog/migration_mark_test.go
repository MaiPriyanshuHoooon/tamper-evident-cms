package dblog_test

// The mark of a migration's command (finding M1 of the audit of M9), on a real PostgreSQL log: what Migrate sends is
// in the log byte for byte.

import (
	"context"
	"io/fs"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

func TestLiveAlert_AMigrationIsKnownInTheRealLog_FR_AUD_10(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	c.run(t, c.socket("postgres", "postgres"), `CREATE DATABASE second`)
	admin := c.open(t, c.socket("postgres", "second"))
	ctx := context.Background()
	if err := db.Bootstrap(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, admin, db.Migrations); err != nil {
		t.Fatal(err)
	}
	admin.Close()
	c.stop(t)
	s.forward()
	files, err := fs.Glob(db.Migrations, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.admin.QueryRow(`SELECT count(*) FROM db_log WHERE migration`).Scan(&n); err != nil || n != len(files) {
		t.Fatalf("%d lines marked as a migration's (%v), want %d", n, err, len(files))
	}
}
