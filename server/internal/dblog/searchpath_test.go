package dblog_test

// A search_path given as an option of the sign-in is not in the log (D-50). So the temporary tables of the check
// on opening a case cover a plain name only after the server's own statement, in the same transaction and before
// they are made, has put pg_temp first, and while nothing has changed the path since (FR-ALR-02).

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
)

const (
	pathLine = `SET LOCAL search_path TO pg_temp, public`
	// The sign-in of the person who wants a plain name to mean the public table.
	publicFirst = "&options=-c%20search_path%3Dpublic%2Cpg_temp"
)

func TestLiveAlert_SearchPathCannotHideAChange_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := seededCluster(t)
	s := nowSite(t, c.logs)

	type attack struct {
		name   string
		before []string // inside the transaction, before the private tables
		after  []string // after them, before the change
		named  string   // run after the tables as a prepared statement with a name that hides it
		// The change does not reach the public table; the order is still not the server's own.
		harmless bool
	}
	attacks := []attack{
		{name: "the tables alone"},
		{name: "a path moved again", before: []string{pathLine}, after: []string{`SET LOCAL search_path TO public, pg_temp`}},
		{name: "set_config", before: []string{pathLine}, after: []string{`SELECT set_config('search_path', 'public, pg_temp', true)`}},
		{name: "set_config inside a text that is run", before: []string{pathLine},
			after: []string{`SELECT query_to_xml('SELECT set_config(''search_path'', ''public, pg_temp'', true)', true, true, '')`}},
		{name: "the path put first only after the tables", after: []string{pathLine}, harmless: true},
		{name: "the line undone by a savepoint", before: []string{`SAVEPOINT s`, pathLine, `ROLLBACK TO SAVEPOINT s`}},
		{name: "another line that looks alike", before: []string{`SET LOCAL search_path TO pg_temp, public, pg_catalog`}, harmless: true},
		{name: "a path moved by a statement with a hiding name", before: []string{pathLine},
			named: `SET LOCAL search_path TO public, pg_temp`},
	}
	for i, a := range attacks {
		h := c.open(t, program(c.socket("cms_app", "cms"), fmt.Sprintf("cms-server-%02d", i))+publicFirst)
		conn, err := h.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		run := func(statements ...string) {
			t.Helper()
			for _, q := range statements {
				if _, err := conn.ExecContext(context.Background(), q); err != nil {
					t.Fatalf("%s: %s: %v", a.name, q, err)
				}
			}
		}
		run("BEGIN")
		run(a.before...)
		run(tempTables...)
		run(a.after...)
		if a.named != "" {
			err := conn.Raw(func(raw any) error {
				pg := raw.(interface{ Conn() *pgx.Conn }).Conn()
				if _, err := pg.Prepare(context.Background(), "x: SELECT 1 --", a.named); err != nil {
					return err
				}
				_, err := pg.Exec(context.Background(), "x: SELECT 1 --")
				return err
			})
			if err != nil {
				t.Fatalf("%s: %v", a.name, err)
			}
		}
		run(change)
		var theft bool
		if err := conn.QueryRowContext(context.Background(),
			`SELECT offence = 'Theft' FROM public.cases`).Scan(&theft); err != nil || theft == a.harmless {
			t.Fatalf("%s: the public table is not as the case expects, so it proves nothing (%v)", a.name, err)
		}
		run(changeBack, "COMMIT")
		conn.Close()
		h.Close()
	}

	// The server's own order: quiet, and the writes really go to the private tables.
	h := c.open(t, program(c.socket("cms_app", "cms"), "cms-server-quiet")+publicFirst)
	conn, err := h.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range append(append([]string{"BEGIN", pathLine}, tempTables...),
		`INSERT INTO cases SELECT * FROM public.cases`, change) {
		if _, err := conn.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var offence string
	if err := conn.QueryRowContext(context.Background(), `SELECT offence FROM public.cases`).Scan(&offence); err != nil || offence != "Cheating" {
		t.Fatalf("the server's order changed the public table: %q %v", offence, err)
	}
	if _, err := conn.ExecContext(context.Background(), "COMMIT"); err != nil {
		t.Fatal(err)
	}
	// The line holds only for its own transaction.
	for _, q := range append(append([]string{"BEGIN", pathLine, "COMMIT", "BEGIN"}, tempTables...), change, changeBack, "COMMIT") {
		if _, err := conn.ExecContext(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	conn.Close()
	h.Close()

	c.stop(t)
	s.forward()
	s.overdue()
	all := s.commandAlerts()
	of := func(program string) []auditor.Alert {
		return slices.DeleteFunc(slices.Clone(all), func(a auditor.Alert) bool {
			return len(a.Lines) == 0 || a.Lines[0].Program != program
		})
	}
	for i, a := range attacks {
		if got := of(fmt.Sprintf("cms-server-%02d", i)); len(got) != 1 {
			t.Errorf("%s: %d command alerts, want 1", a.name, len(got))
		}
	}
	// One alert for the session, and it is for the later transaction: the first was quiet.
	got := of("cms-server-quiet")
	if len(got) != 1 {
		t.Fatalf("the line of an earlier transaction: %d command alerts, want 1", len(got))
	}
	if text := commands(got[0].Lines); strings.Contains(text, "INSERT INTO cases") {
		t.Errorf("the server's own order was alerted: %q", text)
	}
}

// The server itself writes the line, in every place where it makes the tables.
func TestLiveAlert_OrdinaryWorkPutsTheTemporaryTablesFirst_FR_ALR_02(t *testing.T) {
	t.Parallel()
	c := newCluster(t)
	o := newOffice(t, c)
	o.work() // registration, the steps of a case with their row comparison, the reveal, a correction, openings
	c.stop(t)
	o.s.forward()
	o.s.overdue()
	o.s.wantAlerts(0, "after ordinary work")
	var lines, tables int
	if err := o.s.admin.QueryRow(`SELECT count(*) FILTER (WHERE command = $1),
		count(*) FILTER (WHERE command ILIKE 'CREATE TEMPORARY TABLE cases %')
		FROM db_log WHERE account = 'cms_app'`, pathLine).Scan(&lines, &tables); err != nil {
		t.Fatal(err)
	}
	if tables == 0 || lines != tables {
		t.Fatalf("the log has %d of the server's lines for %d sets of temporary tables, want one each", lines, tables)
	}
}
