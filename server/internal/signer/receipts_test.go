package signer_test

// FR-SIG-04, SDS 11: the program keeps a list of what it signed, asks the Auditor itself for the receipt of each,
// checks it with the Auditor's key, and warns the officer when one is missing after 5 minutes.
//
// THE INTERFACE UNDER TEST
//
//	func (p *Program) CheckReceipts()   asks what is due; main calls it every second, as Tick
//	window: a warning is on every page of the window, and the window is opened once for it;
//	        do=dismiss with request=<one-time ID> removes a warning the officer has read
//
// The list is kept in the reports folder of AuditorLink, so that it is still there after a restart. The Auditor
// server is real (report_test.go).

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

const rcCase = "500/2026"

var rcAssignment = map[string]any{"items": []any{"M-1", "M-2"}, "assignments": []any{
	map[string]any{"mark": "M-1", "analyst": audittest.AN.ID}, map[string]any{"mark": "M-2", "analyst": audittest.AN2.ID}}}

// receiptRig is the signing program of a Team Lead who has an accepted case to assign.
type receiptRig struct {
	*rig
	a      *auditorServer
	folder string
}

func newReceiptRig(t *testing.T) receiptRig {
	t.Helper()
	a := newAuditorServer(t)
	n := len(a.chain.Blocks)
	a.chain.Case(rcCase, audittest.Accepted)
	for _, b := range a.chain.Blocks[n:] {
		if _, err := a.aud.Receive(t.Context(), b.Envelope, audittest.Time); err != nil {
			t.Fatalf("Receive block %d: %v", b.N, err)
		}
	}
	folder := t.TempDir()
	return receiptRig{rig: a.officer(t, audittest.TL.Cert, a.link(folder)), a: a, folder: folder}
}

// signRecord signs content in the window and returns the signature.
func (r receiptRig) signRecord(content []byte) []byte {
	r.t.Helper()
	id := r.askSign(content)
	r.confirm(id)
	return r.signed(id, content).Signatures[0]
}

func (r receiptRig) assignment() []byte {
	return r.a.chain.Content(audittest.TL, rcCase, "items.assigned", rcAssignment)
}

// deliver is the main server saving the block and sending it to the Auditor. It returns the block's number.
func (r receiptRig) deliver(content, sig []byte) int64 {
	r.t.Helper()
	s := r.a.chain.PKI.Sign(audittest.TL.Cert, audittest.TL.ID, content)
	s.Sig = base64.StdEncoding.EncodeToString(sig)
	b := r.a.chain.Make(ledger.Signed{Content: content, Signatures: []ledger.Signature{s}})
	if _, err := r.a.aud.Receive(r.t.Context(), b.Envelope, audittest.Time); err != nil {
		r.t.Fatalf("Receive: %v", err)
	}
	return b.N
}

// after lets time pass and then lets the program ask.
func (r receiptRig) after(d time.Duration) {
	r.t.Helper()
	r.pass(d)
	r.p.CheckReceipts()
}

func (r receiptRig) receiptCalls() (n int) {
	for _, c := range r.a.asked() {
		if strings.HasPrefix(c, "GET /receipts/") {
			n++
		}
	}
	return n
}

func (r receiptRig) says(words ...string) {
	r.t.Helper()
	page := text(r.window())
	for _, w := range words {
		if !strings.Contains(page, w) {
			r.t.Errorf("the window does not say %q:\n%s", w, page)
		}
	}
}

func (r receiptRig) saysNot(words ...string) {
	r.t.Helper()
	page := text(r.window())
	for _, w := range words {
		if strings.Contains(page, w) {
			r.t.Errorf("the window says %q:\n%s", w, page)
		}
	}
}

const noReceipt = "No receipt from the Auditor"

