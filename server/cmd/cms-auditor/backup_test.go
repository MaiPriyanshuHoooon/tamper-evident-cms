package main_test

// The encrypted backup of the Auditor server (FR-ADM-05, NFR-AVL-01; M7 F7.5, M9 F9.2) and the restore drill of
// that backup.
//
// THE INTERFACE THESE TESTS ASSUME
//
//	cms-auditor install -db <URL>
//	    Also makes the account cms_auditor_backup: LOGIN, may connect to the Auditor's database and only read
//	    every table and numbering in it. It is a member of no account and no account of the main server. No
//	    password is set (psql's \password). Its name differs from cms_backup of the main server on purpose.
//	cms-auditor backup -config <file>
//	    <file> is JSON, owner only: {"database": URL of cms_auditor_backup, "public_key": PEM (X25519), "dir": folder}.
//	    The same rules and file format as `cms-server backup` (SDS §2.9, package internal/backup): pg_dump custom
//	    format of the Auditor's database, streamed, password not on a command line, a new file
//	    <dir>/cms-auditor-<YYYYMMDDTHHMMSSZ>.dump.enc, mode 0600, named only when complete; nothing is replaced
//	    or removed; a folder that is not there is not made. It signs in as cms_auditor_backup and as no other.
//	    The signing key, the TLS key and the configuration files are NOT in the backup.
//	    It is opened with `cms-server backup-open` (same format), on the computer that holds the private key.
//	cms-auditor restore-drill -config <file> -key <private PEM> -in <backup> -report <new file>
//	    <file> is JSON, owner only: {"database": URL of an EMPTY database (an account that may restore),
//	    "auditor_key": PEM, the Auditor's public signing key}.
//	    Opens the backup, restores it into the empty database with pg_restore, checks the copy (every block
//	    against its code and the chain, every receipt against its block and the Auditor's key) and writes the
//	    report, a text file that is never replaced. It places no hold, in neither database, and does not touch
//	    the running database. A database that holds any table is refused and left as it was. A backup that does
//	    not open leaves the database empty. The restored database is left for the person to remove.
//	    Exit code 0 only when the result is PASSED.
//
//	The report (the same for `cms-server restore-drill`) has these lines:
//	    Result: PASSED                      or  Result: FAILED
//	    Backup: <name of the backup file>
//	    SHA-256 of the backup: <64 hex>
//	    Started: <YYYY-MM-DD HH:MM:SS> IST
//	    Time taken: <whole number> seconds
//	    Last record: <number of the newest block restored>
//	    and, when it failed, the reason, which names the block at fault ("block 3").

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/backup"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const backupRole = "cms_auditor_backup"

var auditorBackupName = regexp.MustCompile(`^cms-auditor-\d{8}T\d{6}Z\.dump\.enc$`)

// ---- an Auditor's database with blocks and receipts

type copySite struct {
	url                   string
	admin                 *sql.DB
	blocks                int
	signingKey, publicKey string // PEM files
	dir, config           string
	key, pub              string // the backup key pair
}

func openssl(t *testing.T, args ...string) {
	t.Helper()
	if out, err := exec.Command("openssl", args...).CombinedOutput(); err != nil {
		t.Fatalf("openssl %v: %v\n%s", args, err, out)
	}
}

func backupKeys(t *testing.T) (key, pub string) {
	t.Helper()
	d := t.TempDir()
	key, pub = filepath.Join(d, "backup.key"), filepath.Join(d, "backup.pub")
	openssl(t, "genpkey", "-algorithm", "X25519", "-out", key)
	openssl(t, "pkey", "-in", key, "-pubout", "-out", pub)
	return key, pub
}

func urlAs(t *testing.T, raw, user string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(user, dbPassword)
	return u.String()
}

func writeJSON(t *testing.T, path string, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return write(t, path, b)
}

