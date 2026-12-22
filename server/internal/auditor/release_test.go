package auditor_test

// F6.12: the incident record and the release by two signatures (FR-ALR-04; SDS 7, 10.3, 11; ADR-013).
//
// THE INTERFACE UNDER TEST (with hold_test.go):
//
//	type Incident struct{ Alert int64; CaseRef string; Began time.Time; Differences []Difference;
//	                      Account, Session, Cause, Restoration string }
//	(*Auditor).Incident(ctx, alert)                     what was found, and what was written about it
//	type Record struct{ Account, Session, Cause, Restoration string }
//	(*Auditor).RecordIncident(ctx, alert, by, Record)   by: an active Auditor; Cause and Restoration required
//	(*Auditor).Prepare(ctx, alert, action, by) ([]byte, error)
//	                                                    the content to sign, made by the Auditor:
//	                                                    action "incident.restored" or "hold.released"
//	(*Auditor).Sign(ctx, content, ledger.Signature)     one signature over prepared content. A release: the
//	                                                    Auditor first, then the Lab Manager
//	(*Auditor).SystemBlocks(ctx) ([]ledger.Signed, error)
//	                                                    what the main server must save and has not yet sent back:
//	                                                    hold.placed (signed with the Auditor server's key),
//	                                                    incident.restored, hold.released
//
// A release needs: the record, a full check since the restore that matches, and both signatures. The hold ends
// when the Auditor receives the release block.

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

var record = auditor.Record{Account: "cms_owner", Session: "4711",
	Cause: "A seal number was changed directly in the database.", Restoration: "The row was put back from the Auditor's copy."}

// heldCase is the ordinary ledger with case A on hold for a changed seal number. restore puts the main
// database back.
func heldCase(t *testing.T) (s *site, alert int64, restore func()) {
	t.Helper()
	s = newSite(t)
	restore = s.backup(t)
	s.tamper(t, changeSeal, caseA)
	s.compare(t)
	s.wantHeld(t, caseA)
	return s, s.holds(t)[0].Alert, restore
}

// ready is a held case that only the two signatures can release.
func ready(t *testing.T) (*site, int64) {
	t.Helper()
	s, alert, restore := heldCase(t)
	restore()
	s.clean(t)
	s.check(t)
	s.writeRecord(t, alert)
	return s, alert
}

func (s *site) writeRecord(t *testing.T, alert int64) {
	t.Helper()
	if err := s.aud.RecordIncident(context.Background(), alert, audittest.AU.ID, record); err != nil {
		t.Fatalf("RecordIncident: %v", err)
	}
}

func (s *site) prepare(t *testing.T, alert int64, action string) []byte {
	t.Helper()
	content, err := s.aud.Prepare(context.Background(), alert, action, audittest.AU.ID)
	if err != nil {
		t.Fatalf("Prepare %s: %v", action, err)
	}
	return content
}

func (s *site) sign(content []byte, by audittest.Actor) error {
	return s.aud.Sign(context.Background(), content, s.pki.Sign(by.Cert, by.ID, content))
}

func (s *site) signed(t *testing.T, content []byte, by ...audittest.Actor) {
	t.Helper()
	for _, a := range by {
		if err := s.sign(content, a); err != nil {
			t.Fatalf("Sign by %s: %v", a.ID, err)
		}
	}
}

func (s *site) system(t *testing.T) []ledger.Signed {
	t.Helper()
	got, err := s.aud.SystemBlocks(context.Background())
	if err != nil {
		t.Fatalf("SystemBlocks: %v", err)
	}
	return got
}

func actionOf(t *testing.T, content []byte) string {
	t.Helper()
	var v struct{ Action string }
	if err := json.Unmarshal(content, &v); err != nil {
		t.Fatal(err)
	}
	return v.Action
}

// find is the waiting system block of the action, or nil.
func (s *site) find(t *testing.T, action string) *ledger.Signed {
	t.Helper()
	for _, b := range s.system(t) {
		if actionOf(t, b.Content) == action {
			return &b
		}
	}
	return nil
}

