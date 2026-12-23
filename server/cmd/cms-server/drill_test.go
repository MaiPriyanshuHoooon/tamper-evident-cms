package main_test

// The restore drill of the main server's backup (NFR-AVL-01, FR-ADM-06; M9 F9.2).
//
// THE INTERFACE THESE TESTS ASSUME
//
//	cms-server restore-drill -config <file> -key <private PEM> -in <backup> -report <new file>
//	    <file> is JSON, owner only:
//	      "database"     URL of an EMPTY database, signed in as an account that may restore into it
//	      "auditor_key"  PEM, the Auditor's public signing key
//	    and, to compare with the running Auditor, the same four entries as cms-server.json:
//	      "auditor_url", "auditor_fingerprint", "tls_cert", "tls_key"
//	    It opens the backup, restores it with pg_restore (found on PATH) into the empty database, checks the
//	    restored copy and writes the report. The checks:
//	      - the ledger's own check (ledger.CheckStored: every block against its code, and the chain);
//	      - every stored receipt against its block and the Auditor's key (a block without a receipt is no fault);
//	      - when the Auditor answers: for each case, its signed count (GET /cases/{ref}). The restored copy may
//	        hold fewer blocks than the Auditor (the backup is older). With the same number, the code of the newest
//	        must be the same.
//	    When the Auditor cannot be reached the drill goes on, and the report says that it was not compared.
//	    It never connects to the running database and changes nothing on the Auditor (no hold).
//	    A database that holds any table is refused and left as it was (so the running one is). A backup that
//	    does not open leaves the database empty. The plain dump does not stay on a disk. The database password
//	    is not on a command line. The restored database is left for the person to remove. Exit code 0 only when
//	    the result is PASSED, else 1.
//
//	The report is a text file, never replaced, with these lines:
//	    Result: PASSED                      or  Result: FAILED
//	    Backup: <name of the backup file>
//	    SHA-256 of the backup: <64 hex>
//	    Started: <YYYY-MM-DD HH:MM:SS> IST
//	    Time taken: <whole number> seconds
//	    Last record: <number of the newest block restored>
//	    Auditor: compared ...               or  Auditor: not compared ...
//	    and, when it failed, the reason, which names the block ("block 3") or the case at fault.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/users"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

type drillSite struct {
	*backupSite
	blocks       int // blocks in the main database, and so in the backup
	auditorAdmin *sql.DB
	config       map[string]any // of the drill
	restored     *sql.DB
	backup       string
	report       string
}