func publicPEMFile(t *testing.T, public any) string {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(public)
	if err != nil {
		t.Fatal(err)
	}
	return write(t, filepath.Join(t.TempDir(), "auditor-signing.pub"), asPEM("PUBLIC KEY", der))
}

func newCopySite(t *testing.T) *copySite {
	t.Helper()
	pki := audittest.NewPKI(t)
	chain := audittest.NewChainWith(t, pki)
	chain.Case("12/2026", audittest.Released)
	chain.Case("9/2026", audittest.Registered)

	dbURL, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, pki.CRL)
	signingKey, private := audittest.KeyFile(t)
	key, err := auditor.LoadKey(signingKey)
	if err != nil {
		t.Fatal(err)
	}
	clock := &audittest.Clock{T: audittest.Time}
	aud := auditor.New(dbtest.As(t, dbURL, "cms_auditor"), key, clock.Now, pki.Pool)
	for _, block := range chain.Blocks {
		e, err := ledger.ParseEnvelope(block.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		clock.T = e.SavedAt
		if _, err := aud.Receive(context.Background(), block.Envelope, clock.T); err != nil {
			t.Fatal(err)
		}
	}
	s := &copySite{url: dbURL, admin: admin, blocks: len(chain.Blocks), signingKey: signingKey,
		publicKey: publicPEMFile(t, &private.PublicKey), dir: t.TempDir(), config: filepath.Join(t.TempDir(), "backup.json")}
	s.key, s.pub = backupKeys(t)
	s.configure(t, nil)
	return s
}

func (s *copySite) configure(t *testing.T, change map[string]any) {
	t.Helper()
	c := map[string]any{"database": urlAs(t, s.url, backupRole), "public_key": s.pub, "dir": s.dir}
	for k, v := range change {
		c[k] = v
	}
	writeJSON(t, s.config, c)
}

// ---- running

func exe(t *testing.T, env []string, args ...string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("cms-auditor %v did not end:\n%s", args, out)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	if err != nil {
		t.Fatal(err)
	}
	return 0, string(out)
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// take makes one backup that must succeed and returns its path.
func (s *copySite) take(t *testing.T) string {
	t.Helper()
	before := names(t, s.dir)
	if code, out := exe(t, nil, "backup", "-config", s.config); code != 0 {
		t.Fatalf("backup: exit code %d:\n%s", code, out)
	}
	var added []string
	for _, n := range names(t, s.dir) {
		if !slices.Contains(before, n) {
			added = append(added, n)
		}
	}
	if len(added) != 1 || !auditorBackupName.MatchString(added[0]) {
		t.Fatalf("new files %v, want one cms-auditor-<UTC time>.dump.enc", added)
	}
	return filepath.Join(s.dir, added[0])
}

// openDump opens a backup with the private key, as `cms-server backup-open` does.
func openDump(t *testing.T, keyPath, path string) []byte {
	t.Helper()
	block, _ := pem.Decode(read(t, keyPath))
	if block == nil {
		t.Fatal("no PEM in the key file")
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out bytes.Buffer
	if err := backup.Open(&out, f, k.(*ecdh.PrivateKey), filepath.Base(path)); err != nil {
		t.Fatalf("the backup does not open: %v", err)
	}
	return out.Bytes()
}

// emptyDatabase makes a database with nothing in it, not prepared in any way.
func emptyDatabase(t *testing.T) (string, *sql.DB) {
	t.Helper()
	adm, err := sql.Open("pgx", dbtest.AdminURL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adm.Close() })
	var random [6]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "cms_aud_test_" + hex.EncodeToString(random[:])
	if _, err := adm.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := adm.Exec("DROP DATABASE " + name + " WITH (FORCE)"); err != nil {
			t.Errorf("drop %s: %v", name, err)
		}
	})
	u := dbtest.WithDatabase(t, dbtest.AdminURL(t), name)
	conn, err := sql.Open("pgx", u)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return u, conn
}

