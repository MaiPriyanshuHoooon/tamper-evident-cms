package auditor_test

// Finding E1 of the security audit of the whole system: a command of a window whose record does not show all that
// it does is marked, and one whose text was cut is alerted also inside the window.

import (
	"context"
	"encoding/csv"
	"io/fs"
	"net/http"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/dblog"
)

func TestE1_ACommandThatIsNotFullyReadableIsMarkedInAWindow_FR_AUD_10(t *testing.T) {
	t.Parallel()
	long := "SELECT " + strings.Repeat("aaaaaaaa, ", 250) + "1; CREATE FUNCTION f() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1'"
	for name, c := range map[string]struct {
		command string
		alerted bool
	}{
		"longer than is kept":       {long, true},
		"a function":                {`CREATE FUNCTION f() RETURNS int LANGUAGE sql AS 'SELECT 1'`, false},
		"a function replaced":       {`create /* x */ or replace function f() RETURNS int LANGUAGE sql AS 'SELECT 1'`, false},
		"a procedure":               {`CREATE PROCEDURE p() LANGUAGE sql AS 'SELECT 1'`, false},
		"a trigger":                 {`CREATE TRIGGER g BEFORE INSERT ON cases FOR EACH ROW EXECUTE FUNCTION f()`, false},
		"a constraint trigger":      {`CREATE CONSTRAINT TRIGGER g AFTER INSERT ON cases FOR EACH ROW EXECUTE FUNCTION f()`, false},
		"an event trigger":          {`CREATE EVENT TRIGGER g ON ddl_command_end EXECUTE FUNCTION f()`, false},
		"a rule":                    {`CREATE OR REPLACE RULE r AS ON INSERT TO cases DO INSTEAD NOTHING`, false},
		"a name written with codes": {`GRANT UPDATE ON U&"\0066iles" TO cms_app`, false},
		"a text that does not end":  {`SELECT 'a`, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSite(t)
			s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
			s.clean(t)
			s.openWindow(t)
			s.byEmergency(t, "e.1", c.command)
			w := s.windows(t)[0]
			if len(w.Commands) != 1 || !w.Commands[0].NotFull {
				t.Fatalf("commands %+v, want one marked as not fully readable", w.Commands)
			}
			if got := ofKind(s.alerts(t), auditor.AlertCommand); (len(got) == 1) != c.alerted {
				t.Fatalf("alerts %+v, want alerted %v", got, c.alerted)
			}
		})
	}
}

func TestE1_ARecordWithTheCutMarkIsMarkedAndAlertedInAWindow_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	f := make([]string, dblog.Columns, dblog.Columns+1)
	f[0] = s.clk.Now().UTC().Format("2006-01-02 15:04:05.000") + " UTC"
	f[1], f[4], f[5], f[6] = "cms_emergency", "[local]", "e.1", "1"
	f[12], f[13] = "00000", "statement: SELECT '"
	var body strings.Builder
	w := csv.NewWriter(&body)
	if err := w.Write(append(f, dblog.CutMark)); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if code := s.call(t, "/dblog", body.String(), true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
	got := s.windows(t)[0]
	if len(got.Commands) != 1 || !got.Commands[0].NotFull {
		t.Fatalf("commands %+v, want one marked", got.Commands)
	}
	alerts := ofKind(s.alerts(t), auditor.AlertCommand)
	if len(alerts) != 1 || len(alerts[0].Lines) != 1 {
		t.Fatalf("alerts %+v, want one with its line", alerts)
	}
}

// An update of a release is not marked and not alerted: what Migrate sends, with every migration of the release.
func TestE1_TheCommandsOfAnUpdateAreNotMarked_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)
	statements := []string{`SET ROLE cms_owner`, `SELECT version, sha256 FROM schema_migrations`}
	names, err := fs.Glob(db.Migrations, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		m, err := fs.ReadFile(db.Migrations, name)
		if err != nil {
			t.Fatal(err)
		}
		statements = append(statements, `begin`, `LOCK TABLE schema_migrations IN SHARE ROW EXCLUSIVE MODE`,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, string(m),
			`INSERT INTO schema_migrations (version, alg, sha256, applied_at) VALUES ($1, 'SHA-256', $2, now())`, `commit`)
	}
	s.byEmergency(t, "m.1", statements...)
	w, err := s.aud.Windows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(w[0].Commands) != len(statements) {
		t.Fatalf("%d commands, want %d", len(w[0].Commands), len(statements))
	}
	for _, c := range w[0].Commands {
		if c.NotFull {
			t.Errorf("marked: %.200s", c.Command)
		}
	}
	s.wantNoAlert(t)
}
