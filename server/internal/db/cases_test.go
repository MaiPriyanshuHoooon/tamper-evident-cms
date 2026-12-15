package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

// caseRow is the raw SQL text of each column of a valid cases row; tests change
// one value and insert (raw SQL, so NULL and ARRAY[...] can be written).
func caseRow() map[string]string {
	return map[string]string{
		"case_ref":                  "'C-2026-0001'",
		"registered_on":             "'2026-12-10'",
		"unit":                      "'Cyber Crime Unit'",
		"io":                        "'u-io-1'",
		"offence":                   "'Cheating'",
		"exam_required":             "'Extract chats'",
		"fir_no":                    "'123/2026'",
		"fir_date":                  "'2026-12-01'",
		"gd_no":                     "NULL",
		"gd_date":                   "NULL",
		"order_no":                  "NULL",
		"order_date":                "NULL",
		"police_station":            "'Central PS'",
		"sections":                  "ARRAY['BNS 318','BNS 319']",
		"court":                     "'CJM Court'",
		"pending_before_2024_07_01": "false",
		"due_date":                  "'2026-12-30'",
		"due_reason":                "'Hearing'",
		"priority_requested":        "'urgent'",
		"priority_reason":           "'In custody'",
		"priority_approved":         "NULL",
		"status":                    "'registered'",
		"last_block":                "1",
	}
}

func insertCase(q interface {
	Exec(string, ...any) (sql.Result, error)
}, change map[string]string) error {
	row := caseRow()
	for k, v := range change {
		if _, ok := row[k]; !ok {
			return fmt.Errorf("test setup: no column %s", k)
		}
		row[k] = v
	}
	var cols, vals []string
	for k, v := range row {
		cols, vals = append(cols, k), append(vals, v)
	}
	_, err := q.Exec("INSERT INTO cases (" + strings.Join(cols, ",") + ") VALUES (" + strings.Join(vals, ",") + ")")
	return err
}

func TestCases_MigrationAppliesAndRowInserts_FR_CASE_01(t *testing.T) {
	_, app := usersDB(t)
	if err := insertCase(app, nil); err != nil {
		t.Fatal(err)
	}
}

