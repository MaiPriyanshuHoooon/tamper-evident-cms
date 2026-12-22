package db_test

// What the nightly backup account may do for pg_dump (installation guide §13,
// migration 0022): it reads every numbering and no open sign-in. A refused
// command of this account is a live alert (FR-ALR-02).

import "testing"

func TestBackupAccount_ReadsEveryNumberingAndNoSessions_FR_ALR_02(t *testing.T) {
	t.Parallel()
	_, conn := migrated(t)
	number := func(query string) (n int) {
		t.Helper()
		if err := conn.QueryRow(query).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	const sequences = `SELECT count(*) FROM pg_class WHERE relkind = 'S' AND relnamespace = 'public'::regnamespace`
	if number(sequences) == 0 {
		t.Fatal("no sequence: the test checks nothing")
	}
	if n := number(sequences + ` AND CASE WHEN relkind = 'S' THEN NOT has_sequence_privilege('cms_backup', oid, 'SELECT') END`); n != 0 {
		t.Errorf("cms_backup cannot read %d sequences", n)
	}
	// Reading only: it must not move a numbering.
	if n := number(sequences + ` AND CASE WHEN relkind = 'S' THEN has_sequence_privilege('cms_backup', oid, 'USAGE, UPDATE') END`); n != 0 {
		t.Errorf("cms_backup can move %d sequences", n)
	}
	if n := number(`SELECT count(*) WHERE has_table_privilege('cms_backup', 'public.sessions', 'SELECT, INSERT, UPDATE, DELETE, TRUNCATE')
		OR has_any_column_privilege('cms_backup', 'public.sessions', 'SELECT')`); n != 0 {
		t.Error("cms_backup has a right on sessions")
	}
}
