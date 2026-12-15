package db_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// FIPS 180-2 Appendix A.1: SHA-256("abc").
const cfAbc = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

// seedCaseAndFile adds block 1, the case C-2026-0001 and one stored file (abc).
func seedCaseAndFile(t *testing.T) (super, app *sql.DB, user string) {
	t.Helper()
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app = dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	if err := insertCase(app, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
		VALUES (decode($1, 'hex'), 'SHA-256', 3, 'application/pdf', $1, now())`, cfAbc); err != nil {
		t.Fatal(err)
	}
	return super, app, u
}

// insertCaseFile writes one row; each argument is raw SQL text.
func insertCaseFile(q interface {
	Exec(string, ...any) (sql.Result, error)
}, caseRef, mark, sha, alg, kind, name string) error {
	_, err := q.Exec("INSERT INTO case_files (case_ref, mark, sha256, alg, kind, name) VALUES (" +
		strings.Join([]string{caseRef, mark, sha, alg, kind, name}, ",") + ")")
	return err
}

const (
	cfRef  = "'C-2026-0001'"
	cfSha  = "decode('" + cfAbc + "','hex')"
	cfAlg  = "'SHA-256'"
	cfKind = "'request_letter'"
	cfName = "'Request letter.pdf'"
)

func TestCaseFiles_ValidRowInserts_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	if err := insertCaseFile(app, cfRef, "NULL", cfSha, cfAlg, cfKind, cfName); err != nil {
		t.Fatal(err)
	}
}

func TestCaseFiles_ColumnsExactlyNoDefaults_FR_CASE_02(t *testing.T) {
	super, _, _ := seedCaseAndFile(t)
	rows, err := super.Query(`SELECT column_name, data_type, is_nullable, column_default IS NULL
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'case_files'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string][2]string{}
	for rows.Next() {
		var name, typ, nullable string
		var noDefault bool
		if err := rows.Scan(&name, &typ, &nullable, &noDefault); err != nil {
			t.Fatal(err)
		}
		got[name] = [2]string{typ, nullable}
		if !noDefault {
			t.Errorf("case_files.%s has a default; nothing outside a block (SDS 2.1)", name)
		}
	}
	want := map[string][2]string{"case_ref": {"text", "NO"}, "mark": {"text", "YES"}, "sha256": {"bytea", "NO"},
		"alg": {"text", "NO"}, "kind": {"text", "NO"}, "name": {"text", "NO"}}
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			t.Errorf("case_files.%s = %v (present %v), want %v", k, g, ok, w)
		}
	}
	if len(got) != len(want) {
		t.Errorf("case_files has columns %v, want exactly %d", got, len(want))
	}
}

func TestCaseFiles_FingerprintMustBe32Bytes_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	refusedWith(t, insertCaseFile(app, cfRef, "NULL", "decode('abcd','hex')", cfAlg, cfKind, cfName), "23514", "2-byte sha256")
}

func TestCaseFiles_AlgMustBeSHA256_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	for _, a := range []string{"'SHA-1'", "'sha-256'", "''"} {
		refusedWith(t, insertCaseFile(app, cfRef, "NULL", cfSha, a, cfKind, cfName), "23514", "alg "+a)
	}
}

func TestCaseFiles_KindChecked_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	for _, k := range []string{"'letter'", "'Other'", "''"} {
		refusedWith(t, insertCaseFile(app, cfRef, "NULL", cfSha, cfAlg, k, cfName), "23514", "kind "+k)
	}
	// All five kinds are accepted (one fingerprint each, so the key does not collide).
	kinds := []string{"request_letter", "seizure_list", "seal_impression", "source_part_a", "other"}
	for i, k := range kinds {
		sha := "decode(repeat('0" + string(rune('1'+i)) + "', 32), 'hex')"
		if _, err := app.Exec(`INSERT INTO files (sha256, alg, size, media_type, path, stored_at)
			VALUES (` + sha + `, 'SHA-256', 1, 'application/pdf', encode(` + sha + `, 'hex'), now())`); err != nil {
			t.Fatal(err)
		}
		if err := insertCaseFile(app, cfRef, "NULL", sha, cfAlg, "'"+k+"'", cfName); err != nil {
			t.Errorf("kind %s: %v", k, err)
		}
	}
}

