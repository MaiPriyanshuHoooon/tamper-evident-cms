package auditor_test

// A receipt with the Auditor's own signature for a block that it lacks proves that it went back to an older state,
// also when nobody ran `cms-auditor restored` (FR-AUD-13).

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// keepReceipts gives the main database the receipts of the Auditor, as the block feed does.
func (s *site) keepReceipts(t *testing.T) {
	t.Helper()
	rows, err := s.admin.Query(`SELECT n, alg, code, received_at, sig, late FROM receipts ORDER BY n`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r ledger.Receipt
		var code []byte
		if err := rows.Scan(&r.N, &r.Alg, &code, &r.Time, &r.Sig, &r.Late); err != nil {
			t.Fatal(err)
		}
		if _, err := s.main.Exec(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, $2, $3, $4, $5, $6)`,
			r.N, r.Alg, code, r.Time, r.Sig, r.Late); err != nil {
			t.Fatal(err)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}

// goBack removes the newest blocks of the Auditor's database, as an older backup lacks them.
func (s *site) goBack(t *testing.T, lost int) {
	t.Helper()
	asReplica(t, s.admin, func(tx *sql.Tx) {
		for _, q := range []string{`DELETE FROM receipts WHERE n > $1`, `DELETE FROM blocks WHERE n > $1`} {
			if _, err := tx.Exec(q, len(s.c.Blocks)-lost); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestWentBack_HoldsTheWholeLedgerAtTheSecondComparison_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	s.clean(t)
	s.clean(t)
	s.wantHeld(t)
	s.goBack(t, 3)
	s.clean(t) // once: the block may be just arriving
	s.wantHeld(t)
	s.clean(t)
	alert := s.wholeHeld(t)
	if got := ofKind(s.alerts(t), "restored"); len(got) != 1 || got[0].No != alert {
		t.Fatalf("alerts %+v: want the one of the hold, of kind restored", s.alerts(t))
	}
	s.clean(t)
	s.wantHeld(t, "")
}

func TestWentBack_ABlockThatArrivesBetweenTwoComparisonsHoldsNothing_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	s.goBack(t, 1)
	s.clean(t)
	if err := s.send(t, s.c.Blocks[len(s.c.Blocks)-1]); err != nil {
		t.Fatal(err)
	}
	s.clean(t)
	s.wantHeld(t)
}

// ADR-034: the release of the whole ledger names a number of blocks. It is not prepared while the main server
// holds records that this server lacks, or it would name too few.
func TestWentBack_NoReleaseIsPreparedBeforeTheLostBlocksArrive_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	s.keepReceipts(t)
	s.clean(t)
	s.goBack(t, 1)
	s.clean(t)
	s.clean(t)
	alert := s.wholeHeld(t)
	s.check(t)
	s.writeRecord(t, alert)
	if _, err := s.aud.Prepare(context.Background(), alert, "hold.released", audittest.AU.ID); !errors.Is(err, auditor.ErrRefused) ||
		!strings.Contains(err.Error(), "not arrived") {
		t.Fatalf("Prepare before the lost block arrived = %v, want a refusal that says so", err)
	}
	if err := s.send(t, s.c.Blocks[len(s.c.Blocks)-1]); err != nil && !errors.Is(err, auditor.ErrHeld) {
		t.Fatal(err)
	}
	s.clean(t)
	s.prepare(t, alert, "hold.released")
}