// deliver does what the main server does: saves each waiting system block as its next block and sends it.
func (s *site) deliverSystem(t *testing.T) {
	t.Helper()
	for _, signed := range s.system(t) {
		s.c.At = s.clk.Now()
		b := s.c.Push(signed)
		insertMainBlock(t, s.main, b)
		if err := s.send(t, b); err != nil {
			t.Fatalf("Receive of %s: %v", actionOf(t, signed.Content), err)
		}
	}
}

// release signs a prepared release by both officers and lets the block reach the Auditor.
func (s *site) release(t *testing.T, alert int64) []byte {
	t.Helper()
	content := s.prepare(t, alert, "hold.released")
	s.signed(t, content, audittest.AU, audittest.LM)
	s.deliverSystem(t)
	return content
}

// holdsValue tells whether any value in the content is want, at any depth and under any key.
func holdsValue(t *testing.T, content []byte, want any) bool {
	t.Helper()
	var v any
	if err := json.Unmarshal(content, &v); err != nil {
		t.Fatal(err)
	}
	var walk func(x any) bool
	walk = func(x any) bool {
		switch x := x.(type) {
		case map[string]any:
			for _, e := range x {
				if walk(e) {
					return true
				}
			}
		case []any:
			return slices.ContainsFunc(x, walk)
		case string:
			return x == fmt.Sprint(want)
		case float64:
			return fmt.Sprint(int64(x)) == fmt.Sprint(want)
		}
		return false
	}
	return walk(v)
}

func TestIncident_NamesWhatWasFoundAndTakesTheWrittenRecord_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert, _ := heldCase(t)
	ctx := context.Background()
	got, err := s.aud.Incident(ctx, alert)
	if err != nil {
		t.Fatal(err)
	}
	if got.Alert != alert || got.CaseRef != caseA || !got.Began.Equal(s.holds(t)[0].Since) {
		t.Fatalf("incident %+v: want alert %d, case %s, began when the hold did", got, alert, caseA)
	}
	if !slices.ContainsFunc(got.Differences, func(d auditor.Difference) bool {
		return d.Table == "items" && d.Field == "seal_no" && d.Key == "M-1" && d.Right == "S-1001" && d.Found == "S-9999"
	}) {
		t.Fatalf("differences %+v: want the original and the changed seal number", got.Differences)
	}
	s.writeRecord(t, alert)
	got, err = s.aud.Incident(ctx, alert)
	if err != nil {
		t.Fatal(err)
	}
	if got.Account != record.Account || got.Session != record.Session || got.Cause != record.Cause || got.Restoration != record.Restoration {
		t.Fatalf("incident %+v, want the record %+v", got, record)
	}
}

func TestIncident_RecordIsWrittenByAnAuditorWithCauseAndRestoration_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert, _ := heldCase(t)
	ctx := context.Background()
	noCause, noRestoration := record, record
	noCause.Cause, noRestoration.Restoration = "", " "
	for name, c := range map[string]struct {
		alert int64
		by    string
		r     auditor.Record
	}{
		"by the Lab Manager": {alert, audittest.LM.ID, record},
		"by an IO":           {alert, audittest.IO.ID, record},
		"by nobody":          {alert, "u-none", record},
		"with no cause":      {alert, audittest.AU.ID, noCause},
		"with a blank text":  {alert, audittest.AU.ID, noRestoration},
		"of no alert":        {alert + 100, audittest.AU.ID, record},
	} {
		if err := s.aud.RecordIncident(ctx, c.alert, c.by, c.r); err == nil {
			t.Errorf("%s: the record was taken", name)
		}
	}
	got, err := s.aud.Incident(ctx, alert)
	if err != nil || got.Cause != "" || got.Restoration != "" {
		t.Fatalf("incident %+v (%v): want nothing written", got, err)
	}
}

