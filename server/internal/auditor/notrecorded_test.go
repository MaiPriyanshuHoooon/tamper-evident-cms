package auditor_test

// Finding C3 of the code review of the whole system: a command kept before the marks were (0393) was never judged,
// so it is said to be not recorded and not "not a migration".

import (
	"database/sql"
	"testing"
)

func TestC3_ACommandKeptBeforeTheMarksIsNotRecorded_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	s.byEmergency(t, "e.1", "SELECT 1", "SELECT 2")
	for _, c := range s.windows(t)[0].Commands {
		if c.NotRecorded {
			t.Fatalf("a command that was judged: %+v", c)
		}
	}
	// As a line that the columns were added to: no value, and no default gives one.
	asReplica(t, s.admin, func(tx *sql.Tx) {
		if _, err := tx.Exec(`UPDATE public.db_log SET judged = NULL WHERE line = 1`); err != nil {
			t.Fatal(err)
		}
	})
	got := s.windows(t)[0].Commands
	if len(got) != 2 || !got[0].NotRecorded || got[1].NotRecorded {
		t.Fatalf("commands %+v, want the first as not recorded", got)
	}
}