// newDrillSite is a main database with cases and blocks, a running Auditor that holds the same blocks and one
// case more (saved after the backup), the receipts for every block but noReceipt, and an empty database for the
// drill. noReceipt -1 is the newest block.
func newDrillSite(t *testing.T, noReceipt int) *drillSite {
	t.Helper()
	ctx := context.Background()
	s := newSite(t)
	pki := audittest.NewPKI(t)
	c := audittest.NewChainWith(t, pki)
	c.Case("12/2026", audittest.Released)
	c.Case("9/2026", audittest.Registered)
	inMain := len(c.Blocks)
	c.Case("3/2026", audittest.Registered)

	audittest.StoreList(t, s.super, pki.CRL)
	for _, sha := range []string{audittest.PhotoABC, audittest.PhotoABCDBC, audittest.FileSHA,
		audittest.RepSHA1, audittest.LogSHA1, audittest.RepSHA2, audittest.LogSHA2} {
		if _, err := s.super.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES (decode($1, 'hex'), 'SHA-256', 1, 'application/pdf', $1, $2)`, sha, audittest.Time); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := s.super.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, block := range c.Blocks[:inMain] {
		var ref, seq any
		if block.CaseRef != "" {
			ref, seq = block.CaseRef, block.CaseSeq
		}
		if _, err := tx.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, block.N, ref, seq, block.ActionID, block.Alg, block.Code[:], block.Envelope); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if last := c.Blocks[inMain-1]; last.CaseRef != "9/2026" {
		t.Fatalf("fixture: the newest block is of case %q", last.CaseRef)
	}
	lists := &auth.RevocationLists{DB: s.super}
	if err := workflow.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatal(err)
	}
	if err := users.Rebuild(ctx, s.super, pki.Pool, lists); err != nil {
		t.Fatal(err)
	}

	url, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, pki.CRL)
	key := audittest.Key(t)
	clock := &audittest.Clock{T: audittest.Time}
	aud := auditor.New(dbtest.As(t, url, "cms_auditor"), key, clock.Now, pki.Pool)
	if noReceipt < 0 {
		noReceipt = inMain
	}
	for i, block := range c.Blocks {
		e, err := ledger.ParseEnvelope(block.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		clock.T = e.SavedAt
		r, err := aud.Receive(ctx, block.Envelope, clock.T)
		if err != nil {
			t.Fatal(err)
		}
		if i < inMain && i+1 != noReceipt {
			if _, err := s.super.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
				r.N, r.Alg, r.Code[:], r.Time, r.Sig, r.Late); err != nil {
				t.Fatal(err)
			}
		}
	}

	d := &drillSite{backupSite: configureBackup(t, s), blocks: inMain, auditorAdmin: admin,
		report: filepath.Join(t.TempDir(), "drill.txt")}
	server := audittest.NewCert(t, "auditor")
	mainCert := readCert(t, s.config["tls_cert"].(string))
	ts := audittest.ServeTLS(t, aud.Handler(), auditor.ServerTLS(server.TLS, sha256.Sum256(mainCert)))
	var target string
	target, d.restored = emptyDatabase(t)
	d.config = map[string]any{
		"database":            appURL(t, target, "postgres"),
		"auditor_key":         s.file(t, "drill-auditor.pub", publicPEM(t, key.Public()), 0o644),
		"auditor_url":         ts.URL,
		"auditor_fingerprint": hex.EncodeToString(server.FP[:]),
		"tls_cert":            s.config["tls_cert"],
		"tls_key":             s.config["tls_key"],
	}
	return d
}

// newTarget gives the drill another empty database.
func (d *drillSite) newTarget(t *testing.T) {
	t.Helper()
	var target string
	target, d.restored = emptyDatabase(t)
	d.config["database"] = appURL(t, target, "postgres")
}

func (d *drillSite) drill(t *testing.T, env []string) (int, string) {
	t.Helper()
	config := filepath.Join(t.TempDir(), "drill.json")
	writeJSON(t, config, d.config)
	code, out := runEnv(t, env, "", "restore-drill", "-config", config, "-key", d.key, "-in", d.backup, "-report", d.report)
	if strings.Contains(out, "usage:") {
		t.Fatalf("restore-drill is not a command of cms-server:\n%s", out)
	}
	return code, out
}

func wantLines(t *testing.T, report string, patterns ...string) {
	t.Helper()
	for _, p := range patterns {
		if !regexp.MustCompile(`(?m)` + p).MatchString(report) {
			t.Errorf("the report has no line %q:\n%s", p, report)
		}
	}
}

func (d *drillSite) passes(t *testing.T, env []string) string {
	t.Helper()
	code, out := d.drill(t, env)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	report := string(read(t, d.report))
	wantLines(t, report, `^Result: PASSED$`, fmt.Sprintf(`^Last record: %d$`, d.blocks))
	return report
}

func (d *drillSite) fails(t *testing.T, env []string, names string) string {
	t.Helper()
	code, out := d.drill(t, env)
	if code != 1 {
		t.Fatalf("exit code %d, want 1:\n%s", code, out)
	}
	report := string(read(t, d.report))
	wantLines(t, report, `^Result: FAILED$`)
	if !regexp.MustCompile(names).MatchString(report) {
		t.Errorf("the report does not name %q:\n%s", names, report)
	}
	return report
}

func tableNames(t *testing.T, conn *sql.DB) int {
	t.Helper()
	var n int
	if err := conn.QueryRow(`SELECT count(*) FROM pg_tables WHERE schemaname NOT IN ('pg_catalog', 'information_schema')`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRestoreDrill_RestoresChecksAndComparesWithTheAuditor_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	running, onAuditor := contents(t, d.super), contents(t, d.auditorAdmin)
	tmp := t.TempDir()
	report := d.passes(t, []string{"TMPDIR=" + tmp})
	sum := sha256.Sum256(read(t, d.backup))
	wantLines(t, report,
		`^Backup: `+regexp.QuoteMeta(filepath.Base(d.backup))+`$`,
		`^SHA-256 of the backup: `+hex.EncodeToString(sum[:])+`$`,
		`^Started: \d{4}-\d\d-\d\d \d\d:\d\d:\d\d IST$`,
		`^Time taken: \d+ seconds$`,
		`^Auditor: compared\b`)
	if strings.Contains(report, dbPassword) {
		t.Error("the report holds the database password")
	}

	restored := contents(t, d.restored)
	for k, v := range running {
		if restored[k] != v {
			t.Errorf("%s: restored %q, want %q", k, restored[k], v)
		}
	}
	if err := db.Current(context.Background(), d.restored, db.Migrations); err != nil {
		t.Errorf("the restored migrations: %v", err)
	}
	for what, c := range map[string]struct {
		want map[string]string
		conn *sql.DB
	}{"the running database": {running, d.super}, "the Auditor's database": {onAuditor, d.auditorAdmin}} {
		got := contents(t, c.conn)
		for k, v := range c.want {
			if got[k] != v {
				t.Errorf("%s was touched: %s", what, k)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s was touched: %d tables and numberings, was %d", what, len(got), len(c.want))
		}
	}
	if left := names(t, tmp); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
	if left := names(t, filepath.Dir(d.report)); !slices.Equal(left, []string{"drill.txt"}) {
		t.Errorf("beside the report: %v", left)
	}

	// A report is never written over.
	d.newTarget(t)
	if code, out := d.drill(t, nil); code == 0 || string(read(t, d.report)) != report {
		t.Errorf("the report existed: exit code %d\n%s", code, out)
	}
}

// A block that waits for its receipt is normal.
func TestRestoreDrill_ABlockWithoutAReceiptIsNoFault_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 2)
	d.backup = d.take(t)
	d.passes(t, nil)
}

func TestRestoreDrill_SaysWhenTheAuditorWasNotCompared_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	d.config["auditor_url"] = "https://127.0.0.1:1"
	wantLines(t, d.passes(t, nil), `^Auditor: not compared\b`)

	// With only the public key, no address at all.
	for _, k := range []string{"auditor_url", "auditor_fingerprint", "tls_cert", "tls_key"} {
		delete(d.config, k)
	}
	d.newTarget(t)
	d.report = filepath.Join(t.TempDir(), "drill.txt")
	wantLines(t, d.passes(t, nil), `^Auditor: not compared\b`)
}

// spoilNewest rewrites the newest block of the main database, code and all: the chain still holds.
func spoilNewest(t *testing.T, d *drillSite) {
	t.Helper()
	var raw []byte
	if err := d.super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, d.blocks).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	e, err := ledger.ParseEnvelope(raw)
	if err != nil {
		t.Fatal(err)
	}
	e.SavedAt = e.SavedAt.Add(1e9)
	if raw, err = e.Bytes(); err != nil {
		t.Fatal(err)
	}
	code := ledger.Code(raw)
	spoil(t, d, `UPDATE ledger_blocks SET envelope = $1, code = $2 WHERE n = $3`, raw, code[:], d.blocks)
}

func spoil(t *testing.T, d *drillSite, query string, args ...any) {
	t.Helper()
	if _, err := d.super.Exec(`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.super.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreDrill_FailsWhenTheRestoredLedgerIsWrong_NFR_AVL_01(t *testing.T) {
	t.Run("a changed block", func(t *testing.T) {
		d := newDrillSite(t, 0)
		spoil(t, d, `UPDATE ledger_blocks SET envelope = set_byte(envelope, 20, get_byte(envelope, 20) # 1) WHERE n = 3`)
		d.backup = d.take(t)
		d.fails(t, nil, `block 3\b`)
	})
	t.Run("a block that is not the one receipted", func(t *testing.T) {
		d := newDrillSite(t, 0)
		spoilNewest(t, d)
		d.backup = d.take(t)
		delete(d.config, "auditor_url") // found without the Auditor
		delete(d.config, "auditor_fingerprint")
		delete(d.config, "tls_cert")
		delete(d.config, "tls_key")
		d.fails(t, nil, fmt.Sprintf(`block %d\b`, d.blocks))
	})
	t.Run("a ledger that differs from the Auditor's", func(t *testing.T) {
		d := newDrillSite(t, -1) // no receipt of the newest block gives it away
		spoilNewest(t, d)
		d.backup = d.take(t)
		d.fails(t, nil, `9/2026`)
	})
	t.Run("another Auditor key", func(t *testing.T) {
		d := newDrillSite(t, 0)
		d.backup = d.take(t)
		d.config["auditor_key"] = d.file(t, "other.pub", publicPEM(t, &newKey(t).PublicKey), 0o644)
		d.fails(t, nil, `block 1\b`)
	})
	t.Run("pg_restore fails", func(t *testing.T) {
		d := newDrillSite(t, 0)
		d.backup = d.take(t)
		d.fails(t, fakeProgramOnPath(t, "pg_restore", `cat >/dev/null 2>&1
echo "pg_restore: error: the server closed the connection" >&2
exit 1`), `pg_restore`)
	})
}

func fakeProgramOnPath(t *testing.T, name, script string) []string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + d + string(os.PathListSeparator) + os.Getenv("PATH")}
}

