package cases_test

// M4 review fixes (docs/08-reviews/M4-workflow.md S5, S10; D-29): the 11-minute rule for a registration (SDS 3.6) and the
// characters of a seal number.

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/cases"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

func regSignedAt(t *testing.T, caseRef string, at time.Time) ledger.Signed {
	t.Helper()
	c := regContent(io1, caseRef, regData())
	c.Time = at
	return signedBy(t, c, io1.Cert, io1.ID)
}

func TestRegister_SignedTimeMoreThanElevenMinutesFromSavingIsRefused_FR_CASE_03(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	limit := 11 * time.Minute
	e.refused("signed 11 minutes and a second before saving", regSignedAt(t, "311/2026", now.Add(-limit-time.Second)))
	e.refused("signed 11 minutes and a second after saving", regSignedAt(t, "311/2026", now.Add(limit+time.Second)))
	for ref, at := range map[string]time.Time{"311/2026": now.Add(-limit), "312/2026": now.Add(time.Minute)} {
		if _, err := e.register(regSignedAt(t, ref, at)); err != nil {
			t.Errorf("at the limit, 11 minutes before or 60 seconds after (%s): %v", at, err)
		}
	}
}

func TestRebuild_RefusesAStaleRegistration_FR_LED_04(t *testing.T) {
	e := newEnv(t)
	e.storeFiles()
	accept := func(context.Context, *sql.Tx, ledger.Block) error { return nil }
	if _, err := ledger.AppendChecked(e.ctx, e.app, regSignedAt(t, "311/2026", now.Add(-time.Hour)), now, accept); err != nil {
		t.Fatal(err)
	}
	if err := workflow.Rebuild(e.ctx, e.app, pki().pool, e.lists); !errors.Is(err, cases.ErrRefused) {
		t.Fatalf("Rebuild: err = %v, want ErrRefused", err)
	}
	if got := e.state(); got[1] != 0 || got[2] != 0 || got[3] != 0 {
		t.Fatalf("a refused rebuild wrote rows: blocks, cases, case_files, items = %v", got)
	}
}

func TestParseItems_SealNumberHasOnlyLettersDigitsAndFewMarks_FR_ITEM_02(t *testing.T) {
	for _, seal := range []string{"S-1001", "ab/20.0_1-Z", "7"} {
		it := itemObj("M-1", "mobile")
		it["seal_no"] = seal
		if _, err := parseOne(t, it); err != nil {
			t.Errorf("%q refused: %v", seal, err)
		}
	}
	for _, seal := range []string{"S 1001", " S-1001", "S-1001 ", "S#1001", "S:1001", `S\1001`, "S,1001", "S(1001)"} {
		it := itemObj("M-1", "mobile")
		it["seal_no"] = seal
		if _, err := parseOne(t, it); !errors.Is(err, cases.ErrInvalid) {
			t.Errorf("%q: err = %v, want ErrInvalid", seal, err)
		}
	}
}
