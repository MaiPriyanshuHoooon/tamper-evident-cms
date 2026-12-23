package auditor_test

// The nightly file check (FR-AUD-07, NFR-AVL-02): what a run costs in the Auditor's database.

import (
	"testing"
	"time"
)

func TestCheckFiles_KeepingAResultDoesNotReadEveryEarlierResult_FR_AUD_07(t *testing.T) {
	t.Parallel()
	s := newFileSite(t)
	s.caseAOnly(t)
	const earlier = 20000
	if _, err := s.admin.Exec(`INSERT INTO file_checks (time, sha256, alg, result)
		SELECT now() - interval '1 day', sha256(convert_to(i::text, 'UTF8')), 'SHA-256', 'ok' FROM generate_series(1, $1) i`,
		earlier); err != nil {
		t.Fatal(err)
	}
	if _, err := s.admin.Exec(`ANALYZE file_checks`); err != nil {
		t.Fatal(err)
	}
	// Rows of the table that any statement has read. A connection hands its counts over when it ends.
	read := func() (n int64) {
		t.Helper()
		if err := s.admin.QueryRow(`SELECT seq_tup_read + coalesce(idx_tup_fetch, 0) FROM pg_stat_user_tables
			WHERE relname = 'file_checks'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s.svc.SetMaxIdleConns(0)
	time.Sleep(time.Second)
	before := read()
	if got := s.run(t); len(got) != 3 {
		t.Fatalf("%d files read, want 3", len(got))
	}
	// The run reads all earlier results once, to choose its files. Keeping one result of its own must not.
	total := read()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); total = read() {
		time.Sleep(100 * time.Millisecond)
	}
	if got := total - before; got < earlier || got >= 2*earlier {
		t.Errorf("a run over 3 files read %d rows of %d earlier results", got, earlier)
	}
}