func TestRestoreDrill_NoPasswordOnACommandLine_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	note := filepath.Join(t.TempDir(), "args")
	env := fakeProgramOnPath(t, "pg_restore", `echo "$@" >> '`+note+`'
cat >/dev/null 2>&1
exit 1`)
	_, out := d.drill(t, env)
	if got := string(read(t, note)) + out; strings.Contains(got, dbPassword) {
		t.Errorf("the password is on a command line or in the output:\n%s", got)
	}
}

func TestRestoreDrill_RefusesABadBackup_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	good := d.take(t)
	raw := read(t, good)
	refused := func(what string) {
		t.Helper()
		d.report = filepath.Join(t.TempDir(), "drill.txt")
		if code, out := d.drill(t, nil); code != 1 {
			t.Errorf("%s: exit code %d, want 1:\n%s", what, code, out)
		}
		if b, err := os.ReadFile(d.report); err != nil || !strings.Contains(string(b), "Result: FAILED") {
			t.Errorf("%s: no report of the failed drill: %v\n%s", what, err, b)
		}
		if n := tableNames(t, d.restored); n != 0 {
			t.Errorf("%s: %d tables were restored from a refused backup", what, n)
		}
	}
	put := func(name string, content []byte) {
		t.Helper()
		d.backup = filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(d.backup, content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	name := filepath.Base(good)
	changed := slices.Clone(raw)
	changed[len(changed)-1] ^= 1 // the last record: everything before it is genuine
	put(name, changed)
	refused("changed")
	put(name, raw[:len(raw)-1])
	refused("cut")
	put("cms-20200101T000000Z.dump.enc", raw)
	refused("renamed")
	d.backup = good
	d.key, _ = backupKeys(t)
	refused("another private key")
}

func TestRestoreDrill_RefusesADatabaseInUse_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	refused := func(what string, conn *sql.DB) {
		t.Helper()
		before := contents(t, conn)
		d.report = filepath.Join(t.TempDir(), "drill.txt")
		if code, out := d.drill(t, nil); code != 1 {
			t.Errorf("%s: exit code %d, want 1:\n%s", what, code, out)
		}
		if b, err := os.ReadFile(d.report); err == nil && strings.Contains(string(b), "PASSED") {
			t.Errorf("%s: the report says passed:\n%s", what, b)
		}
		after := contents(t, conn)
		if len(after) != len(before) {
			t.Errorf("%s: it was changed", what)
		}
		for k, v := range before {
			if after[k] != v {
				t.Errorf("%s: %s was changed", what, k)
			}
		}
	}
	target := d.config["database"]
	d.config["database"] = appURL(t, d.dbURL, "postgres")
	refused("the running database", d.super)

	d.config["database"] = target
	if _, err := d.restored.Exec(`CREATE TABLE kept (i int); INSERT INTO kept VALUES (7)`); err != nil {
		t.Fatal(err)
	}
	refused("a database that is not empty", d.restored)
}
