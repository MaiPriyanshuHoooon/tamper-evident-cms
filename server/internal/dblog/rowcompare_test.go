package dblog_test

// Before an action is saved the server writes the expected rows into temporary tables inside a savepoint that it
// rolls back (workflow/rows.go). That ordinary work, at registration, at the reveal of a secret and at one click
// that saves several assignments, must raise no alert (FR-ALR-02, D-50).

import (
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
)

// actions saves prepared actions in one request, as one click does, and returns the number of blocks.
func (o *office) actions(who string, prepared ...prepared) int {
	o.t.Helper()
	var list []any
	for _, p := range prepared {
		list = append(list, map[string]any{"id": p.ID, "chain": o.chain(who), "signature": o.sign(who, p.Content)})
	}
	var out struct {
		Blocks []struct{ Block int64 }
	}
	o.json(who, "POST", "/api/actions/commit", map[string]any{"actions": list}, &out)
	return len(out.Blocks)
}

func (o *office) prepareFor(who, ref, action string, data any) (p prepared) {
	o.t.Helper()
	o.json(who, "POST", "/api/actions/prepare", map[string]any{"action": action, "case_ref": ref, "data": data}, &p)
	return p
}

func TestLiveAlert_RowComparisonBeforeAnActionIsQuiet_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	o := newOffice(t, c)
	o.work() // registration, the reveal of a secret and a correction, among other steps

	photo := o.upload("u-io", "abc")
	refs := []string{"401/" + caseRef[len(caseRef)-4:], "402/" + caseRef[len(caseRef)-4:]}
	var assign []prepared
	for _, ref := range refs {
		o.actions("u-io", o.prepareFor("u-io", ref, "case.registered", registration(photo)))
		o.actions("u-lm", o.prepareFor("u-lm", ref, "case.accepted", map[string]any{
			"checks":         map[string]any{"seals_intact": true, "documents_present": true, "condition_as_described": true},
			"handed_over_by": map[string]any{"name": "SI Ravi Kumar"}, "received_by": map[string]any{"name": "Meera Nair"},
			"priority": "urgent", "items": []any{map[string]any{"mark": "M-1", "condition_arrived": audittest.Condition(photo)}}}))
	}
	for _, ref := range refs {
		assign = append(assign, o.prepareFor("u-tl", ref, "items.assigned", map[string]any{"items": []any{"M-1"},
			"assignments": []any{map[string]any{"mark": "M-1", "analyst": "u-an"}}}))
	}
	if n := o.actions("u-tl", assign...); n != len(refs) {
		t.Fatalf("one click saved %d blocks, want %d", n, len(refs))
	}

	c.stop(t)
	o.s.forward()
	o.s.overdue()
	o.s.wantAlerts(0, "after actions that compare the rows first")
	o.written()

	// Quiet because the statements were judged: the log holds the savepoints around the temporary tables.
	rows, err := o.s.admin.Query(`SELECT command FROM db_log WHERE account = 'cms_app' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var made, undone int
	for rows.Next() {
		var command string
		if err := rows.Scan(&command); err != nil {
			t.Fatal(err)
		}
		switch strings.Join(strings.Fields(command), " ") {
		case "SAVEPOINT expected_rows":
			made++
		case "ROLLBACK TO SAVEPOINT expected_rows":
			undone++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	// At least the accept, the assignment and the reveal of work, and two acceptances and two assignments here.
	if made < 7 || undone != made {
		t.Fatalf("the log has %d savepoints and %d rollbacks to them, want at least 7 of each", made, undone)
	}
}
