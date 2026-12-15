package db_test

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// itemRow is a valid row; every value is raw SQL text. seedCaseAndFile gives case C-2026-0001 and block 1.
func itemRow() map[string]string {
	return map[string]string{
		"case_ref": "'C-2026-0001'", "mark": "'M-1'", "type": "'mobile'",
		"make": "'Acme'", "model": "'X1'", "colour": "NULL", "serial_no": "'SN1'", "imei": "NULL", "uin": "NULL",
		"uid": "NULL", "mac": "NULL", "cloud_id": "NULL", "type_fields": "'{}'::jsonb", "seal_no": "'S-1'",
		"seized_on": "now()", "seized_place": "'Home'", "seized_by": "'SI Kumar'",
		"condition_seized": `'{"power":"off"}'::jsonb`, "condition_arrived": "NULL", "condition_resealed": "NULL",
		"lock_held": "false", "status": "'seized'", "analyst": "NULL", "new_seal_no": "NULL", "kept_reason": "NULL",
		"last_block": "1",
	}
}

func insertItem(q interface {
	Exec(string, ...any) (sql.Result, error)
}, change map[string]string) error {
	row := itemRow()
	for k, v := range change {
		row[k] = v
	}
	var cols, vals []string
	for k, v := range row {
		cols, vals = append(cols, k), append(vals, v)
	}
	_, err := q.Exec("INSERT INTO items (" + strings.Join(cols, ",") + ") VALUES (" + strings.Join(vals, ",") + ")")
	return err
}

func TestItems_ValidRowInserts_FR_ITEM_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	if err := insertItem(app, nil); err != nil {
		t.Fatal(err)
	}
}

func TestItems_ColumnsNoDefaultsNoSecretColumn_FR_ITEM_05(t *testing.T) {
	super, _, _ := seedCaseAndFile(t)
	rows, err := super.Query(`SELECT column_name, is_nullable, column_default IS NULL
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'items'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]string{}
	for rows.Next() {
		var name, nullable string
		var noDefault bool
		if err := rows.Scan(&name, &nullable, &noDefault); err != nil {
			t.Fatal(err)
		}
		got[name] = nullable
		if !noDefault {
			t.Errorf("items.%s has a default (SDS 2.1)", name)
		}
		for _, bad := range []string{"pin", "password", "pattern"} {
			if strings.Contains(name, bad) {
				t.Errorf("items.%s: the lock secret must never be stored (FR-ITEM-05)", name)
			}
		}
	}
	nullable := map[string]bool{"make": true, "model": true, "colour": true, "serial_no": true, "imei": true, "uin": true,
		"uid": true, "mac": true, "cloud_id": true, "condition_arrived": true, "condition_resealed": true,
		"analyst": true, "new_seal_no": true, "kept_reason": true}
	for k := range itemRow() {
		n, ok := got[k]
		if !ok {
			t.Errorf("items.%s missing", k)
			continue
		}
		if want := map[bool]string{true: "YES", false: "NO"}[nullable[k]]; n != want {
			t.Errorf("items.%s nullable = %s, want %s", k, n, want)
		}
	}
	if len(got) != len(itemRow()) {
		t.Errorf("items has columns %v, want exactly %d", got, len(itemRow()))
	}
}

func TestItems_TypeChecked_FR_ITEM_01(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	for i, typ := range []string{"mobile", "computer", "storage_media", "cctv", "drone", "sim", "digital_files", "online_account"} {
		if err := insertItem(app, map[string]string{"type": "'" + typ + "'", "mark": "'T" + string(rune('0'+i)) + "'"}); err != nil {
			t.Errorf("type %s: %v", typ, err)
		}
	}
	for _, typ := range []string{"'phone'", "'Mobile'", "''"} {
		refusedWith(t, insertItem(app, map[string]string{"type": typ, "mark": "'X'"}), "23514", "type "+typ)
	}
}

func TestItems_RequiredColumnsRefuseNull_FR_ITEM_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	for _, c := range []string{"case_ref", "mark", "type", "type_fields", "seal_no", "seized_on", "seized_place", "seized_by",
		"condition_seized", "lock_held", "status", "last_block"} {
		refusedWith(t, insertItem(app, map[string]string{c: "NULL"}), "23502", c+" NULL")
	}
}

func TestItems_MarkUniquePerCaseIgnoringCase_FR_ITEM_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	if err := insertItem(app, map[string]string{"mark": "'A1'"}); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, insertItem(app, map[string]string{"mark": "'A1'"}), "23505", "same mark")
	refusedWith(t, insertItem(app, map[string]string{"mark": "'a1'"}), "23505", "mark differing in case")
	if err := insertItem(app, map[string]string{"mark": "'A2'"}); err != nil {
		t.Errorf("other mark: %v", err)
	}
}

func TestItems_CaseAndBlockCheckedAtCommit_FR_ITEM_02(t *testing.T) {
	_, app, _ := seedCaseAndFile(t)
	for _, c := range []map[string]string{{"case_ref": "'C-none'"}, {"last_block": "99"}} {
		tx, err := app.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err := insertItem(tx, c); err != nil {
			t.Fatalf("insert must wait for commit to check references: %v", err)
		}
		refusedWith(t, tx.Commit(), "23503", "dangling reference")
	}
}

func TestItems_CmsAppCannotDelete_Rights_FR_ITEM_02(t *testing.T) {
	super, app, u := seedCaseAndFile(t)
	if err := insertItem(app, nil); err != nil {
		t.Fatal(err)
	}
	if err := execErr(app, "UPDATE items SET status = 'sealed'"); err != nil {
		t.Errorf("cms_app UPDATE: %v", err)
	}
	refusedWith(t, execErr(app, "DELETE FROM items"), "42501", "cms_app DELETE")
	refusedWith(t, execErr(app, "TRUNCATE items"), "42501", "cms_app TRUNCATE")
	for _, who := range []string{"cms_auditor_ro", "cms_backup"} {
		c := dbtest.As(t, u, who)
		refusedWith(t, insertItem(c, map[string]string{"mark": "'Z'"}), "42501", who+" INSERT")
		refusedWith(t, execErr(c, "UPDATE items SET status = 'x'"), "42501", who+" UPDATE")
		refusedWith(t, execErr(c, "DELETE FROM items"), "42501", who+" DELETE")
		if _, err := c.Exec("SELECT * FROM items"); err != nil {
			t.Errorf("%s SELECT: %v", who, err)
		}
	}
	rights := map[string]string{"cms_app": "INSERT,SELECT,UPDATE", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for who, want := range rights {
		var got string
		if err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'items' AND grantee = $1`, who).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on items: rights %q, want %q", who, got, want)
		}
	}
	var other int
	if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants
		WHERE table_name = 'items' AND grantee NOT IN ('cms_app', 'cms_auditor_ro', 'cms_backup')
		AND grantee <> (SELECT tableowner FROM pg_tables WHERE tablename = 'items')`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if other != 0 {
		t.Errorf("%d rights on items held by someone else (PUBLIC must hold none)", other)
	}
}
