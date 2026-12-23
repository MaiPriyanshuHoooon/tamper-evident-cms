package workflow_test

// RULES UNDER TEST: the main server's side of the holds that the Auditor keeps (F6.11, F6.12; FR-ALR-03,
// FR-ALR-04, FR-WF-10; SDS 3.6, 7, 11), with a real Auditor over HTTPS.
//
// THE INTERFACE UNDER TEST (the Auditor's side is in package auditor: hold_test.go, release_test.go):
//
//	Guard.Apply, CheckDownload, Open    ask the Auditor for EVERY action; a case or ledger that the Auditor
//	                                    holds is ErrHeld, whatever the main database says, and also while the
//	                                    Auditor cannot be reached afterwards
//	(Guard).SyncHolds(ctx) (int, error) fetches the Auditor's system blocks (hold.placed, incident.restored,
//	                                    hold.released), checks them and saves them; the number saved
//	(*feed.Sender).Incidents(ctx)       the incidents whose hold lasts: []feed.Incident{Alert int64;
//	                                    CaseRef string; Since time.Time; Content []byte}. Content is the
//	                                    release to sign, empty until the Auditor has signed it
//	(*feed.Sender).SignRelease(ctx, content, ledger.Signature)  the Lab Manager's signature
//
// Rebuild checks the incident.restored and hold.released blocks as every other block.

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/workflow"
)

// watched is a guarded world with a handle on its Auditor, for what is done on the Auditor's screens.
type watched struct {
	guarded
	aud *auditor.Auditor
}

func watchOver(t *testing.T, h guarded) watched {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(h.key)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "auditor.key")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	k, err := auditor.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return watched{guarded: h, aud: auditor.New(h.audit, k, h.clock.Now, pki().pool)}
}

func (w watched) compare() {
	w.t.Helper()
	if _, err := w.aud.Compare(w.ctx, w.super); err != nil {
		w.t.Fatalf("Compare: %v", err)
	}
}

func (w watched) fullCheck() {
	w.t.Helper()
	res, err := w.aud.Check(w.ctx, w.super)
	if err != nil || len(res.Differences) != 0 {
		w.t.Fatalf("full check: %+v, %v", res.Differences, err)
	}
}

func (w watched) auditorHolds(ref string) bool {
	w.t.Helper()
	holds, err := w.aud.Holds(w.ctx)
	if err != nil {
		w.t.Fatalf("Holds: %v", err)
	}
	for _, h := range holds {
		if h.CaseRef == ref && h.Released.IsZero() {
			return true
		}
	}
	return false
}

const changedSeal = `UPDATE items SET seal_no = $2 WHERE case_ref = $1 AND mark = 'M-1'`

// hold changes a row of the case, lets the Auditor find it, and puts the row back, as somebody who wants
// the main server to hide the hold would. Every block is receipted before.
func (w watched) hold(ref string) (alert int64) {
	w.t.Helper()
	var seal string
	if err := w.super.QueryRow(`SELECT seal_no FROM items WHERE case_ref = $1 AND mark = 'M-1'`, ref).Scan(&seal); err != nil {
		w.t.Fatal(err)
	}
	w.tamper(changedSeal, ref, "S-9999")
	w.compare()
	w.tamper(changedSeal, ref, seal)
	if !w.auditorHolds(ref) {
		w.t.Fatalf("the Auditor does not hold case %s", ref)
	}
	holds, err := w.aud.Holds(w.ctx)
	if err != nil {
		w.t.Fatal(err)
	}
	return holds[len(holds)-1].Alert
}

func (w watched) comment(ref, text string) error {
	_, err := w.g.Apply(w.ctx, w.signedIn(sess(w.t, io, ref, "comment.added", comment(text)), *w.at), *w.at)
	return err
}

