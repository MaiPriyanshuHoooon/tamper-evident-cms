package auditor_test

// Finding E2 of the security audit of the whole system, end to end: a function made inside an agreed window, which
// can later switch a trigger off and on again, is named by the next comparison and by the check that cms-server
// makes when it starts.

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
)

func TestE2_AFunctionMadeInAWindowIsNamedAfterIt_FR_AUD_10(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.clean(t)
	s.openWindow(t)
	if _, err := s.main.Exec(`CREATE FUNCTION public.repair() RETURNS void LANGUAGE plpgsql SECURITY DEFINER AS
		$$ BEGIN ALTER TABLE ledger_blocks DISABLE TRIGGER ledger_blocks_add_only; END $$;
		ALTER FUNCTION public.repair() OWNER TO cms_owner; GRANT EXECUTE ON FUNCTION public.repair() TO cms_app`); err != nil {
		t.Fatal(err)
	}
	s.clk.advance(2 * time.Hour)
	s.end(t)
	res := s.compare(t)
	if len(res.Differences) != 1 || !strings.Contains(res.Differences[0].Found, "repair()") {
		t.Fatalf("differences %+v, want one that names the function", res.Differences)
	}
	s.wantHeld(t, "")
	s.check(t)
	if w := s.windows(t)[0]; !w.Matched.IsZero() {
		t.Fatalf("window %+v, closed although the function stands", w)
	}
	app := dbtest.As(t, s.murl, "cms_app")
	err := db.CheckProtected(context.Background(), app, db.MainAddOnly, true)
	if err == nil || !strings.Contains(err.Error(), "the database: the function repair()") {
		t.Fatalf("the check at the start = %v", err)
	}
	gaps, err := db.Unprotected(context.Background(), app, db.MainAddOnly, true)
	if err != nil || !slices.ContainsFunc(gaps, func(g db.Gap) bool { return g.Table == db.WholeDatabase }) {
		t.Fatalf("gaps %+v (%v)", gaps, err)
	}
}
