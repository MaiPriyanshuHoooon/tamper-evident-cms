package dblog_test

// Lines that try to hide an alert or stop the reader, and what is kept of a
// command's text (FR-ALR-02, NFR-SEC-01).

import (
	"bytes"
	"context"
	"encoding/hex"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// A forged service line inside a command's text is part of that command.
func TestLiveAlert_ForgedLineInsideACommand_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	forged := record("cms_app", "[local]", "abc.1", 1, "SELECT 1")
	c.run(t, byHand(c.socket("postgres", "cms")),
		"SELECT '\n"+strings.ReplaceAll(forged, "'", "''")+"', 'odd \" , \r\n\t \\ ünï ☃' \n FROM cases")
	// The other way round: a service account quoting a line of postgres.
	c.run(t, c.socket("cms_app", "cms"), "SELECT '\n"+record("postgres", "[local]", "abc.2", 1, "DROP TABLE cases")+"'")
	c.stop(t)
	s.forward()
	a := s.oneAlert("postgres", "[local]")
	if !strings.Contains(commands(a.Lines), "FROM cases") {
		t.Errorf("the command after the forged line is missing: %q", commands(a.Lines))
	}
}

func TestLiveAlert_VeryLongCommand_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	s := newSite(t, c.logs)
	c.run(t, byHand(c.socket("postgres", "cms")), "SELECT length('"+strings.Repeat("x", 3<<20)+"') FROM cases")
	c.run(t, c.socket("mallory", "postgres"), `SELECT 1`)
	c.stop(t)
	s.forward()
	if got := s.commandAlerts(); len(got) != 2 {
		t.Fatalf("%d command alerts, want one for the long command and one for the next session", len(got))
	}
}

// A record far longer than any request limit must not stop the reader.
func TestLiveAlert_HugeRecordDoesNotStopTheReader_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	appendLog(t, dir, day1, record("postgres", "[local]", "a.1", 1, "SELECT '"+strings.Repeat("x", 40<<20)+"'"))
	appendLog(t, dir, day1, record("mallory", "[local]", "a.2", 1, "SELECT 2"))
	s.forward()
	if got := s.commandAlerts(); len(got) != 2 {
		t.Fatalf("%d command alerts, want 2", len(got))
	}
}

// Bytes that are no text, or no log record, never hide what follows.
func TestLiveAlert_UnreadableBytesDoNotStopTheReader_FR_ALR_02(t *testing.T) {
	t.Parallel()
	next := record("mallory", "[local]", "b.2", 1, "SELECT 2")
	for name, tc := range map[string]struct {
		bad      string
		kind     string // what the bad bytes themselves must raise, if anything
		commands int
	}{
		"not UTF-8 and NUL":        {record("postgres", "[local]", "b.1", 1, "SELECT \xff\xfe\x00 FROM cases"), "", 2},
		"a line that is no record": {"not a log record\n", auditor.AlertLog, 1},
		"too few columns":          {"a,b,c\n", auditor.AlertLog, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			s := newSite(t, dir)
			appendLog(t, dir, day1, tc.bad+next)
			s.forward()
			if got := s.commandAlerts(); len(got) != tc.commands {
				t.Fatalf("%d command alerts, want %d: %+v", len(got), tc.commands, got)
			}
			if tc.kind != "" && len(s.alerts(tc.kind)) == 0 {
				t.Fatalf("no %q alert for bytes that cannot be read", tc.kind)
			}
		})
	}
}

// A quote that never closes would swallow the lines after it.
func TestLiveAlert_OpenQuoteDoesNotHideLaterLines_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	whole := record("cms_app", "[local]", "c.1", 1, "SELECT 1")
	appendLog(t, dir, day1, whole[:strings.Index(whole, "statement:")+4]+"\n") // cut off, as by a full disk
	appendLog(t, dir, day1, record("postgres", "[local]", "c.2", 1, "DELETE FROM cases"))
	// The server writes on in a new file after a restart.
	appendLog(t, dir, day2, record("mallory", "[local]", "c.3", 1, "SELECT 2"))
	s.forward()
	var accounts []string
	for _, a := range s.commandAlerts() {
		accounts = append(accounts, a.Lines[0].Account)
	}
	if !strings.Contains(strings.Join(accounts, " "), "mallory") || len(s.alerts(auditor.AlertLog))+len(accounts) < 2 {
		t.Fatalf("command alerts for %v and %d log alerts: the cut record hid what followed", accounts, len(s.alerts(auditor.AlertLog)))
	}
}