func list(t *testing.T, conn *sql.DB, query string) []string {
	t.Helper()
	rows, err := conn.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

const userSchemas = `NOT IN ('pg_catalog', 'information_schema') AND %s NOT LIKE 'pg\_%%'`

// contents is the digest of every table and numbering of the database.
func contents(t *testing.T, conn *sql.DB) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, table := range list(t, conn, `SELECT format('%I.%I', schemaname, tablename) FROM pg_tables
		WHERE schemaname `+fmt.Sprintf(userSchemas, "schemaname")) {
		got["table "+table] = list(t, conn, `SELECT count(*) || ' ' || md5(coalesce(string_agg(r::text, E'\n' ORDER BY r::text), '')) FROM `+table+` r`)[0]
	}
	for _, seq := range list(t, conn, `SELECT schemaname || '.' || sequencename || ' ' || coalesce(last_value::text, '-') FROM pg_sequences`) {
		got["numbering "+seq] = ""
	}
	return got
}

func same(t *testing.T, what string, want, got map[string]string) {
	t.Helper()
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s is %q, want %q", what, k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("%s: %d tables and numberings, want %d", what, len(got), len(want))
	}
}

// ---- the account

func TestInstall_TheBackupAccountCanOnlyRead_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	var login, super, createRole, createDB bool
	var member int
	err := s.admin.QueryRow(`SELECT rolcanlogin, rolsuper, rolcreaterole, rolcreatedb,
		(SELECT count(*) FROM pg_auth_members WHERE member = r.oid) FROM pg_roles r WHERE rolname = $1`, backupRole).
		Scan(&login, &super, &createRole, &createDB, &member)
	if err != nil {
		t.Fatalf("install made no account %s: %v", backupRole, err)
	}
	if !login || super || createRole || createDB || member != 0 {
		t.Errorf("login %v, superuser %v, createrole %v, createdb %v, member of %d accounts", login, super, createRole, createDB, member)
	}
	conn := dbtest.As(t, s.url, backupRole)
	tables := list(t, s.admin, `SELECT format('%I.%I', schemaname, tablename) FROM pg_tables WHERE schemaname `+fmt.Sprintf(userSchemas, "schemaname"))
	for _, table := range tables {
		if _, err := conn.Exec(`SELECT count(*) FROM ` + table); err != nil {
			t.Errorf("cannot read %s: %v", table, err)
		}
		var writes bool
		if err := s.admin.QueryRow(`SELECT has_table_privilege($1, $2, 'INSERT, UPDATE, DELETE, TRUNCATE, TRIGGER, REFERENCES')`,
			backupRole, table).Scan(&writes); err != nil || writes {
			t.Errorf("%s: may change it: %v %v", table, writes, err)
		}
	}
	for _, q := range []string{
		`CREATE TABLE public.x (i int)`, `CREATE TEMPORARY TABLE x (i int)`,
		`DELETE FROM public.blocks`, `UPDATE expected.built SET n = 0`,
	} {
		if _, err := conn.Exec(q); err == nil {
			t.Errorf("%s: allowed", q)
		}
	}
	// No way into the main server's database.
	mainURL, _ := dbtest.New(t)
	if err := dbtest.As(t, mainURL, backupRole).Ping(); err == nil {
		t.Errorf("%s can connect to the main server's database", backupRole)
	}
}

// ---- the backup