func (w watched) refusedHeld(ref string) {
	w.t.Helper()
	n := w.countBlocks()
	if err := w.comment(ref, "x"); !errors.Is(err, workflow.ErrHeld) {
		w.t.Fatalf("comment on the held case %s = %v, want ErrHeld", ref, err)
	}
	if w.countBlocks() != n {
		w.t.Fatal("a refused action saved a block")
	}
}

func (w watched) sync(want int) {
	w.t.Helper()
	got, err := w.g.SyncHolds(w.ctx)
	if err != nil || got != want {
		w.t.Fatalf("SyncHolds = %d, %v; want %d", got, err, want)
	}
}

func (w watched) receipted(n int64) bool {
	w.t.Helper()
	var c int
	if err := w.super.QueryRow(`SELECT count(*) FROM receipts WHERE n = $1`, n).Scan(&c); err != nil {
		w.t.Fatal(err)
	}
	return c == 1
}

// signRelease records the incident and takes both officers to the point where the Lab Manager signs.
func (w watched) signRelease(alert int64) (content []byte) {
	w.t.Helper()
	w.fullCheck()
	err := w.aud.RecordIncident(w.ctx, alert, au.ID, auditor.Record{Account: "cms_owner", Session: "4711",
		Cause: "A seal number was changed.", Restoration: "Put back from the Auditor's copy."})
	if err != nil {
		w.t.Fatalf("RecordIncident: %v", err)
	}
	content, err = w.aud.Prepare(w.ctx, alert, "hold.released", au.ID)
	if err != nil {
		w.t.Fatalf("Prepare: %v", err)
	}
	if err := w.aud.Sign(w.ctx, content, sign(w.t, au.Cert, au.ID, content)); err != nil {
		w.t.Fatalf("the Auditor's signature: %v", err)
	}
	return content
}

func (w watched) incidents() []feed.Incident {
	w.t.Helper()
	got, err := w.sender.Incidents(w.ctx)
	if err != nil {
		w.t.Fatalf("Incidents: %v", err)
	}
	return got
}

func (w watched) labManagerSigns(content []byte) error {
	return w.sender.SignRelease(w.ctx, content, sign(w.t, lm.Cert, lm.ID, content))
}

func TestGuard_AHeldCaseRefusesEveryActionOnTheAuditorsAnswer_FR_ALR_03(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.hold(recvA)
	// The main database is honest again and holds no hold block; only the Auditor's answer says so.
	w.refusedHeld(recvA)
	w.noRelease(workflow.ErrHeld)
	if got := w.open(); !got.Held {
		t.Fatalf("Open = %+v, want Held", got)
	}
}

func TestGuard_AHeldCaseRefusesDownloads_FR_ALR_03(t *testing.T) {
	w := watchOver(t, releasedCase(t))
	if err := w.g.CheckDownload(w.ctx, recvA); err != nil {
		t.Fatalf("download before the hold: %v", err)
	}
	w.hold(recvA)
	if err := w.g.CheckDownload(w.ctx, recvA); !errors.Is(err, workflow.ErrHeld) {
		t.Fatalf("download of a held case = %v, want ErrHeld", err)
	}
}

// SDS 7: each answer carries the Auditor's signed list of holds; the main server keeps the last one and goes
// on refusing those cases, also those that it has not asked about, and after a restart.
func TestGuard_AHeldCaseStaysRefusedWhenTheAuditorCannotBeReached_FR_ALR_03(t *testing.T) {
	h := releasable(t)
	h.ready(recvB, an, an)
	h.deliver()
	w := watchOver(t, h)
	w.hold(recvA)
	if err := w.comment(recvB, "another case goes on"); err != nil {
		t.Fatalf("comment on the other case: %v", err)
	}
	w.network(true)
	w.refusedHeld(recvA)
	restarted := w.g
	restarted.Auditor = feed.Offline(&w.key.PublicKey)
	if _, err := restarted.Apply(w.ctx, sess(t, io, recvA, "comment.added", comment("y")), *w.at); !errors.Is(err, workflow.ErrHeld) {
		t.Fatalf("after a restart with no Auditor: %v, want ErrHeld", err)
	}
	if err := w.comment(recvB, "still goes on"); err != nil {
		t.Fatalf("an action that needs no Auditor on a case that is not held: %v", err)
	}
}