func TestSigner_AsksTheAuditorForTheReceiptAndChecksIt_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	sig := r.signRecord(content)
	r.after(3 * time.Second) // the main server has not sent the block yet
	r.says("Waiting for the Auditor's receipt")
	r.saysNot("receipt received", noReceipt)

	n := r.deliver(content, sig)
	r.after(time.Minute)
	r.says("Auditor's receipt received", "ledger block #"+strconv.FormatInt(n, 10), "checked by this program")
	asked, opens := r.receiptCalls(), r.opens()
	r.after(10 * time.Minute)
	if r.receiptCalls() != asked || r.opens() != opens {
		t.Error("a receipt that arrived is asked for again, or warned about")
	}
	r.saysNot(noReceipt)
}

func TestSigner_WarnsWhenAReceiptIsMissingAfter5Minutes_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	sig := r.signRecord(content)
	opens := r.opens()
	r.after(3 * time.Second)
	r.after(4*time.Minute + 56*time.Second)
	r.saysNot(noReceipt)
	if r.opens() != opens {
		t.Fatal("warned before 5 minutes")
	}
	r.after(2 * time.Second)
	if r.opens() != opens+1 {
		t.Fatalf("the window was opened %d times for the warning, want once", r.opens()-opens)
	}
	r.says(noReceipt, "Case "+rcCase, "after 5 minutes", "tell the Auditor")
	r.saysNot("could not be reached")
	r.after(10 * time.Minute)
	if r.opens() != opens+1 {
		t.Error("warned again for the same record")
	}
	// It arrives late: the warning goes.
	r.deliver(content, sig)
	r.after(10 * time.Minute)
	r.saysNot(noReceipt)
}

func TestSigner_WarnsWhenTheAuditorCannotBeReached_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	r.a.set(func() { r.a.down = true })
	content := r.assignment()
	sig := r.signRecord(content)
	r.after(3 * time.Second)
	r.after(5 * time.Minute)
	r.says(noReceipt, "could not be reached")
	r.a.set(func() { r.a.down = false })
	r.deliver(content, sig)
	r.after(10 * time.Minute)
	r.saysNot(noReceipt)
}

func TestSigner_WarnsAtOnceWhenTheAuditorHoldsAnotherRecord_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	r.signRecord(content)
	// Whoever controls the main server saves something else under the same one-time ID.
	_, id, err := ledger.ReadContent(content)
	if err != nil {
		t.Fatal(err)
	}
	other, err := ledger.Content{Action: "items.assigned", Actor: audittest.TL.ID, Role: string(audittest.TL.Role),
		Case: rcCase, ID: id, Time: audittest.Time, Data: map[string]any{"items": []any{"M-1", "M-2"}, "assignments": []any{
			map[string]any{"mark": "M-1", "analyst": audittest.AN2.ID}, map[string]any{"mark": "M-2", "analyst": audittest.AN.ID}}}}.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s := r.a.chain.PKI.Sign(audittest.TL.Cert, audittest.TL.ID, other)
	b := r.a.chain.Make(ledger.Signed{Content: other, Signatures: []ledger.Signature{s}})
	if _, err := r.a.aud.Receive(t.Context(), b.Envelope, audittest.Time); err != nil {
		t.Fatal(err)
	}
	opens := r.opens()
	r.after(3 * time.Second)
	if r.opens() != opens+1 {
		t.Fatal("no warning")
	}
	r.says("not what you signed")
	r.saysNot("receipt received")
}

func TestSigner_AForgedReceiptIsNotBelieved_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	sig := r.signRecord(content)
	r.deliver(content, sig)
	r.a.set(func() {
		r.a.alter = func(_ *http.Request, rec *httptest.ResponseRecorder) {
			// The late mark is under the Auditor's signature, so changing it breaks the signature.
			body := strings.Replace(rec.Body.String(), `"Late":false`, `"Late":true`, 1)
			rec.Body.Reset()
			rec.Body.WriteString(body)
		}
	})
	r.after(3 * time.Second)
	r.says("could not be trusted")
	r.saysNot("receipt received")
}