func TestBackup_IsEncryptedAndOpensWithTheOffServerKey_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	// An earlier backup and the rest of a stopped run stay where they are.
	old := []string{"cms-auditor-20200101T000000Z.dump.enc", ".backup-123"}
	for _, n := range old {
		write(t, filepath.Join(s.dir, n), []byte("old"))
	}
	path := s.take(t)
	for _, n := range old {
		if !slices.Contains(names(t, s.dir), n) || string(read(t, filepath.Join(s.dir, n))) != "old" {
			t.Errorf("%s was removed or changed", n)
		}
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("mode %v %v: only the service account may read a backup", fi.Mode(), err)
	}
	raw := read(t, path)
	for _, plain := range []string{"PGDMP", "CREATE TABLE", "receipts"} {
		if bytes.Contains(raw, []byte(plain)) {
			t.Errorf("the backup holds %q in the clear", plain)
		}
	}
	dump := openDump(t, s.key, path)
	if !bytes.HasPrefix(dump, []byte("PGDMP")) {
		t.Fatal("what is inside is not a custom-format dump of pg_dump")
	}
	toc := exec.Command("pg_restore", "-l")
	toc.Stdin = bytes.NewReader(dump)
	out, err := toc.CombinedOutput()
	if err != nil {
		t.Fatalf("pg_restore -l: %v\n%s", err, out)
	}
	for _, table := range []string{"public blocks", "public receipts", "public alerts", "public audit_log", "public holds"} {
		if !strings.Contains(string(out), "TABLE DATA "+table+" ") {
			t.Errorf("the dump holds no data of %s", table)
		}
	}
}

// After a real restore the existing command `restored` holds the whole ledger.
func TestBackup_RestoresTheAuditorAndRestoredHoldsTheWholeLedger_FR_AUD_13(t *testing.T) {
	s := newCopySite(t)
	want := contents(t, s.admin)
	dump := write(t, filepath.Join(t.TempDir(), "auditor.dump"), openDump(t, s.key, s.take(t)))
	target, restored := emptyDatabase(t)
	if out, err := exec.Command("pg_restore", "--exit-on-error", "-d", target, dump).CombinedOutput(); err != nil {
		t.Fatalf("pg_restore: %v\n%s", err, out)
	}
	same(t, "restored", want, contents(t, restored))
	if code, out := exe(t, nil, "install", "-db", target); code != 0 {
		t.Fatalf("install on the restored database: exit code %d:\n%s", code, out)
	}
	if err := db.Current(context.Background(), restored, auditor.Migrations); err != nil {
		t.Errorf("the restored migrations: %v", err)
	}
	in := newInstall(t)
	in.config["database"] = urlAs(t, target, "cms_auditor")
	if code, out := exe(t, nil, "restored", "-config", in.file(t)); code != 0 {
		t.Fatalf("restored: exit code %d:\n%s", code, out)
	}
	if got := list(t, restored, `SELECT case_ref FROM holds`); !slices.Equal(got, []string{""}) {
		t.Errorf("holds %q, want one on the whole ledger", got)
	}
}

func TestBackup_OnlyItsOwnAccountAndOnlyAPublicKey_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	refused := func(what string, change map[string]any) {
		t.Helper()
		s.configure(t, change)
		code, out := exe(t, nil, "backup", "-config", s.config)
		if code == 0 || strings.Contains(out, "usage:") {
			t.Errorf("%s: exit code %d, want a refusal:\n%s", what, code, out)
		}
		if strings.Contains(out, dbPassword) {
			t.Errorf("%s: the password is in the message", what)
		}
		if left := names(t, s.dir); len(left) != 0 {
			t.Errorf("%s: left %v", what, left)
		}
	}
	for _, account := range []string{"cms_auditor", "cms_owner", "cms_backup", "cms_auditor_ro", "postgres"} {
		refused("signed in as "+account, map[string]any{"database": urlAs(t, s.url, account)})
	}
	mainURL, _ := dbtest.New(t)
	refused("the main server's database", map[string]any{"database": urlAs(t, mainURL, backupRole)})
	refused("the private key on the server", map[string]any{"public_key": s.key})
	refused("no public key", map[string]any{"public_key": ""})
	gone := filepath.Join(t.TempDir(), "not-mounted")
	refused("the backup store is not there", map[string]any{"dir": gone})
	if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
		t.Error("the folder of an absent backup store was made")
	}
	s.configure(t, nil)
	if err := os.Chmod(s.config, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out := exe(t, nil, "backup", "-config", s.config); code == 0 || strings.Contains(out, "usage:") {
		t.Errorf("a configuration file that others can read: exit code %d:\n%s", code, out)
	}
}