func TestCases_ColumnsExactlyNoDefaults_FR_CASE_01(t *testing.T) {
	super, _ := usersDB(t)
	rows, err := super.Query(`SELECT column_name, data_type, is_nullable, column_default IS NULL
		FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'cases'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type col struct{ typ, nullable string }
	got := map[string]col{}
	for rows.Next() {
		var name, typ, nullable string
		var noDefault bool
		if err := rows.Scan(&name, &typ, &nullable, &noDefault); err != nil {
			t.Fatal(err)
		}
		got[name] = col{typ, nullable}
		if !noDefault {
			t.Errorf("cases.%s has a default; nothing outside a block (SDS 2.1)", name)
		}
	}
	text, date := "text", "date"
	want := map[string]col{
		"case_ref": {text, "NO"}, "registered_on": {date, "NO"}, "unit": {text, "NO"}, "io": {text, "NO"},
		"offence": {text, "NO"}, "exam_required": {text, "NO"},
		"fir_no": {text, "YES"}, "fir_date": {date, "YES"}, "gd_no": {text, "YES"}, "gd_date": {date, "YES"},
		"order_no": {text, "YES"}, "order_date": {date, "YES"},
		"police_station": {text, "NO"}, "sections": {"ARRAY", "NO"}, "court": {text, "NO"},
		"pending_before_2024_07_01": {"boolean", "NO"},
		"due_date":                  {date, "YES"}, "due_reason": {text, "YES"},
		"priority_requested": {text, "NO"}, "priority_reason": {text, "NO"}, "priority_approved": {text, "YES"},
		"status": {text, "NO"}, "last_block": {"bigint", "NO"},
	}
	for name, w := range want {
		if g, ok := got[name]; !ok {
			t.Errorf("cases.%s is missing", name)
		} else if g != w {
			t.Errorf("cases.%s = %+v, want %+v", name, g, w)
		}
	}
	var extra []string
	for name := range got {
		if _, ok := want[name]; !ok {
			extra = append(extra, name)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		t.Errorf("cases has unexpected columns %v", extra)
	}
}

func TestCases_CaseRefIsPrimaryKey_FR_CASE_01(t *testing.T) {
	_, app := usersDB(t)
	if err := insertCase(app, nil); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, insertCase(app, nil), "23505", "second row with the same case_ref")
}

func TestCases_AtLeastOneLegalNumber_FR_CASE_04(t *testing.T) {
	_, app := usersDB(t)
	none := map[string]string{"fir_no": "NULL", "fir_date": "NULL"}
	refusedWith(t, insertCase(app, none), "23514", "no FIR, GD or order")
	for i, pair := range [][2]string{{"fir_no", "fir_date"}, {"gd_no", "gd_date"}, {"order_no", "order_date"}} {
		c := map[string]string{"case_ref": fmt.Sprintf("'C-%d'", i), "fir_no": "NULL", "fir_date": "NULL", pair[0]: "'1/2026'", pair[1]: "'2026-12-01'"}
		if err := insertCase(app, c); err != nil {
			t.Errorf("only %s given: %v", pair[0], err)
		}
	}
}

func TestCases_LegalPairsBothOrNeither_FR_CASE_04(t *testing.T) {
	_, app := usersDB(t)
	for _, pair := range [][2]string{{"fir_no", "fir_date"}, {"gd_no", "gd_date"}, {"order_no", "order_date"}} {
		// Number without date, and date without number; a valid FIR is present in the base row
		// except when the half pair is the FIR itself, where a GD keeps "one legal number" true.
		base := map[string]string{"gd_no": "'5'", "gd_date": "'2026-12-02'"}
		if pair[0] == "gd_no" {
			base = map[string]string{}
		}
		a := map[string]string{pair[0]: "'7/2026'", pair[1]: "NULL"}
		b := map[string]string{pair[0]: "NULL", pair[1]: "'2026-12-01'"}
		for _, c := range []map[string]string{a, b} {
			for k, v := range base {
				if _, set := c[k]; !set {
					c[k] = v
				}
			}
			c["case_ref"] = "'C-half'"
			refusedWith(t, insertCase(app, c), "23514", "half pair "+pair[0])
		}
	}
}

func TestCases_DueDateAndReasonBothOrNeither_FR_CASE_05(t *testing.T) {
	_, app := usersDB(t)
	refusedWith(t, insertCase(app, map[string]string{"due_reason": "NULL"}), "23514", "due_date without reason")
	refusedWith(t, insertCase(app, map[string]string{"due_date": "NULL"}), "23514", "reason without due_date")
	if err := insertCase(app, map[string]string{"due_date": "NULL", "due_reason": "NULL"}); err != nil {
		t.Errorf("no due date: %v", err)
	}
}

func TestCases_PriorityValuesChecked_FR_WF_03(t *testing.T) {
	_, app := usersDB(t)
	for _, bad := range []string{"'high'", "'Urgent'", "''"} {
		refusedWith(t, insertCase(app, map[string]string{"priority_requested": bad}), "23514", "priority_requested "+bad)
		refusedWith(t, insertCase(app, map[string]string{"priority_approved": bad}), "23514", "priority_approved "+bad)
	}
	for i, p := range []string{"critical", "urgent", "routine"} {
		c := map[string]string{"case_ref": fmt.Sprintf("'C-p%d'", i), "priority_requested": "'" + p + "'", "priority_approved": "'" + p + "'"}
		if err := insertCase(app, c); err != nil {
			t.Errorf("priority %s: %v", p, err)
		}
	}
}

func TestCases_RequiredColumnsRefuseNull_FR_CASE_01(t *testing.T) {
	_, app := usersDB(t)
	for _, k := range []string{"registered_on", "unit", "io", "offence", "exam_required", "police_station", "sections", "court",
		"pending_before_2024_07_01", "priority_requested", "priority_reason", "status", "last_block"} {
		refusedWith(t, insertCase(app, map[string]string{k: "NULL"}), "23502", k+" NULL")
	}
}

func TestCases_LastBlockMustExistCheckedAtCommit_FR_CASE_01(t *testing.T) {
	_, app := usersDB(t)
	// A missing block is refused when the transaction commits.
	tx, err := app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := insertCase(tx, map[string]string{"last_block": "99"}); err != nil {
		t.Fatalf("insert must wait for commit to check last_block: %v", err)
	}
	refusedWith(t, tx.Commit(), "23503", "last_block with no such block")

	// The case row is written before its block in the same transaction (SDS 3.4).
	tx, err = app.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := insertCase(tx, map[string]string{"last_block": "2"}); err != nil {
		t.Fatal(err)
	}
	code := strings.Repeat("b", 64)
	if _, err := tx.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (2, NULL, NULL, 'a-2', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Errorf("case row then its block, one transaction: %v", err)
	}
}

func TestCases_ConstraintsHoldForSuperuserToo_FR_CASE_04(t *testing.T) {
	super, _ := usersDB(t)
	refusedWith(t, insertCase(super, map[string]string{"fir_no": "NULL", "fir_date": "NULL"}), "23514", "superuser, no legal number")
	refusedWith(t, insertCase(super, map[string]string{"due_reason": "NULL"}), "23514", "superuser, half due pair")
	refusedWith(t, insertCase(super, map[string]string{"priority_requested": "'high'"}), "23514", "superuser, bad priority")
}

func TestCases_CmsAppCannotDelete_FR_CASE_01(t *testing.T) {
	u, super := dbtest.New(t)
	if err := db.Migrate(context.Background(), super, db.Migrations); err != nil {
		t.Fatal(err)
	}
	app := dbtest.As(t, u, "cms_app")
	code := strings.Repeat("a", 64)
	if _, err := app.Exec(`INSERT INTO ledger_blocks (n, case_ref, case_seq, action_id, alg, code, envelope) VALUES (1, NULL, NULL, 'a-1', 'SHA-256', decode('` + code + `', 'hex'), '\x7b7d')`); err != nil {
		t.Fatal(err)
	}
	if err := insertCase(app, nil); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, execErr(app, "DELETE FROM cases"), "42501", "cms_app DELETE")
	refusedWith(t, execErr(app, "TRUNCATE cases"), "42501", "cms_app TRUNCATE")
	if _, err := app.Exec("UPDATE cases SET status = 'closed', priority_approved = 'urgent'"); err != nil {
		t.Errorf("cms_app UPDATE (the working copy is rebuilt from blocks): %v", err)
	}
	for _, who := range []string{"cms_auditor_ro", "cms_backup"} {
		c := dbtest.As(t, u, who)
		refusedWith(t, insertCase(c, map[string]string{"case_ref": "'C-x'"}), "42501", who+" INSERT")
		refusedWith(t, execErr(c, "UPDATE cases SET status = 'x'"), "42501", who+" UPDATE")
		refusedWith(t, execErr(c, "DELETE FROM cases"), "42501", who+" DELETE")
		if _, err := c.Exec("SELECT * FROM cases"); err != nil {
			t.Errorf("%s SELECT: %v", who, err)
		}
	}
}

func execErr(c *sql.DB, q string) error { _, err := c.Exec(q); return err }

func TestCases_Rights_FR_CASE_01(t *testing.T) {
	super, _ := usersDB(t)
	rights := map[string]string{"cms_app": "INSERT,SELECT,UPDATE", "cms_auditor_ro": "SELECT", "cms_backup": "SELECT"}
	for who, want := range rights {
		var got string
		err := super.QueryRow(`SELECT coalesce(string_agg(privilege_type, ',' ORDER BY privilege_type), '')
			FROM information_schema.role_table_grants WHERE table_name = 'cases' AND grantee = $1`, who).Scan(&got)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s on cases: rights %q, want %q", who, got, want)
		}
	}
	var other int
	if err := super.QueryRow(`SELECT count(*) FROM information_schema.role_table_grants
		WHERE table_name = 'cases' AND grantee NOT IN ('cms_app', 'cms_auditor_ro', 'cms_backup')
		AND grantee <> (SELECT tableowner FROM pg_tables WHERE tablename = 'cases')`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	if other != 0 {
		t.Errorf("%d rights on cases held by someone other than the three accounts and the owner (PUBLIC must hold none)", other)
	}
}