// No password and no personal data is kept: not in the Auditor's database, not
// in what it prints. The command's words and table names are kept.
func TestLiveAlert_KeepsNoSecretsOrPersonalData_FR_ALR_02_NFR_SEC_01(t *testing.T) {
	var printed bytes.Buffer
	log.SetOutput(&printed)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	c := newCluster(t)
	s := newSite(t, c.logs)

	secrets := []string{
		"pw-plain-canary", "pw-double-canary", "name-canary", "dollar-canary", "escape-canary",
		"block-comment-canary", "line-comment-canary", "open-quote-canary", "cast-canary", "9876543210",
		"detail-canary", "unicode-canary",
	}
	c.session(t, byHand(c.socket("postgres", "cms")),
		`ALTER ROLE cms_app PASSWORD 'pw-plain-canary'`,
		`ALTER ROLE cms_app PASSWORD "pw-double-canary"`, // wrong quoting: the error message repeats it
		`UPDATE cases SET offence = 'Sri name-canary', io = $$dollar-canary$$ WHERE case_ref = 'x'`,
		`SELECT $tag$dollar-canary$tag$, E'it\'s escape-canary', U&'unicode-canary'`,
		`SELECT 1 /* block-comment-canary */ -- line-comment-canary`,
		`SELECT 9876543210`,
		`SELECT 'cast-canary'::int`, // the error message repeats the value
		`SELECT 'open-quote-canary`,
	)
	// PostgreSQL puts the value of a refused key in the detail column.
	app := c.open(t, c.socket("cms_app", "cms"))
	for range 2 {
		app.ExecContext(context.Background(), `INSERT INTO once_only VALUES ($1)`, "detail-canary")
	}
	app.Close()
	c.stop(t)
	if !strings.Contains(c.logText(t), "detail-canary") {
		t.Fatal("the log has no detail column to remove: the test proves nothing")
	}
	s.forward()

	if strings.Contains(s.received(), "detail-canary") {
		t.Error("the detail column was sent to the Auditor")
	}
	a := s.oneAlert("postgres", "[local]")
	kept := commands(a.Lines)
	for _, want := range []string{"ALTER ROLE cms_app PASSWORD", "UPDATE cases SET offence"} {
		if !strings.Contains(kept, want) {
			t.Errorf("the alert does not say %q: %q", want, kept)
		}
	}

	var stored strings.Builder
	var tables []string
	rows, err := s.admin.Query(`SELECT tablename FROM pg_tables WHERE schemaname = 'public'`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	rows.Close()
	for _, table := range tables {
		rows, err := s.admin.Query(`SELECT r::text FROM public.` + table + ` r`)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				t.Fatal(err)
			}
			stored.WriteString(v + "\n")
		}
		rows.Close()
	}
	for _, secret := range secrets {
		for where, text := range map[string]string{"alert": kept, "database": stored.String(), "program output": printed.String()} {
			if strings.Contains(text, secret) || strings.Contains(text, hex.EncodeToString([]byte(secret))) {
				t.Errorf("%q is in the %s", secret, where)
			}
		}
	}
}

// SDS §2.5: the list of log lines is add-only.
func TestLiveAlert_LogListIsAddOnly_FR_ALR_02(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := newSite(t, dir)
	appendLog(t, dir, day1, record("postgres", "[local]", "d.1", 1, "SELECT 1"))
	s.forward()
	var n int
	if err := s.admin.QueryRow(`SELECT count(*) FROM db_log`).Scan(&n); err != nil || n < 1 {
		t.Fatalf("db_log holds %d lines (%v), want the line", n, err)
	}
	for _, q := range []string{`DELETE FROM db_log`, `UPDATE db_log SET account = 'x'`, `TRUNCATE db_log CASCADE`} {
		if _, err := s.admin.Exec(q); err == nil {
			t.Errorf("%s succeeded: the table is add-only", q)
		}
	}
}

// SDS §12: only the main server's certificate may send log lines.
func TestLiveAlert_OnlyTheMainServerSendsTheLog_FR_ALR_02_NFR_SEC_02(t *testing.T) {
	t.Parallel()
	s := newSite(t, t.TempDir())
	line := record("postgres", "[local]", "e.1", 1, "SELECT 1")
	if status, err := s.post(audittest.NewCert(t, "stranger").TLS, line); err == nil && status < 400 {
		t.Fatalf("a stranger's certificate was answered %d", status)
	}
	if got := s.commandAlerts(); len(got) != 0 {
		t.Fatalf("a stranger's line was taken: %+v", got)
	}
	status, err := s.post(s.main.TLS, line)
	if err != nil || status >= 300 {
		t.Fatalf("POST /dblog = %d, %v", status, err)
	}
	s.oneAlert("postgres", "[local]") // stored before the answer
}
