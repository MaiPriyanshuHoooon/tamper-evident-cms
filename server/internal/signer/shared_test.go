package signer_test

// M2 review C4, C6 and C10: the list of signed records on a computer that several officers use.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/signer"
)

const anotherWaits = "signed by another officer"

// otherOfficer signs out and puts the Investigating Officer's token in.
func (r receiptRig) otherOfficer() {
	r.t.Helper()
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		r.t.Fatalf("end: %d", w.Code)
	}
	cert, key := r.a.chain.PKI.Officer(audittest.IO.Cert)
	r.tok.set(func() { r.tok.key, r.tok.chain = key, append(r.tok.chain[:0:0], cert) })
}

func TestSigner_AnotherOfficerCannotPutAWarningAside_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	r.signRecord(content)
	_, id, err := ledger.ReadContent(content)
	if err != nil {
		t.Fatal(err)
	}
	key, chain := r.tok.key, r.tok.chain
	r.after(6 * time.Minute)
	r.says(noReceipt, "Case "+rcCase, "I have read this")

	r.otherOfficer()
	for _, when := range []string{"before the sign-in", "signed in"} {
		if when == "signed in" {
			r.signIn()
		}
		r.says(anotherWaits)
		r.saysNot(rcCase, "I have read this", id)
		r.click("dismiss", id)
	}

	// Back at the computer, with nobody signed in: the officer sees it, and must sign in to put it aside.
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: %d", w.Code)
	}
	r.tok.set(func() { r.tok.key, r.tok.chain = key, chain })
	r.says("Case " + rcCase)
	r.saysNot("I have read this", anotherWaits)
	r.click("dismiss", id)
	r.says("Case " + rcCase)

	r.signIn()
	r.click("dismiss", id)
	r.saysNot(noReceipt, rcCase, anotherWaits)
}

func TestSigner_AListThatCouldNotBeSavedIsTriedAgain_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	// A file where the folder should be: nothing can be written there.
	if err := os.RemoveAll(r.folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.folder, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	r.signRecord(r.assignment())
	r.says("could not be saved")

	if err := os.Remove(r.folder); err != nil {
		t.Fatal(err)
	}
	r.after(time.Second)
	r.saysNot("could not be saved")
	raw, err := os.ReadFile(filepath.Join(r.folder, ".cms-awaiting-receipts.json"))
	if err != nil || !strings.Contains(string(raw), rcCase) {
		t.Fatalf("the list was not saved: %v %s", err, raw)
	}
}

func TestSigner_ReceiptsAreRememberedOnlyForTheSignatureShown_FR_SIG_04(t *testing.T) {
	r := newReceiptRig(t)
	content := r.assignment()
	sig := r.signRecord(content)
	r.deliver(content, sig)
	r.after(3 * time.Second)
	r.says("Auditor's receipt received")
	if n := signer.Received(r.p); n != 1 {
		t.Fatalf("%d receipts remembered", n)
	}
	r.signRecord(r.assignment()) // the window now shows this one
	if n := signer.Received(r.p); n != 0 {
		t.Fatalf("%d receipts of an earlier signature remembered", n)
	}
	r.signRecord(content)
	r.after(3 * time.Second)
	if w := r.page("POST", "/v1/end", nil); !ok(w) {
		t.Fatalf("end: %d", w.Code)
	}
	if n := signer.Received(r.p); n != 0 {
		t.Fatalf("%d receipts remembered after sign-out", n)
	}
}