// SDS 7: hold.placed is signed with the Auditor server's key, carries the alert number and the time the hold
// began, and is added after the restore.
func TestSystemBlocks_HoldPlacedIsOfferedAfterTheRestoreSignedByTheAuditor_FR_ALR_03(t *testing.T) {
	t.Parallel()
	s, alert, restore := heldCase(t)
	if b := s.find(t, "hold.placed"); b != nil {
		t.Fatal("hold.placed is offered while the ledger still differs")
	}
	since := s.holds(t)[0].Since
	s.clk.advance(time.Hour)
	restore()
	s.check(t)
	b := s.find(t, "hold.placed")
	if b == nil {
		t.Fatalf("no hold.placed after the restore: %d system blocks", len(s.system(t)))
	}
	ref, _, err := ledger.ReadContent(b.Content)
	if err != nil || ref != caseA {
		t.Fatalf("hold.placed of case %q (%v), want %s", ref, err, caseA)
	}
	sum := sha256.Sum256(b.Content)
	var sig []byte
	if len(b.Signatures) == 1 {
		sig, _ = base64.StdEncoding.DecodeString(b.Signatures[0].Sig)
	}
	if b.Session != 0 || !ecdsa.VerifyASN1(s.key.Public(), sum[:], sig) {
		t.Fatalf("hold.placed is not signed once with the Auditor server's key: %+v", b)
	}
	if !holdsValue(t, b.Content, alert) || !holdsValue(t, b.Content, since.UTC().Format("2006-01-02T15:04:05Z")) {
		t.Fatalf("content %s: want alert %d and the time %s", b.Content, alert, since)
	}
	s.deliverSystem(t)
	if s.find(t, "hold.placed") != nil {
		t.Fatal("hold.placed is offered again after it was received")
	}
	s.wantHeld(t, caseA)
}

func TestRestored_TheAuditorSignsIncidentRestoredAndItLiftsNothing_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	content := s.prepare(t, alert, "incident.restored")
	c, err := contentOf(content)
	if err != nil || c.Action != "incident.restored" || c.Actor != audittest.AU.ID || c.Role != string(audittest.AU.Role) || c.Case != caseA {
		t.Fatalf("content %s (%v)", content, err)
	}
	if err := s.sign(content, audittest.LM); err == nil {
		t.Fatal("the Lab Manager signed incident.restored")
	}
	s.signed(t, content, audittest.AU)
	s.deliverSystem(t)
	s.wantHeld(t, caseA)
	s.wantStoredWithoutReceipt(t, s.comment(caseA, "after the restore"))
}

type contentFields struct{ Action, Actor, Role, Case string }

func contentOf(raw []byte) (c contentFields, err error) {
	err = json.Unmarshal(raw, &c)
	return c, err
}

func TestRelease_NeedsBothSignaturesAndEndsWhenTheBlockArrives_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	content := s.prepare(t, alert, "hold.released")
	c, err := contentOf(content)
	if err != nil || c.Action != "hold.released" || c.Actor != audittest.AU.ID || c.Case != caseA {
		t.Fatalf("content %s (%v)", content, err)
	}
	if !holdsValue(t, content, record.Cause) || !holdsValue(t, content, record.Restoration) || !holdsValue(t, content, alert) {
		t.Fatalf("content %s: both must sign the alert number and the incident record", content)
	}
	s.signed(t, content, audittest.AU)
	if s.find(t, "hold.released") != nil {
		t.Fatal("a release is offered with one signature")
	}
	s.wantHeld(t, caseA)
	s.signed(t, content, audittest.LM)
	b := s.find(t, "hold.released")
	if b == nil || string(b.Content) != string(content) || len(b.Signatures) != 2 ||
		b.Signatures[0].By != audittest.AU.ID || b.Signatures[1].By != audittest.LM.ID {
		t.Fatalf("release block %+v: want both signatures over the prepared bytes", b)
	}
	s.wantHeld(t, caseA) // the hold ends when the block arrives
	s.deliverSystem(t)
	s.wantHeld(t)
	if h := s.holds(t)[0]; h.Alert != alert || h.Released.IsZero() {
		t.Fatalf("hold %+v: want it kept, with the time it was released", h)
	}
	if got := len(s.system(t)); got != 0 {
		t.Fatalf("%d system blocks still wait", got)
	}
}