// fakeProgram puts a script of that name first on PATH. $REAL is the real program.
func fakeProgram(t *testing.T, name, script string) []string {
	t.Helper()
	real, err := exec.LookPath(name)
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, name), []byte("#!/bin/sh\nREAL='"+real+"'\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{"PATH=" + d + string(os.PathListSeparator) + os.Getenv("PATH")}
}

func TestBackup_NoPlainDumpOnDiskAndNoPasswordShown_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	tmp, note := t.TempDir(), t.TempDir()
	env := fakeProgram(t, "pg_dump", `echo "$@" >> '`+note+`/args'
"$REAL" "$@"; status=$?
sleep 1
grep -rls PGDMP '`+s.dir+`' '`+tmp+`' >> '`+note+`/plain'
exit $status`)
	code, out := exe(t, append(env, "TMPDIR="+tmp), "backup", "-config", s.config)
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	if args := string(read(t, filepath.Join(note, "args"))); strings.Contains(args, dbPassword) || strings.Contains(out, dbPassword) {
		t.Errorf("the password is on the command line or in the output: %s\n%s", args, out)
	}
	if found := string(read(t, filepath.Join(note, "plain"))); found != "" {
		t.Errorf("a plain dump was on the disk: %s", found)
	}
	if left := names(t, tmp); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
}

func TestBackup_AFailureLeavesNoFileAndEndsWithAnError_FR_ADM_05(t *testing.T) {
	s := newCopySite(t)
	failed := func(what string, env []string) {
		t.Helper()
		code, out := exe(t, env, "backup", "-config", s.config)
		if code == 0 || strings.Contains(out, "usage:") || !strings.Contains(strings.ToLower(out), "backup") {
			t.Errorf("%s: exit code %d, want a message that the backup failed:\n%s", what, code, out)
		}
		if left := names(t, s.dir); len(left) != 0 {
			t.Errorf("%s: left %v", what, left)
		}
	}
	failed("pg_dump stops half way", fakeProgram(t, "pg_dump", `"$REAL" "$@" | head -c 2000
exit 1`))
	if _, err := s.admin.Exec(`REVOKE SELECT ON blocks FROM ` + backupRole); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	failed("a table cannot be read", nil)
}

// ---- the restore drill of the Auditor's backup

type drill struct {
	*copySite
	target           string
	restored         *sql.DB
	config, reports  string
	backup, reportTo string
}

func newDrill(t *testing.T) *drill {
	t.Helper()
	s := newCopySite(t)
	d := &drill{copySite: s, reports: t.TempDir()}
	d.reportTo = filepath.Join(d.reports, "drill.txt")
	d.target, d.restored = emptyDatabase(t)
	d.config = writeJSON(t, filepath.Join(t.TempDir(), "drill.json"),
		map[string]any{"database": urlAs(t, d.target, "postgres"), "auditor_key": s.publicKey})
	return d
}