// A report from the main server (POST /checks) places no hold: a thief of its certificate, or a fault in its
// own database, cannot stop a case by saying so. The Auditor holds on what it compares itself.
func TestReportCase_PlacesNoHold_FR_ALR_01(t *testing.T) {
	w := watchOver(t, releasable(t))
	if err := w.sender.ReportCase(w.ctx, recvA); err != nil {
		t.Fatal(err)
	}
	w.compare()
	if w.auditorHolds(recvA) || w.auditorHolds("") {
		t.Fatal("a report of the main server placed a hold")
	}
}

// A block of a held case that gets no receipt must not stop the blocks behind it (SDS 3.6 check 7).
func TestSend_ABlockOfAHeldCaseDoesNotStopTheOthers_FR_ALR_03(t *testing.T) {
	h := releasable(t)
	h.ready(recvB, an, an)
	h.deliver()
	w := watchOver(t, h)
	alert := w.hold(recvA)
	queued := w.mustApply(sess(t, io, recvA, "comment.added", comment("saved past the guard")))
	after := w.mustApply(sess(t, io, recvB, "comment.added", comment("behind it")))
	_, _ = w.sender.Send(w.ctx) // the refusal of the held block may be reported
	if w.receipted(queued.N) || !w.receipted(after.N) {
		t.Fatalf("receipted: held block %v, the one behind it %v; want false, true", w.receipted(queued.N), w.receipted(after.N))
	}
	content := w.signRelease(alert)
	if err := w.labManagerSigns(content); err != nil {
		t.Fatalf("SignRelease: %v", err)
	}
	w.sync(2) // hold.placed and hold.released
	w.deliver()
	if !w.receipted(queued.N) {
		t.Fatal("the held block has no receipt after the release")
	}
}

func TestSyncHolds_SavesTheAuditorsHoldOnceAfterTheRestore_FR_ALR_03(t *testing.T) {
	w := watchOver(t, releasable(t))
	var seal string
	if err := w.super.QueryRow(`SELECT seal_no FROM items WHERE case_ref = $1 AND mark = 'M-1'`, recvA).Scan(&seal); err != nil {
		t.Fatal(err)
	}
	w.tamper(changedSeal, recvA, "S-9999")
	w.compare()
	w.sync(0) // hold.placed is added after the restore
	w.tamper(changedSeal, recvA, seal)
	w.fullCheck()

	n := w.countBlocks()
	w.network(true)
	if _, err := w.g.SyncHolds(w.ctx); err == nil || w.countBlocks() != n {
		t.Fatalf("SyncHolds with the connection cut: %v, %d new blocks", err, w.countBlocks()-n)
	}
	w.network(false)
	w.sync(1)
	w.sync(0)
	b := w.lastBlock()
	en, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := ledger.ReadContent(en.Content)
	if err != nil || c != recvA || len(en.Signatures) != 1 {
		t.Fatalf("block %s (%v)", en.Content, err)
	}
	sum := sha256.Sum256(en.Content)
	sig, err := base64.StdEncoding.DecodeString(en.Signatures[0].Sig)
	if err != nil || !ecdsa.VerifyASN1(&w.key.PublicKey, sum[:], sig) {
		t.Fatal("hold.placed is not signed with the Auditor server's key")
	}
	held, err := workflow.Held(w.ctx, w.app)
	if err != nil || !held[recvA] {
		t.Fatalf("Held = %v, %v; want case %s", held, err, recvA)
	}
	w.deliver() // the Auditor takes its own block back
}