func TestCaseFiles_RequiredColumnsRefuseNull_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	base := []string{cfRef, "NULL", cfSha, cfAlg, cfKind, cfName}
	for i, col := range []string{"case_ref", "", "sha256", "alg", "kind", "name"} {
		if col == "" {
			continue // mark may be NULL
		}
		v := append([]string(nil), base...)
		v[i] = "NULL"
		refusedWith(t, insertCaseFile(app, v[0], v[1], v[2], v[3], v[4], v[5]), "23502", col+" NULL")
	}
}

func TestCaseFiles_SameFingerprintOncePerCase_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	if err := insertCaseFile(app, cfRef, "NULL", cfSha, cfAlg, cfKind, cfName); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, insertCaseFile(app, cfRef, "NULL", cfSha, cfAlg, "'other'", "'again'"), "23505", "same case_ref and sha256 twice")
}

func TestCaseFiles_FingerprintMustBeAStoredFile_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	unknown := "decode(repeat('ee', 32), 'hex')"
	refusedWith(t, insertCaseFile(app, cfRef, "NULL", unknown, cfAlg, cfKind, cfName), "23503", "sha256 not in files")
}

func TestCaseFiles_CaseMustExistCheckedAtCommit_FR_CASE_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	tx, err := app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := insertCaseFile(tx, "'C-none'", "NULL", cfSha, cfAlg, cfKind, cfName); err != nil {
		t.Fatalf("insert must wait for commit to check case_ref: %v", err)
	}
	refusedWith(t, tx.Commit(), "23503", "case_ref with no such case")

	// The document row may come before its case row in the same transaction.
	tx, err = app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := insertCaseFile(tx, "'C-new'", "NULL", cfSha, cfAlg, cfKind, cfName); err != nil {
		t.Fatal(err)
	}
	if err := insertCase(tx, map[string]string{"case_ref": "'C-new'"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Errorf("document then its case, one transaction: %v", err)
	}
}

func TestCaseFiles_CmsAppAddOnly_FR_CASE_02(t *testing.T) {
	_, app, u := seedCaseAndFile(t)
	if err := insertCaseFile(app, cfRef, "NULL", cfSha, cfAlg, cfKind, cfName); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, execErr(app, "UPDATE case_files SET name = 'x'"), "42501", "cms_app UPDATE")
	refusedWith(t, execErr(app, "DELETE FROM case_files"), "42501", "cms_app DELETE")
	refusedWith(t, execErr(app, "TRUNCATE case_files"), "42501", "cms_app TRUNCATE")
	for _, who := range []string{"cms_auditor_ro", "cms_backup"} {
		c := dbtest.As(t, u, who)
		refusedWith(t, insertCaseFile(c, cfRef, "NULL", cfSha, cfAlg, "'other'", cfName), "42501", who+" INSERT")
		refusedWith(t, execErr(c, "UPDATE case_files SET name = 'x'"), "42501", who+" UPDATE")
		refusedWith(t, execErr(c, "DELETE FROM case_files"), "42501", who+" DELETE")
		if _, err := c.Exec("SELECT * FROM case_files"); err != nil {
			t.Errorf("%s SELECT: %v", who, err)
		}
	}
}

func TestCaseFiles_Rights_FR_CASE_02(t *testing.T) {
	super, _, _ := seedCaseAndFile(t)
	rights := map[string]string{"cms_app": "INSERT,SELECT", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for who, want := range rights {
		var got string
		if err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'case_files' AND grantee = $1`, who).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on case_files: rights %q, want %q", who, got, want)
		}
	}
	var other int
	if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants
		WHERE table_name = 'case_files' AND grantee NOT IN ('cms_app', 'cms_auditor_ro', 'cms_backup')
		AND grantee <> (SELECT tableowner FROM pg_tables WHERE tablename = 'case_files')`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if other != 0 {
		t.Errorf("%d rights on case_files held by someone else (PUBLIC must hold none)", other)
	}
}
