package auditor_test

// GET /receipts/{action_id} on the officers' address (FR-SIG-04, SDS 11): the officer's signing program asks for
// the receipt of an action it signed. An officer of any role gets it, for a block that officer signed and no other.
//
//	200 {"envelope", "receipt"}; 404 for a block this officer did not sign and for no such block alike;
//	403 for a certificate that may not ask. Every call is in the audit log.

import (
	"crypto/sha256"
	"encoding/json"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func blockActionID(t *testing.T, b ledger.Block) string {
	t.Helper()
	e, err := ledger.ParseEnvelope(b.Envelope)
	if err != nil {
		t.Fatal(err)
	}
	_, id, err := ledger.ReadContent(e.Content)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestOfficers_AnOfficerGetsTheReceiptOfABlockHeSigned_FR_SIG_04(t *testing.T) {
	t.Parallel()
	d := newOfficeDoor(t)
	signedBy := map[byte]ledger.Block{}
	for _, b := range d.chain.Blocks {
		e, err := ledger.ParseEnvelope(b.Envelope)
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range []audittest.Actor{audittest.IO, audittest.LM, audittest.AN} {
			if b.CaseRef == relCase && len(e.Signatures) > 0 && e.Signatures[0].By == a.ID {
				signedBy[a.Cert] = b
			}
		}
	}
	ask := func(cert byte, id string) (int, []byte) {
		return do(t, d.as(t, d.dsc(cert)), "GET", d.ts.URL+"/receipts/"+id, nil)
	}
	for _, a := range []audittest.Actor{audittest.IO, audittest.LM, audittest.AN} {
		b := signedBy[a.Cert]
		status, body := ask(a.Cert, blockActionID(t, b))
		if status != 200 {
			t.Fatalf("%s: %d %s", a.ID, status, body)
		}
		var got struct {
			Envelope []byte         `json:"envelope"`
			Receipt  ledger.Receipt `json:"receipt"`
		}
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(err)
		}
		if err := got.Receipt.Verify(d.key.Public()); err != nil {
			t.Fatalf("%s: %v", a.ID, err)
		}
		if got.Receipt.N != b.N || got.Receipt.Code != sha256.Sum256(got.Envelope) {
			t.Errorf("%s: receipt of block %d, want the block %d as received", a.ID, got.Receipt.N, b.N)
		}
	}

	// Another officer's block, and an action nobody signed, are answered alike.
	theirs, other := ask(audittest.IO.Cert, blockActionID(t, signedBy[audittest.LM.Cert]))
	none, unknown := ask(audittest.IO.Cert, "00000000000000000000000000000000")
	if theirs != 404 || none != 404 || string(other) != string(unknown) {
		t.Errorf("another officer's block %d %q, no block %d %q; want 404 alike", theirs, other, none, unknown)
	}
	if status, _ := ask(99, blockActionID(t, signedBy[audittest.IO.Cert])); status != 403 {
		t.Errorf("a certificate of no user: %d, want 403", status)
	}

	log, err := d.a.AuditLog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range log {
		if e.Action == "GET /receipts" {
			seen[e.Result]++
		}
	}
	if seen["ok"] != 3 || seen["refused:not_found"] != 2 || seen["refused:certificate"] != 1 {
		t.Errorf("audit entries of the calls: %v", seen)
	}
}