func (d *drill) run(t *testing.T, env []string) (int, string) {
	t.Helper()
	code, out := exe(t, env, "restore-drill", "-config", d.config, "-key", d.key, "-in", d.backup, "-report", d.reportTo)
	if strings.Contains(out, "usage:") {
		t.Fatalf("restore-drill is not a command of cms-auditor:\n%s", out)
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

func tables(t *testing.T, conn *sql.DB) []string {
	t.Helper()
	return list(t, conn, `SELECT schemaname || '.' || tablename FROM pg_tables WHERE schemaname `+fmt.Sprintf(userSchemas, "schemaname"))
}

func TestRestoreDrill_PassesAndPlacesNoHold_NFR_AVL_01(t *testing.T) {
	d := newDrill(t)
	d.backup = d.take(t)
	running := contents(t, d.admin)
	tmp := t.TempDir()
	code, out := d.run(t, []string{"TMPDIR=" + tmp})
	if code != 0 {
		t.Fatalf("exit code %d:\n%s", code, out)
	}
	sum := sha256.Sum256(read(t, d.backup))
	report := string(read(t, d.reportTo))
	wantLines(t, report,
		`^Result: PASSED$`,
		`^Backup: `+regexp.QuoteMeta(filepath.Base(d.backup))+`$`,
		`^SHA-256 of the backup: `+hex.EncodeToString(sum[:])+`$`,
		`^Started: \d{4}-\d\d-\d\d \d\d:\d\d:\d\d IST$`,
		`^Time taken: \d+ seconds$`,
		fmt.Sprintf(`^Last record: %d$`, d.blocks))
	same(t, "the running database", running, contents(t, d.admin))
	// The restored copy is the backup and nothing more: no hold, no alert.
	same(t, "the restored copy", running, contents(t, d.restored))
	if left := names(t, tmp); len(left) != 0 {
		t.Errorf("left in the temporary folder: %v", left)
	}
	if got := names(t, d.reports); !slices.Equal(got, []string{"drill.txt"}) {
		t.Errorf("beside the report: %v", got)
	}
	// A report is never written over.
	d.target, d.restored = emptyDatabase(t)
	d.config = writeJSON(t, filepath.Join(t.TempDir(), "drill.json"),
		map[string]any{"database": urlAs(t, d.target, "postgres"), "auditor_key": d.publicKey})
	if code, out := d.run(t, nil); code == 0 || string(read(t, d.reportTo)) != report {
		t.Errorf("the report existed: exit code %d\n%s", code, out)
	}
}

func TestRestoreDrill_FailsForAChangedRecordOrAWrongKey_NFR_AVL_01(t *testing.T) {
	change := func(t *testing.T, d *drill, table string, query string, args ...any) {
		t.Helper()
		if _, err := d.admin.Exec(`ALTER TABLE ` + table + ` DISABLE TRIGGER ` + table + `_add_only`); err != nil {
			t.Fatal(err)
		}
		if _, err := d.admin.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		spoil func(t *testing.T, d *drill)
		want  string
	}{
		"a changed block": {func(t *testing.T, d *drill) {
			change(t, d, "blocks", `UPDATE blocks SET envelope = set_byte(envelope, 20, get_byte(envelope, 20) # 1) WHERE n = 3`)
		}, `block 3\b`},
		"the newest block rewritten with its code": {func(t *testing.T, d *drill) {
			var raw []byte
			if err := d.admin.QueryRow(`SELECT envelope FROM blocks WHERE n = $1`, d.blocks).Scan(&raw); err != nil {
				t.Fatal(err)
			}
			e, err := ledger.ParseEnvelope(raw)
			if err != nil {
				t.Fatal(err)
			}
			e.SavedAt = e.SavedAt.Add(time.Second)
			if raw, err = e.Bytes(); err != nil {
				t.Fatal(err)
			}
			code := ledger.Code(raw)
			change(t, d, "blocks", `UPDATE blocks SET envelope = $1, code = $2 WHERE n = $3`, raw, code[:], d.blocks)
		}, ""}, // the number of the newest block, set below
		"a changed receipt": {func(t *testing.T, d *drill) {
			change(t, d, "receipts", `UPDATE receipts SET sig = set_byte(sig, 10, get_byte(sig, 10) # 1) WHERE n = 2`)
		}, `block 2\b`},
		"another Auditor key": {func(t *testing.T, d *drill) {
			_, other := audittest.KeyFile(t)
			d.config = writeJSON(t, filepath.Join(t.TempDir(), "drill.json"),
				map[string]any{"database": urlAs(t, d.target, "postgres"), "auditor_key": publicPEMFile(t, &other.PublicKey)})
		}, `block 1\b`},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDrill(t)
			if strings.HasPrefix(name, "the newest") {
				tc.want = fmt.Sprintf(`block %d\b`, d.blocks)
			}
			tc.spoil(t, d)
			d.backup = d.take(t)
			code, out := d.run(t, nil)
			if code != 1 {
				t.Fatalf("exit code %d, want 1:\n%s", code, out)
			}
			report := string(read(t, d.reportTo))
			wantLines(t, report, `^Result: FAILED$`)
			if !regexp.MustCompile(tc.want).MatchString(report) {
				t.Errorf("the report does not name %s:\n%s", tc.want, report)
			}
		})
	}
}