// MVP scenario steps 9 and 10: restore, then the Auditor signs and the case is still on hold, then the Lab
// Manager signs and it is released, as one new block; and work goes on.
func TestRelease_ThroughTheMainServer_FR_ALR_04(t *testing.T) {
	w := watchOver(t, releasable(t))
	alert := w.hold(recvA)
	if got := w.incidents(); len(got) != 1 || got[0].Alert != alert || got[0].CaseRef != recvA || len(got[0].Content) != 0 {
		t.Fatalf("Incidents = %+v, want one of case %s with nothing to sign yet", got, recvA)
	}
	content := w.signRelease(alert)
	if got := w.incidents(); len(got) != 1 || string(got[0].Content) != string(content) {
		t.Fatalf("Incidents = %+v, want the content that the Auditor signed", got)
	}
	w.sync(1) // hold.placed
	w.deliver()
	w.refusedHeld(recvA) // one signature

	w.network(true)
	if err := w.labManagerSigns(content); !errors.Is(err, feed.ErrNoAnswer) {
		t.Fatalf("SignRelease with the connection cut = %v, want ErrNoAnswer", err)
	}
	w.network(false)
	w.refusedHeld(recvA)
	if err := w.sender.SignRelease(w.ctx, content, sign(t, io.Cert, io.ID, content)); !errors.Is(err, feed.ErrRefused) {
		t.Fatalf("SignRelease by an IO = %v, want ErrRefused", err)
	}
	if err := w.labManagerSigns(content); err != nil {
		t.Fatalf("SignRelease: %v", err)
	}
	_ = w.labManagerSigns(content) // the answer was lost and the request is sent again
	w.refusedHeld(recvA)           // the hold ends when the Auditor has the block
	n := w.countBlocks()
	w.sync(1)
	w.sync(0)
	if w.countBlocks() != n+1 {
		t.Fatalf("%d blocks for the release, want one", w.countBlocks()-n)
	}
	en, err := ledger.ParseEnvelope(w.lastBlock().Envelope)
	if err != nil || len(en.Signatures) != 2 || en.Signatures[0].By != au.ID || en.Signatures[1].By != lm.ID {
		t.Fatalf("release block %+v (%v)", en, err)
	}
	w.deliver()
	if got := w.open(); got.Held || len(got.Awaiting) != 0 {
		t.Fatalf("Open = %+v, want released and receipted", got)
	}
	if err := w.comment(recvA, "after the release"); err != nil {
		t.Fatalf("comment after the release: %v", err)
	}
	if len(w.incidents()) != 0 {
		t.Fatal("the incident still waits")
	}
}

// cms_app can write a block that only looks like the Auditor's. It holds nothing, lifts nothing and is found.
func TestOpen_AHoldBlockWrittenByTheMainServerIsNotTaken_FR_ALR_03(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.place(recvA)
	w.deliverMayFail()
	if w.auditorHolds(recvA) {
		t.Fatal("the Auditor took a hold that it did not place")
	}
	w.failsOpen()
	w.compare()
	if !w.auditorHolds("") {
		t.Fatal("a block that the Auditor refuses, at the end of the ledger, does not hold the whole ledger")
	}
}

func TestGuard_AReleaseBlockWrittenByTheMainServerLiftsNothing_FR_ALR_04(t *testing.T) {
	w := watchOver(t, releasable(t))
	w.hold(recvA)
	w.env.release(recvA) // two real signatures over bytes that the Auditor did not prepare
	w.deliverMayFail()
	n := w.countBlocks()
	err := w.comment(recvA, "x")
	if !errors.Is(err, workflow.ErrHeld) && !errors.Is(err, workflow.ErrCheckFailed) {
		t.Fatalf("comment = %v, want ErrHeld or ErrCheckFailed", err)
	}
	if w.countBlocks() != n || !w.auditorHolds(recvA) {
		t.Fatal("the forged release lifted the hold")
	}
}