func TestRelease_WrongSignerOrSignatureIsRefused_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	ctx := context.Background()
	content := s.prepare(t, alert, "hold.released")
	refused := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Errorf("%s: the signature was taken", what)
		}
	}
	refused("the Lab Manager before the Auditor", s.sign(content, audittest.LM))
	refused("the Super Admin first", s.sign(content, audittest.SA))
	s.signed(t, content, audittest.AU)
	refused("the Auditor twice", s.sign(content, audittest.AU))
	refused("an IO as second", s.sign(content, audittest.IO))
	refused("the Super Admin as second", s.sign(content, audittest.SA))
	named := s.pki.Sign(audittest.AU.Cert, audittest.LM.ID, content)
	refused("the Auditor's certificate under the Lab Manager's name", s.aud.Sign(ctx, content, named))
	other := s.pki.Sign(audittest.LM.Cert, audittest.LM.ID, []byte("other bytes"))
	refused("a signature over other bytes", s.aud.Sign(ctx, content, other))
	changed := []byte(string(content[:len(content)-1]) + " }")
	refused("content that was not prepared", s.sign(changed, audittest.LM))
	if s.find(t, "hold.released") != nil {
		t.Fatal("a release is offered")
	}
	s.wantHeld(t, caseA)
	s.signed(t, content, audittest.LM) // the refusals spoilt nothing
}

func TestRelease_ADeactivatedLabManagerCannotSign_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	s.c.At = s.clk.Now()
	before := len(s.c.Blocks)
	s.c.Confirm(audittest.AU, s.c.Propose(audittest.SA, audittest.LM, "Lab Manager", false))
	for _, b := range s.c.Blocks[before:] {
		insertMainBlock(t, s.main, b)
		if err := s.send(t, b); err != nil {
			t.Fatalf("block %d: %v", b.N, err)
		}
	}
	content := s.prepare(t, alert, "hold.released")
	s.signed(t, content, audittest.AU)
	if err := s.sign(content, audittest.LM); err == nil {
		t.Fatal("a deactivated Lab Manager signed the release")
	}
	s.wantHeld(t, caseA)
}

func TestRelease_RefusedWithoutTheRecordOrAMatchingFullCheck_FR_ALR_04(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	refused := func(t *testing.T, s *site, alert int64, what string) {
		t.Helper()
		if _, err := s.aud.Prepare(ctx, alert, "hold.released", audittest.AU.ID); err == nil {
			t.Errorf("%s: a release was prepared", what)
		}
		s.wantHeld(t, caseA)
	}
	s, alert, restore := heldCase(t)
	s.writeRecord(t, alert)
	refused(t, s, alert, "the mismatch is still there")
	s.check(t)
	refused(t, s, alert, "the full check does not match")
	restore()
	refused(t, s, alert, "no full check since the restore")
	s.check(t)
	s.prepare(t, alert, "hold.released")

	s, alert, restore = heldCase(t)
	restore()
	s.check(t)
	refused(t, s, alert, "no incident record")
	s.writeRecord(t, alert)
	if _, err := s.aud.Prepare(ctx, alert+100, "hold.released", audittest.AU.ID); err == nil {
		t.Error("a release of no incident was prepared")
	}
	if _, err := s.aud.Prepare(ctx, alert, "hold.released", audittest.LM.ID); err == nil {
		t.Error("a release was prepared for the Lab Manager as Auditor")
	}
	if _, err := s.aud.Prepare(ctx, alert, "case.released", audittest.AU.ID); err == nil {
		t.Error("another action was prepared")
	}
}

func TestRelease_RefusedWhenTheMismatchComesBackBeforeTheSecondSignature_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	content := s.prepare(t, alert, "hold.released")
	s.signed(t, content, audittest.AU)
	s.tamper(t, changeSeal, caseA)
	s.clk.advance(30 * time.Second)
	s.check(t)
	if err := s.sign(content, audittest.LM); err == nil {
		t.Fatal("the Lab Manager released a case that differs again")
	}
	s.wantHeld(t, caseA)
}

func TestRelease_AChangedRecordNeedsNewSignatures_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	old := s.prepare(t, alert, "hold.released")
	s.signed(t, old, audittest.AU)
	changed := record
	changed.Cause = "Another cause."
	if err := s.aud.RecordIncident(context.Background(), alert, audittest.AU.ID, changed); err != nil {
		t.Fatal(err)
	}
	if err := s.sign(old, audittest.LM); err == nil {
		t.Fatal("the Lab Manager signed over a record that was changed")
	}
	content := s.prepare(t, alert, "hold.released")
	if !holdsValue(t, content, changed.Cause) {
		t.Fatalf("content %s: want the new cause", content)
	}
	if err := s.sign(content, audittest.LM); err == nil {
		t.Fatal("the Auditor's old signature was counted for the new content")
	}
}

