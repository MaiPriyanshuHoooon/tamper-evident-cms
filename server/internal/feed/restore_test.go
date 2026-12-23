package feed_test

// The Auditor server restored from an older backup lacks the newest blocks, while the main server holds good
// receipts for them (FR-AUD-13, installation guide 13). The main server sends them again.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

type restoreSite struct {
	main    mainSide
	aud     *auditor.Auditor
	db      *sql.DB // the Auditor's database, as superuser
	key     *auditor.Key
	clk     *audittest.Clock
	url     string
	cert    audittest.Cert
	kept, n int64 // the Auditor keeps blocks 1 to kept of 1 to n
}

// newRestoreSite has n blocks receipted on both servers.
func newRestoreSite(t *testing.T) *restoreSite {
	t.Helper()
	s := &restoreSite{main: newMain(t, "318/2026", "9/2026", "318/2026", "318/2026", "9/2026"),
		key: audittest.Key(t), cert: audittest.NewCert(t, "auditor"), clk: &audittest.Clock{T: audittest.Time}}
	s.n = audittest.Preamble + 5
	s.kept = audittest.Preamble + 2
	u, admin := audittest.NewDB(t)
	s.db = admin
	audittest.StoreList(t, admin, s.main.chain.PKI.CRL)
	s.aud = auditor.New(dbtest.As(t, u, "cms_auditor"), s.key, s.clk.Now, s.main.chain.PKI.Pool)
	s.url = audittest.ServeTLS(t, s.aud.Handler(), auditor.ServerTLS(s.cert.TLS, s.main.cert.FP)).URL
	send(t, s.sender(t), int(s.n))
	return s
}

