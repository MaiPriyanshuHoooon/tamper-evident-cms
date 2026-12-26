package backup_test

// Finding M4 of the security audit of M9: cms-server tells the Auditor's audit log which backup was made.

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditlog"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
)

type queued []auditlog.Event

func (q *queued) ExecContext(_ context.Context, _ string, args ...any) (sql.Result, error) {
	e, err := auditlog.Parse(args[0].([]byte))
	*q = append(*q, e)
	return nil, err
}

func TestTell_EachBackupOnceWithItsSHA256_NFR_AVL_01(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	var q queued
	tell := func(told string) string {
		t.Helper()
		got, err := backup.Tell(ctx, &q, dir, told)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if tell("") != "" || len(q) != 0 {
		t.Fatalf("without a record: %+v", q)
	}
	at := time.Date(2026, 12, 26, 2, 30, 0, 0, time.UTC)
	write := func(r backup.Record) {
		t.Helper()
		if err := backup.WriteRecord(dir, "backup", r); err != nil {
			t.Fatal(err)
		}
	}
	write(backup.Record{Ended: at}) // a run that failed made no file
	if tell("") != "" || len(q) != 0 {
		t.Fatalf("a failed run: %+v", q)
	}
	sum := strings.Repeat("ab", 32)
	write(backup.Record{Ended: at, OK: true, File: "cms-20261226T023000Z.dump.enc", Size: 123456789012, SHA256: sum})
	told := tell("")
	if told != sum || len(q) != 1 {
		t.Fatalf("told %q, events %+v", told, q)
	}
	want := auditlog.Event{Time: at, Action: "backup.made",
		Target: "cms-20261226T023000Z.dump.enc 123456789012 bytes", Result: "SHA-256 " + sum}
	if q[0] != want {
		t.Errorf("event %+v, want %+v", q[0], want)
	}
	if tell(told) != sum || len(q) != 1 {
		t.Errorf("told again: %+v", q)
	}
}