// SDS 3.6 check 6: the time rule does not end a release that waited for its second signature.
func TestRelease_TheSecondSignatureMayComeDaysLater_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	content := s.prepare(t, alert, "hold.released")
	s.signed(t, content, audittest.AU)
	s.clk.advance(72 * time.Hour)
	s.signed(t, content, audittest.LM)
	s.deliverSystem(t)
	s.wantHeld(t)
}

// After the release work goes on; a new mismatch holds again with a new incident, and nothing of the old
// release counts for it.
func TestRelease_WorkGoesOnAndANewMismatchHoldsAgain_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	queued := s.comment(caseA, "saved while held")
	insertMainBlock(t, s.main, queued)
	s.wantStoredWithoutReceipt(t, queued)
	old := s.release(t, alert)
	s.wantHeld(t)
	if err := s.send(t, queued); err != nil {
		t.Fatalf("the queued block after the release = %v, want its receipt", err)
	}
	if err := s.send(t, s.comment(caseA, "after the release")); err != nil {
		t.Fatalf("a new block after the release = %v", err)
	}
	insertMainBlock(t, s.main, s.c.Blocks[len(s.c.Blocks)-1])
	s.clean(t)

	s.tamper(t, changeSeal, caseA)
	s.clk.advance(30 * time.Second)
	s.compare(t)
	s.wantHeld(t, caseA)
	holds := s.holds(t)
	if len(holds) != 2 || holds[1].Alert == alert {
		t.Fatalf("holds %+v: want a second one with its own alert", holds)
	}
	if err := s.sign(old, audittest.LM); err == nil {
		t.Error("the old release was signed again")
	}
	s.c.At = s.clk.Now()
	again := s.c.Make(ledger.Signed{Content: old, Signatures: []ledger.Signature{
		s.pki.Sign(audittest.AU.Cert, audittest.AU.ID, old), s.pki.Sign(audittest.LM.Cert, audittest.LM.ID, old)}})
	if err := s.send(t, again); !errors.Is(err, auditor.ErrRefused) {
		t.Fatalf("the old release sent again = %v, want ErrRefused", err)
	}
	s.wantHeld(t, caseA)
}

// D-52: a receipt written by hand for a block that the Auditor has not receipted stops the case from opening,
// and the main server cannot remove it (receipts are add-only). The comparison reports it, so that the restore
// takes it out with the emergency account.
func TestCompare_AFalseReceiptIsADifferenceThatHoldsTheCaseUntilItIsRemoved_FR_ALR_04(t *testing.T) {
	t.Parallel()
	s := newSite(t)
	queued := s.comment(caseA, "not sent yet")
	insertMainBlock(t, s.main, queued)
	receipt := `INSERT INTO receipts (n, alg, code, received_at, sig, late) VALUES ($1, 'SHA-256', $2, $3, $4, false)`
	// The Auditor's own receipt of another block, kept by the main server, is no difference.
	var code, sig []byte
	var at time.Time
	if err := s.admin.QueryRow(`SELECT code, sig, received_at FROM receipts WHERE n = $1`, midBlock+1).Scan(&code, &sig, &at); err != nil {
		t.Fatal(err)
	}
	s.tamper(t, receipt, midBlock+1, code, at, sig)
	s.clean(t)

	s.tamper(t, receipt, queued.N, queued.Code[:], s.clk.Now(), []byte("not the Auditor's signature"))
	res := s.compare(t)
	if !slices.ContainsFunc(res.Differences, func(d auditor.Difference) bool {
		return d.Table == "receipts" && d.Block == queued.N && d.Case == caseA
	}) {
		t.Fatalf("differences %+v: want the false receipt of block %d", res.Differences, queued.N)
	}
	s.wantHeld(t, caseA)
	alert := s.holds(t)[0].Alert

	s.tamper(t, `DELETE FROM receipts WHERE n = $1`, queued.N)
	s.wantStoredWithoutReceipt(t, queued)
	s.check(t)
	s.writeRecord(t, alert)
	s.release(t, alert)
	s.wantHeld(t)
	if err := s.send(t, queued); err != nil {
		t.Fatalf("the block after the release = %v, want its true receipt", err)
	}
}