// D-52: a receipt written by hand keeps the case from opening for good. The Auditor reports it, the emergency
// account removes it in the restore, and after the release the true receipt is stored.
func TestRelease_AFalseReceiptIsRemovedByTheRestoreAndTheCaseOpensAgain_FR_ALR_04(t *testing.T) {
	w := watchOver(t, releasable(t))
	b := w.mustApply(sess(t, io, recvA, "comment.added", comment("not sent yet")))
	w.tamper(`INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, 'SHA-256', $2, $3, $4, false)`,
		b.N, b.Code[:], *w.at, []byte("false"))
	if _, err := w.g.Open(w.ctx, recvA); !errors.Is(err, workflow.ErrCheckFailed) {
		t.Fatalf("Open with a false receipt = %v, want ErrCheckFailed", err)
	}
	w.compare()
	if !w.auditorHolds(recvA) {
		t.Fatal("the Auditor does not hold the case with the false receipt")
	}
	holds, err := w.aud.Holds(w.ctx)
	if err != nil {
		t.Fatal(err)
	}
	w.noReceipt(b.N)
	_, _ = w.sender.Send(w.ctx)
	content := w.signRelease(holds[0].Alert)
	if err := w.labManagerSigns(content); err != nil {
		t.Fatalf("SignRelease: %v", err)
	}
	w.sync(2)
	w.deliver()
	if got := w.open(); got.Held || len(got.Awaiting) != 0 {
		t.Fatalf("Open after the restore and release = %+v", got)
	}
}

// Rebuild checks a release and a restore as every other block (M4 review, "For F6.11").
func TestRebuild_ChecksRoleAndSignatureOfARestoreAndARelease_FR_ALR_04(t *testing.T) {
	at := func(a actor, action string, when time.Time) []byte {
		id, err := ledger.NewID()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := ledger.Content{Action: action, Actor: a.ID, Case: recvA, Data: map[string]any{"alert_no": "A-0001"},
			ID: id, Role: string(a.Role), Time: when}.Bytes()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	signedBy := func(content []byte, signers ...actor) ledger.Signed {
		s := ledger.Signed{Content: content}
		for _, a := range signers {
			s.Signatures = append(s.Signatures, sign(t, a.Cert, a.ID, content))
		}
		return s
	}
	otherBytes := func() ledger.Signed {
		s := signedBy(at(au, "hold.released", now), au, lm)
		s.Signatures[1] = sign(t, lm.Cert, lm.ID, []byte("other bytes"))
		return s
	}
	for _, tc := range []struct {
		name   string
		block  func() ledger.Signed
		accept bool
	}{
		{"release by Auditor and Lab Manager", func() ledger.Signed { return signedBy(at(au, "hold.released", now), au, lm) }, true},
		{"release signed a day before it was saved", func() ledger.Signed {
			return signedBy(at(au, "hold.released", now.Add(-24*time.Hour)), au, lm)
		}, true},
		{"release by two officers who may not", func() ledger.Signed { return signedBy(at(io, "hold.released", now), io, tl) }, false},
		{"release by the Auditor and an analyst", func() ledger.Signed { return signedBy(at(au, "hold.released", now), au, an) }, false},
		{"release signature over other bytes", otherBytes, false},
		{"release signed after it was saved", func() ledger.Signed {
			return signedBy(at(au, "hold.released", now.Add(5*time.Minute)), au, lm)
		}, false},
		{"restore by the Lab Manager", func() ledger.Signed { return signedBy(at(lm, "incident.restored", now), lm) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.ready(recvA, an, an)
			e.place(recvA)
			e.seedAssigned(tc.block())
			e.dropRows()
			err := e.rebuild()
			if tc.accept && err != nil {
				t.Fatalf("Rebuild: %v", err)
			}
			if !tc.accept && err == nil {
				t.Fatal("Rebuild accepted the block")
			}
		})
	}
}

func (w watched) deliverMayFail() {
	_, _ = w.sender.Send(context.Background()) // the Auditor refuses the block
}