func TestRestoreDrill_RefusesABadBackupAndATargetInUse_NFR_AVL_01(t *testing.T) {
	d := newDrill(t)
	good := d.take(t)
	raw := read(t, good)
	refused := func(t *testing.T, what string) {
		t.Helper()
		d.reportTo = filepath.Join(t.TempDir(), "drill.txt")
		code, out := d.run(t, nil)
		if code == 0 {
			t.Errorf("%s: passed:\n%s", what, out)
		}
		if b, err := os.ReadFile(d.reportTo); err == nil && bytes.Contains(b, []byte("PASSED")) {
			t.Errorf("%s: the report says passed:\n%s", what, b)
		}
	}
	changed := slices.Clone(raw)
	changed[len(changed)/2] ^= 1
	for what, content := range map[string][]byte{"changed": changed, "cut": raw[:len(raw)-1]} {
		d.backup = write(t, filepath.Join(t.TempDir(), filepath.Base(good)), content)
		refused(t, what)
	}
	d.backup = good
	key := d.key
	d.key, _ = backupKeys(t)
	refused(t, "another private key")
	d.key = key
	if got := tables(t, d.restored); len(got) != 0 {
		t.Errorf("a refused backup left %v in the target", got)
	}

	// The running database is not a target.
	running := contents(t, d.admin)
	d.config = writeJSON(t, filepath.Join(t.TempDir(), "drill.json"),
		map[string]any{"database": urlAs(t, d.url, "postgres"), "auditor_key": d.publicKey})
	refused(t, "the running database")
	same(t, "the running database", running, contents(t, d.admin))

	// Nor is any database that holds a table.
	if _, err := d.restored.Exec(`CREATE SCHEMA other; CREATE TABLE other.kept (i int); INSERT INTO other.kept VALUES (7)`); err != nil {
		t.Fatal(err)
	}
	before := contents(t, d.restored)
	d.config = writeJSON(t, filepath.Join(t.TempDir(), "drill.json"),
		map[string]any{"database": urlAs(t, d.target, "postgres"), "auditor_key": d.publicKey})
	refused(t, "a target that is not empty")
	same(t, "the target that was not empty", before, contents(t, d.restored))
}

// F9.7 (D-79): the Auditor server removes old backups of its own kind only.
func TestBackup_RemovesItsOwnOldBackupsOnly_F9_7(t *testing.T) {
	s := newCopySite(t)
	day := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 90 {
		write(t, filepath.Join(s.dir, "cms-auditor-"+day.AddDate(0, 0, i).Format("20060102T150405Z")+".dump.enc"), []byte("old"))
	}
	main := "cms-20200101T000000Z.dump.enc"
	write(t, filepath.Join(s.dir, main), []byte("main server"))
	code, out := exe(t, nil, "backup", "-config", s.config)
	if code != 0 {
		t.Fatalf("backup: %d:\n%s", code, out)
	}
	oldest := "cms-auditor-20200101T000000Z.dump.enc"
	got := names(t, s.dir)
	if len(got) != 91 || slices.Contains(got, oldest) || !slices.Contains(got, main) {
		t.Errorf("left: %v", got)
	}
	if !strings.Contains(out, "removed old backup: "+oldest) {
		t.Errorf("the output:\n%s", out)
	}
}
