package erasuretest

// FR-RET-02, FR-LOG-01 (M11 audit S4): a run that is stopped after its last file, before its entry is written, must
// not be without a trace. An entry "started" is stored before the first removal, and nothing is removed without it.

import (
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
)

// entries counts the queued audit events of the erasure of the case with the result.
func entries(t *testing.T, s *courttest.Site, ref, result string) (n int) {
	t.Helper()
	if err := s.Super.QueryRow(`SELECT count(*) FROM audit_queue WHERE convert_from(event, 'UTF8')::jsonb
		@> jsonb_build_object('action', 'case.erase', 'target', $1::text, 'result', $2::text)`, ref, result).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestErase_AnEntryIsStoredBeforeTheFirstRemoval_FR_RET_02_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	// The database refuses to note a file as erased, which is the first step of a removal, while either case has no
	// entry "started".
	if _, err := s.Super.Exec(`CREATE FUNCTION started_first() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER AS $$
		BEGIN
			IF (SELECT count(*) FROM audit_queue WHERE convert_from(event, 'UTF8')::jsonb
				@> '{"action": "case.erase", "result": "started"}') < 2 THEN
				RAISE EXCEPTION 'a removal before its entry';
			END IF;
			RETURN NEW;
		END $$;
		CREATE TRIGGER started_first BEFORE INSERT ON erased_files FOR EACH ROW EXECUTE FUNCTION started_first()`); err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); err != nil {
		t.Fatal(err)
	}
	wantLeft(t, s.Dir, nil, "both erased")
	// A run that finds nothing left to remove starts nothing.
	if err := erase(s, ""); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{caseA, caseB} {
		if started, ok := entries(t, s, ref, "started"), entries(t, s, ref, "ok"); started != 1 || ok != 1 {
			t.Errorf("case %s: %d entries started and %d ok, want 1 and 1", ref, started, ok)
		}
	}
}

func TestErase_RemovesNothingWhenTheEntryCannotBeStored_FR_RET_02_FR_LOG_01(t *testing.T) {
	t.Parallel()
	s := erasedBoth(t)
	if _, err := s.Super.Exec(`REVOKE INSERT ON audit_queue FROM cms_app`); err != nil {
		t.Fatal(err)
	}
	if err := erase(s, ""); err == nil {
		t.Error("the run reported success")
	}
	wantLeft(t, s.Dir, courttest.Erased, "without an entry")
}