func (s *restoreSite) sender(t *testing.T) *feed.Sender {
	t.Helper()
	out, err := feed.New(s.main.app, s.url, feed.ClientTLS(s.main.cert.TLS, s.cert.FP), s.key.Public(), s.clk.Now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// restore puts the Auditor's database back to block kept, an hour later, and runs what the installation guide says.
func (s *restoreSite) restore(t *testing.T) {
	t.Helper()
	s.goBack(t)
	if err := s.aud.Restored(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// goBack puts the Auditor's database back to block kept, an hour later.
func (s *restoreSite) goBack(t *testing.T) {
	t.Helper()
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`DELETE FROM receipts WHERE n > $1`, `DELETE FROM blocks WHERE n > $1`} {
		if _, err := tx.Exec(q, s.kept); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s.clk.T = s.clk.T.Add(time.Hour)
}

// wantOneHold expects one hold, on the whole ledger.
func (s *restoreSite) wantOneHold(t *testing.T) {
	t.Helper()
	holds, err := s.aud.Holds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(holds) != 1 || holds[0].CaseRef != "" || !holds[0].Released.IsZero() {
		t.Fatalf("holds %+v: want the whole ledger held, once", holds)
	}
}

func rows(t *testing.T, conn *sql.DB) string {
	t.Helper()
	var out string
	if err := conn.QueryRow(`SELECT coalesce(string_agg(concat_ws(' ', n, alg, encode(code, 'hex'),
		extract(epoch from received_at), late, encode(sig, 'hex')), E'\n' ORDER BY n), '') FROM receipts`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

// caughtUp: the Auditor holds blocks 1 to blocks, and its receipts are exactly the ones the main server kept.
func (s *restoreSite) caughtUp(t *testing.T, blocks int64) {
	t.Helper()
	if got := count(t, s.db, "blocks"); int64(got) != blocks {
		t.Fatalf("the Auditor holds %d blocks, want %d", got, blocks)
	}
	if theirs, ours := rows(t, s.db), rows(t, s.main.admin); theirs != ours {
		t.Fatalf("the receipts differ\nAuditor:\n%s\nmain:\n%s", theirs, ours)
	}
}

// The new block is held by the whole-ledger hold; the lost ones get back the receipts they had, so that none is
// marked late and no block has two receipts.
func TestRestore_TheLostBlocksAreSentAgain_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newRestoreSite(t)
	before := rows(t, s.main.admin)
	running := s.sender(t)
	send(t, running, 0) // it knows that the Auditor holds everything
	s.restore(t)
	s.main.append(t, "318/2026")

	for range 2 { // and again: nothing changes
		if _, err := running.Send(context.Background()); !errors.Is(err, feed.ErrHeld) {
			t.Fatalf("Send = %v, want the new block held", err)
		}
	}
	s.caughtUp(t, s.n+1)
	s.wantOneHold(t)
	if rows(t, s.main.admin) != before {
		t.Fatal("the main server's receipts changed")
	}
	var late int
	if err := s.db.QueryRow(`SELECT count(*) FROM alerts WHERE kind = 'late'`).Scan(&late); err != nil {
		t.Fatal(err)
	}
	if late != 0 {
		t.Fatalf("%d late alerts for blocks that were on time", late)
	}
}

func TestRestore_WithNoNewBlock_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newRestoreSite(t)
	running := s.sender(t)
	send(t, running, 0)
	s.restore(t)
	if err := running.CatchUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.caughtUp(t, s.n)
}

// The main ledger was rewritten, block and code, where the Auditor lost its blocks. The receipt that goes with the block shows it: the
// block is refused and its number stays free for the right one.
func TestRestore_ABlockThatDiffersFromItsReceiptIsRefused_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newRestoreSite(t)
	s.restore(t)
	var right []byte
	if err := s.main.admin.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, s.kept+1).Scan(&right); err != nil {
		t.Fatal(err)
	}
	e, err := ledger.ParseEnvelope(right)
	if err != nil {
		t.Fatal(err)
	}
	e.SavedAt = e.SavedAt.Add(time.Second)
	other, err := ledger.NewBlock(e)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(other.Envelope, right) {
		t.Fatal("test setup: the block is unchanged")
	}
	var rightCode []byte
	if err := s.main.admin.QueryRow(`SELECT code FROM ledger_blocks WHERE n = $1`, s.kept+1).Scan(&rightCode); err != nil {
		t.Fatal(err)
	}
	write := func(envelope, code []byte) {
		tx, err := s.main.admin.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`UPDATE ledger_blocks SET envelope = $2, code = $3 WHERE n = $1`, s.kept+1, envelope, code); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	write(other.Envelope, other.Code[:]) // the main ledger agrees with itself
	if err := s.sender(t).CatchUp(context.Background()); !errors.Is(err, feed.ErrRefused) {
		t.Fatalf("CatchUp = %v, want the changed block refused", err)
	}
	if got := count(t, s.db, "blocks"); int64(got) != s.kept {
		t.Fatalf("the Auditor holds %d blocks, want %d", got, s.kept)
	}
	write(right, rightCode)
	if err := s.sender(t).CatchUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.caughtUp(t, s.n)
}

func TestRestore_TwoSendersAtOnce_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newRestoreSite(t)
	senders := []*feed.Sender{s.sender(t), s.sender(t)}
	for _, x := range senders {
		send(t, x, 0)
	}
	s.restore(t)
	var wg sync.WaitGroup
	for _, x := range senders {
		wg.Go(func() {
			if err := x.CatchUp(context.Background()); err != nil {
				t.Errorf("CatchUp: %v", err)
			}
		})
	}
	wg.Wait()
	s.caughtUp(t, s.n)
}

// Nobody ran `restored`: the catch-up must not hide that the Auditor went back.
func TestRestore_WithoutTheCommandTheCatchUpHoldsTheLedger_FR_AUD_13(t *testing.T) {
	t.Parallel()
	s := newRestoreSite(t)
	running := s.sender(t)
	send(t, running, 0)
	s.goBack(t)
	if err := running.CatchUp(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.caughtUp(t, s.n)
	s.wantOneHold(t)
	s.main.append(t, "318/2026")
	if _, err := running.Send(context.Background()); !errors.Is(err, feed.ErrHeld) {
		t.Fatalf("Send = %v, want the new block held", err)
	}
}
