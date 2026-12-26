package auditor_test

// Finding M1 of the security audit of M9: a maintenance window must not hide what was done in it. Every command
// that is not a statement of a migration of this release is marked and shown first, a DO block of such a command is
// said to be unreadable, and what is left out of the list is counted and alerted.

import (
	"context"
	"encoding/csv"
	"io/fs"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
)

// byEmergency sends the statements as the emergency account's, one session, from Server 1 itself, at the clock's time.
func (s *site) byEmergency(t *testing.T, session string, statements ...string) {
	t.Helper()
	var body strings.Builder
	w := csv.NewWriter(&body)
	for i, q := range statements {
		f := make([]string, 26)
		f[0] = s.clk.Now().UTC().Format("2006-01-02 15:04:05.000") + " UTC"
		f[1], f[4], f[5], f[6] = "cms_emergency", "[local]", session, strconv.Itoa(i+1)
		f[12], f[13] = "00000", "statement: "+q
		if err := w.Write(f); err != nil {
			t.Fatal(err)
		}
	}
	w.Flush()
	if code := s.call(t, "/dblog", body.String(), true); code != http.StatusNoContent {
		t.Fatalf("POST /dblog: %d", code)
	}
}

func TestM1_AWindowHidesNeitherAGrantBehindManyCommandsNorOneInADOBlock_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.aud.LogRules = auditor.LogRules{AuditorAddress: "127.0.0.1"}
	s.clean(t)
	s.openWindow(t)

	migration, err := fs.ReadFile(db.Migrations, "0028_hold_lists.sql")
	if err != nil {
		t.Fatal(err)
	}
	s.byEmergency(t, "m.1", string(migration))
	harmless := slices.Repeat([]string{"SELECT 1"}, 1000)
	s.byEmergency(t, "e.1", harmless...)
	if got := ofKind(s.alerts(t), auditor.AlertLog); len(got) != 1 || !strings.Contains(got[0].Reason, "does not show all") {
		t.Fatalf("alerts %+v, want one that says the list is cut", s.alerts(t))
	}
	s.clk.advance(time.Second)
	s.byEmergency(t, "e.2",
		`GRANT UPDATE, DELETE ON "ledger_blocks" TO cms_app`,
		`ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only`,
		`DO $$ BEGIN EXECUTE 'GRANT TRUNCATE ON receipts TO cms_app'; END $$`,
		`ALTER ROLE cms_app PASSWORD 'ledger_blocks-canary'`,
		// A migration with one byte more is not the migration.
		string(migration)+" ")
	if got := ofKind(s.alerts(t), auditor.AlertLog); len(got) != 1 {
		t.Fatalf("alerts %+v, want the one alert of the window still", got)
	}

	w := s.windows(t)[0]
	if len(w.Commands) != 1000 || w.More != 6 {
		t.Fatalf("%d commands and %d more, want 1000 and 6", len(w.Commands), w.More)
	}
	// Those that name something or cannot be read come first.
	first := w.Commands[:5]
	for i, want := range []struct {
		text       string
		touches    []string
		unreadable bool
	}{
		{"GRANT UPDATE, DELETE ON ? TO cms_app", []string{"cms_app", "ledger_blocks"}, false},
		{"DISABLE TRIGGER", []string{"ledger_blocks"}, false},
		{"DO ?", nil, true},
		{"PASSWORD", []string{"cms_app"}, false},
		{"CREATE TABLE hold_lists", []string{"cms_app", "cms_auditor_ro", "cms_backup", "hold_lists"}, false},
	} {
		c := first[i]
		if c.Migration || !strings.Contains(c.Command, want.text) || c.Unreadable != want.unreadable ||
			!slices.Equal(c.Touches, want.touches) {
			t.Errorf("command %d: %+v, want %+v", i, c, want)
		}
	}
	for _, c := range w.Commands {
		if strings.Contains(c.Command, "canary") || slices.Contains(c.Touches, "ledger_blocks-canary") {
			t.Fatalf("a secret is kept: %+v", c)
		}
		if c.Migration {
			t.Fatalf("the migration is shown before what is not one: %+v", c)
		}
	}
	var migrations int
	if err := s.admin.QueryRow(`SELECT count(*) FROM db_log WHERE migration`).Scan(&migrations); err != nil || migrations != 1 {
		t.Fatalf("%d lines marked as a migration's (%v), want 1", migrations, err)
	}
	if _, err := s.aud.Windows(context.Background()); err != nil {
		t.Fatal(err)
	}
}
