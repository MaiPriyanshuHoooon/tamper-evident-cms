package dblog_test

// Somebody who has the password of cms_backup can name any program as his own. So for this account a command
// that reads the system's tables is an alert, except in the forms that pg_dump and the file copy send
// (M7 security audit, B4; FR-ALR-02).

import "testing"

func TestLiveAlert_ReadingByHandWithTheBackupAccount_FR_ALR_02(t *testing.T) {
	t.Parallel()
	for name, command := range map[string]string{
		"a table":                 `SELECT * FROM public.cases`,
		"without the schema":      `SELECT * FROM cases`,
		"a quoted name":           `SELECT offence FROM public."cases"`,
		"columns by COPY":         `COPY (SELECT offence FROM public.cases) TO STDOUT`,
		"through a cursor":        `BEGIN; DECLARE c CURSOR FOR SELECT * FROM public.users; FETCH ALL FROM c; COMMIT`,
		"through a function":      `SELECT query_to_xml('select * from public.cases', true, false, '')`,
		"a table as XML":          `SELECT table_to_xml('public.users', true, false, '')`,
		"a prepared statement":    `PREPARE p AS SELECT count(*) FROM public.items`,
		"beside a pg_dump form":   `LOCK TABLE public.cases IN ACCESS SHARE MODE; SELECT * FROM public.cases`,
		"a second SELECT by COPY": `COPY public.cases TO STDOUT; SELECT * FROM public.files`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCluster(t)
			s := newSite(t, c.logs)
			c.run(t, byHand(program(c.socket("cms_backup", "cms"), "pg_dump")), command)
			c.stop(t)
			s.forward()
			s.oneAlert("cms_backup", "[local]")
		})
	}
}

// What the file copy sends under the same account stays quiet.
func TestLiveAlert_TheFileCopyIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	c.run(t, byHand(c.socket("cms_backup", "cms")), `SELECT current_user, session_user`,
		`SELECT sha256, size FROM files ORDER BY stored_at, sha256`)
	c.stop(t)
	s.forward()
	s.quiet()
}

// The nightly copy also reads which files an erasure removed (FR-RET-02), and that alone: more columns, or another
// table, is reading by hand.
func TestLiveAlert_TheListOfErasedFilesIsReadByTheFileCopy_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	c.run(t, byHand(c.socket("cms_backup", "cms")), `SELECT sha256 FROM erased_files`)
	c.stop(t)
	s.forward()
	s.quiet()
}
