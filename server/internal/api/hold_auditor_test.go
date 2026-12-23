package api_test

// Holds that the Auditor keeps, at the addresses that save (F6.11, F6.16; FR-ALR-03, FR-WF-10, FR-AUD-13;
// SDS 3.6 check 7, 7 "Enforce" and "Whole ledger"), with a real Auditor over HTTPS. The interface of the
// Auditor's side is in package auditor (hold_test.go, wholehold_test.go).

import (
	"crypto/x509"
	"database/sql"
	"encoding/pem"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
)

// auditedWorld is a world whose server asks a real Auditor.
type auditedWorld struct {
	*world
	aud    *auditor.Auditor
	sender *feed.Sender
	admin  *sql.DB // the Auditor's database
}

func withAuditor(w *world) auditedWorld {
	t := w.t
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(w.auditor)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auditor.key")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	key, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	u, admin := audittest.NewDB(t)
	audittest.StoreList(t, admin, w.crl)
	clock := &audittest.Clock{T: w.now}
	aud := auditor.New(dbtest.As(t, u, "cms_auditor"), key, clock.Now, w.roots)
	server, main := audittest.NewCert(t, "auditor"), audittest.NewCert(t, "main")
	ts := audittest.ServeTLS(t, aud.Handler(), auditor.ServerTLS(server.TLS, main.FP))
	sender, err := feed.New(w.app, ts.URL, feed.ClientTLS(main.TLS, server.FP), &w.auditor.PublicKey, clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	cfg := w.config()
	cfg.Auditor = sender
	w.serve(cfg)
	return auditedWorld{world: w, aud: aud, sender: sender, admin: admin}
}

// oneAuditor connects the world, for the present test only, to the Auditor that it keeps for as long as it lives.
// Tests that share a world must use it: a second, empty Auditor does not know the blocks that the first has receipted.
func (w *world) oneAuditor() auditedWorld {
	before := w.h
	w.t.Cleanup(func() { w.h = before })
	if w.audited == nil {
		present := w.t
		w.t = w.whole
		a := withAuditor(w)
		w.t = present
		w.audited, w.auditedH = &a, w.h
	}
	w.h = w.auditedH
	// A list that another row has imported is brought to the Auditor too, as the installation guide says.
	rows, err := w.super.Query(`SELECT body FROM revocation_lists`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var der []byte
		if err := rows.Scan(&der); err != nil {
			w.t.Fatal(err)
		}
		audittest.StoreList(w.t, w.audited.admin, der)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return *w.audited
}

func (w auditedWorld) deliver() {
	w.t.Helper()
	if _, err := w.sender.Send(w.ctx); err != nil {
		w.t.Fatalf("Send: %v", err)
	}
}

// holdCase changes a row of the case, lets the Auditor find it and puts the row back.
func (w auditedWorld) holdCase(ref string) {
	w.t.Helper()
	set := func(seal string) {
		tx, err := w.super.Begin()
		if err != nil {
			w.t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`SET LOCAL session_replication_role = replica`); err != nil {
			w.t.Fatal(err)
		}
		if _, err := tx.Exec(`UPDATE items SET seal_no = $2 WHERE case_ref = $1 AND mark = 'M-1'`, ref, seal); err != nil {
			w.t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			w.t.Fatal(err)
		}
	}
	res, err := w.aud.Compare(w.ctx, w.super)
	if err != nil || len(res.Differences) != 0 {
		w.t.Fatalf("before the change: %+v, %v", res.Differences, err)
	}
	set("S-9999")
	if _, err := w.aud.Compare(w.ctx, w.super); err != nil {
		w.t.Fatal(err)
	}
	set(sealOf["M-1"])
}

func (w auditedWorld) restored() {
	w.t.Helper()
	if err := w.aud.Restored(w.ctx); err != nil {
		w.t.Fatalf("Restored: %v", err)
	}
}

func TestActions_AHoldOnTheAuditorRefusesPrepareAndCommit_FR_ALR_03(t *testing.T) {
	a := newWorld(t)
	a.register(caseA, uIO, caseOpts{})
	w := withAuditor(a)
	w.deliver()
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	w.holdCase(caseA)
	n := w.blocks()
	w.wantError(w.commit(uLM, w.sig(uLM, p)), http.StatusConflict, "held", "commit")
	w.wantError(w.tryPrepare(uIO, "comment.added", caseA, comment("x")), http.StatusConflict, "held", "prepare")
	if w.blocks() != n {
		t.Error("a block was saved")
	}
	if !w.timeline(uIO, caseA).OnHold {
		t.Error("the case does not say that it is on hold")
	}
}

func TestReveal_AHeldCaseShowsNoSecret_FR_ALR_03(t *testing.T) {
	a := newWorld(t)
	a.lockedCase()
	w := withAuditor(a)
	w.deliver()
	p := w.prepare(uAN, "secret.revealed", caseA, revealData)
	w.holdCase(caseA)
	n := w.blocks()
	rec := w.reveal(uAN, p)
	w.wantError(rec, http.StatusConflict, "held", "reveal")
	w.noPlaintext(devicePIN)
	if w.blocks() != n {
		t.Error("a block was saved")
	}
}

// SDS 7 "Whole ledger": the commit is refused for everyone, in every place that saves.
func TestActions_AWholeLedgerHoldRefusesEveryPlaceThatSaves_FR_AUD_13(t *testing.T) {
	a := newWorld(t)
	const second = "312/2026"
	a.register(caseA, uIO, caseOpts{})
	a.register(second, uIO2, caseOpts{offence: offenceB})
	a.accept(caseA, "urgent")
	a.accept(second, "urgent")
	w := withAuditor(a)
	w.deliver()

	assignA := w.prepare(uTL, "items.assigned", caseA, assignment(uAN, uAN2))
	assignB := w.prepare(uTL, "items.assigned", second, assignment(uAN, uAN2))
	note := w.prepare(uIO, "comment.added", caseA, comment("x"))
	var letter stored
	w.json(w.upload(uIO, "application/pdf", []byte("the request letter"), nil), &letter, "upload")
	registration := w.prepare(uIO, "case.registered", "313/2026", w.registration(caseOpts{photo: letter.SHA256}))
	w.newOfficer("u-new", "Analyst Bose", auth.Analyst)
	change := w.prepareUser(uSA, propose(uAN2, "Analyst Das", auth.Analyst, nil, false))
	w.restored()
	n := w.blocks()

	w.wantError(w.commit(uTL, w.sig(uTL, assignA), w.sig(uTL, assignB)), http.StatusConflict, "held", "two assignments")
	w.wantError(w.commit(uTL, w.sig(uTL, assignA)), http.StatusConflict, "held", "one assignment")
	w.wantError(w.commit(uIO, w.sig(uIO, note)), http.StatusConflict, "held", "a comment")
	w.wantError(w.commit(uIO, w.sig(uIO, registration)), http.StatusConflict, "held", "a registration")
	w.wantError(w.userCommit(uSA, change, uSA), http.StatusConflict, "held", "a user change")
	w.wantError(w.tryPrepare(uIO, "comment.added", second, comment("y")), http.StatusConflict, "held", "prepare a comment")
	w.wantError(w.tryPrepare(uIO, "case.registered", "314/2026", w.registration(caseOpts{photo: letter.SHA256})),
		http.StatusConflict, "held", "prepare a registration")
	w.wantError(w.tryPrepareUser(uSA, propose("u-new", "Analyst Bose", auth.Analyst, w.chain("u-new"), true)),
		http.StatusConflict, "held", "prepare a new user")
	if w.blocks() != n {
		t.Errorf("%d blocks were saved", w.blocks()-n)
	}
}

// SDS 3.6 check 7: replacing the Lab Manager's or the Auditor's certificate is let through, so that a lost
// token cannot keep the ledger held for good.
func TestUserChange_TheLabManagersCertificateCanBeReplacedUnderAWholeHold_FR_AUD_13(t *testing.T) {
	a := newWorld(t)
	w := withAuditor(a)
	w.deliver()
	w.restored()
	n := w.blocks()
	w.newOfficer("u-new", "Manager Meera K.", auth.LabManager) // the new token
	p := w.prepareUser(uSA, propose(uLM, "Manager Meera K.", auth.LabManager, w.chain("u-new"), true))
	w.userSaved(uSA, p)
	w.userSaved(uAU, w.prepareUser(uAU, confirm(p.ID)))
	w.deliver()
	var receipts int
	if err := w.super.QueryRow(`SELECT count(*) FROM receipts WHERE n > $1`, n).Scan(&receipts); err != nil || receipts != 2 {
		t.Fatalf("%d receipts for the two blocks of the new certificate (%v)", receipts, err)
	}
}