func TestSigner_TheListSurvivesARestartAndAWarningCanBeRemoved_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	r.signRecord(content)
	p := r.p
	p.Close() // the program is closed before any receipt

	restart := func() receiptRig {
		tok := &fakeToken{present: true}
		tok.chain, tok.key = r.tok.chain, r.tok.key
		again := &rig{t: t, tok: tok, now: r.clock()}
		program, err := signer.New(signer.Config{Token: tok, Origin: cmsOrigin, Addr: addr, Now: again.clock,
			Auditor: r.a.link(r.folder), Open: func(u string) error {
				again.mu.Lock()
				defer again.mu.Unlock()
				again.opened = append(again.opened, u)
				return nil
			}})
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		again.p = program
		return receiptRig{rig: again, a: r.a, folder: r.folder}
	}
	second := restart()
	second.after(6 * time.Minute) // nobody has signed in: the program cannot ask, and says so
	if second.opens() != 1 {
		t.Fatalf("opened %d times", second.opens())
	}
	second.says(noReceipt, "Case "+rcCase, "Sign in")
	if second.receiptCalls() != r.receiptCalls() {
		t.Error("asked without a sign-in")
	}
	second.signIn()
	asked := second.receiptCalls()
	second.after(6 * time.Minute)
	if second.receiptCalls() == asked {
		t.Fatal("not asked after the same officer signed in")
	}

	_, id, err := ledger.ReadContent(content)
	if err != nil {
		t.Fatal(err)
	}
	second.click("dismiss", id)
	second.saysNot(noReceipt)
	third := restart()
	third.signIn()
	third.after(6 * time.Minute)
	third.saysNot(noReceipt)
}

// The questions are spaced out, but an officer who signs in again is answered at once.
func TestSigner_ANewSignInAsksForTheReceiptsAtOnce_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	r.a.set(func() { r.a.down = true })
	content := r.assignment()
	sig := r.signRecord(content)
	r.after(6 * time.Minute)
	r.says(noReceipt)
	r.a.set(func() { r.a.down = false })
	r.deliver(content, sig)
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: %d", w.Code)
	}
	r.signIn()
	r.p.CheckReceipts()
	r.saysNot(noReceipt)
}

func TestSigner_AnotherOfficersTokenIsNotUsedToAsk_FR_SIG_04_FR_AUTH_05(t *testing.T) {
	r := newReceiptRig(t)
	r.signRecord(r.assignment())
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: %d", w.Code)
	}
	asked := r.receiptCalls()
	cert, key := r.a.chain.PKI.Officer(audittest.IO.Cert)
	r.tok.set(func() { r.tok.key, r.tok.chain = key, append(r.tok.chain[:0:0], cert) })
	r.signIn()
	r.after(time.Minute)
	if r.receiptCalls() != asked {
		t.Error("one officer's receipt was asked for with another officer's token")
	}
}

func TestSigner_AskingForReceiptsDoesNotKeepTheTokenUnlocked_FR_AUTH_05(t *testing.T) {
	r := newReceiptRig(t)
	r.signRecord(r.assignment())
	for range 31 {
		r.after(time.Minute)
	}
	if r.tok.isUnlocked() {
		t.Fatal("the token is still unlocked")
	}
}

func TestSigner_ARecordOfSeveralOfficersSaysSoWhenItsReceiptIsMissing_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	r.signRecord(r.a.chain.Content(audittest.TL, rcCase, "case.io_changed",
		map[string]any{"new_io": audittest.IO2.ID, "reason": "transfer"}))
	r.after(6 * time.Minute)
	r.says(noReceipt, "more than one officer")
}

func TestSigner_WithoutTheAuditorSettingSaysThatReceiptsAreNotChecked_FR_SIG_04(t *testing.T) {
	r := signedIn(t)
	id := r.askSign(comment(t))
	r.confirm(id)
	r.pass(6 * time.Minute)
	r.p.CheckReceipts()
	if page := text(r.window()); !strings.Contains(page, "cannot check the Auditor's receipt") || strings.Contains(page, noReceipt) {
		t.Errorf("window:\n%s", page)
	}
}
