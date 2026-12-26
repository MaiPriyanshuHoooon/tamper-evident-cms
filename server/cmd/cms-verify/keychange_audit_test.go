package main

// The audit of F6.21: what a holder of a stolen key of the Auditor server, in control of the main server, could
// still bring in before the change is recorded, and changes that no longer stand (ADR-049).

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/feed"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// postHeld sends b to the Auditor as the main server does, with a receipt of it that signer signed.
func postHeld(t *testing.T, s *courttest.Site, b ledger.Block, signer auditorKey) *httptest.ResponseRecorder {
	t.Helper()
	r := ledger.Receipt{N: b.N, Code: b.Code, Alg: b.Alg, CaseRef: b.CaseRef, CaseSeq: b.CaseSeq, Time: s.Clock.T}
	body, err := r.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	r.Sig = resign(t, signer, body)
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/blocks", bytes.NewReader(b.Envelope))
	req.TLS = &tls.ConnectionState{PeerCertificates: []*x509.Certificate{{}}}
	req.Header.Set("Cms-Server-Time", s.Clock.T.UTC().Format(time.RFC3339))
	req.Header.Set("Cms-Receipt", base64.StdEncoding.EncodeToString(raw))
	w := httptest.NewRecorder()
	s.Auditor.Handler().ServeHTTP(w, req)
	return w
}

// The old key was stolen and still counts. Its holder has no officer's DSC: the signatures are not real.
func TestKeyChange_AReceiptOfAStolenKeyBringsInNothingUnjudged_F6_21(t *testing.T) {
	for name, forge := range map[string]func(s *courttest.Site, first, attacker auditorKey) ledger.Signed{
		"a change to a foreign key": func(s *courttest.Site, first, attacker auditorKey) ledger.Signed {
			data, _, err := ledger.KeyChangeData(&first.private.PublicKey, &attacker.private.PublicKey,
				ledger.KeyStolen, int64(len(s.Chain.Blocks)+1), nil)
			if err != nil {
				t.Fatal(err)
			}
			return s.Chain.DSC(audittest.AU, "", ledger.ActionKeyChanged, data, audittest.LM)
		},
		"a change that cannot be read": func(s *courttest.Site, _, _ auditorKey) ledger.Signed {
			return s.Chain.DSC(audittest.AU, "", ledger.ActionKeyChanged, map[string]any{"reason": "stolen"}, audittest.LM)
		},
		"a signed action of a case": func(s *courttest.Site, _, _ auditorKey) ledger.Signed {
			return s.Chain.DSC(audittest.IO, courttest.CaseA, "request.approved", map[string]any{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := courttest.New(t)
			ctx := context.Background()
			first, second, attacker := firstKey(s), newAuditorKey(t), newAuditorKey(t)
			restart(t, s, second, nil, &first)
			s.Chain.At = s.Clock.T
			signed := forge(s, first, attacker)
			for i := range signed.Signatures {
				signed.Signatures[i].Sig = "AAAA"
			}
			b := s.Chain.Push(signed)

			w := postHeld(t, s, b, first)
			if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"check"`) {
				t.Errorf("the forged record was answered %d %s", w.Code, w.Body)
			}
			keys, err := s.Auditor.Keys(ctx)
			if err != nil || len(keys.Changes()) != 0 {
				t.Errorf("the Auditor holds %d changes of its key: %v", len(keys.Changes()), err)
			}
			var stored, alerts int
			if err := s.AuditorDB.QueryRow(`SELECT (SELECT count(*) FROM public.blocks WHERE n = $1),
				(SELECT count(*) FROM public.alerts WHERE kind = 'refused')`, b.N).Scan(&stored, &alerts); err != nil {
				t.Fatal(err)
			}
			if stored != 0 || alerts == 0 {
				t.Errorf("stored %d times, %d alerts of a refused record", stored, alerts)
			}
		})
	}
}

// A change signed after a loss is not delivered before the old key is found and used again.
func TestKeyChange_ASignedChangeThatNoLongerStandsIsRefused_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	restart(t, s, second, nil, &first)
	propose(t, s, ledger.KeyLost, audittest.AU, audittest.LM)
	block, err := s.Auditor.KeyChangeBlock(ctx)
	if err != nil || block == nil {
		t.Fatalf("no signed change: %v", err)
	}
	restart(t, s, second, &first, nil)
	s.Comment(t, courttest.CaseA, "after the old key was found")
	s.Deliver(t)
	if offered(t, s) {
		t.Error("the change that no longer stands is offered to the main server")
	}

	s.Chain.At = s.Clock.T
	b := s.Chain.Push(*block)
	var refusal *auditor.Refusal
	if _, err := s.Auditor.Receive(ctx, b.Envelope, s.Clock.T); !errors.As(err, &refusal) ||
		!strings.Contains(err.Error(), "prepare it again") {
		t.Fatalf("the change that no longer stands: %v", err)
	}
	keys, err := s.Auditor.Keys(ctx)
	if err != nil || len(keys.Changes()) != 0 {
		t.Fatalf("the Auditor holds %d changes of its key: %v", len(keys.Changes()), err)
	}
}

// offered tells whether the Auditor offers any change of its key to the main server, by either way.
func offered(t *testing.T, s *courttest.Site) bool {
	t.Helper()
	ctx := context.Background()
	block, err := s.Auditor.KeyChangeBlock(ctx)
	if err != nil {
		t.Fatal(err)
	}
	system, err := s.Auditor.SystemBlocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return block != nil || slices.ContainsFunc(system, func(b ledger.Signed) bool {
		return bytes.Contains(b.Content, []byte(ledger.ActionKeyChanged))
	})
}

// The answer to a change can be lost: the same block again gets the same receipt.
func TestKeyChange_TheSameChangeSentAgainIsAnsweredAsBefore_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	restart(t, s, second, &first, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	take(t, s)
	b := s.Chain.Blocks[len(s.Chain.Blocks)-1]
	one, err := s.Auditor.Receive(ctx, b.Envelope, s.Clock.T)
	if err != nil {
		t.Fatalf("sent again: %v", err)
	}
	if got := receiptKey(t, s, one.N, first, second); got != 1 || one.N != b.N {
		t.Errorf("receipt %d, block %d, key %d", one.N, b.N, got)
	}
}

// A planned change while a record waits for its receipt would leave it without one once the old private key is
// destroyed: it is refused when it is prepared and when it arrives, until the hold is released.
func TestKeyChange_NoPlannedChangeWhileARecordWaits_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	restart(t, s, second, &first, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	block, err := s.Auditor.KeyChangeBlock(ctx)
	if err != nil || block == nil {
		t.Fatalf("no signed change: %v", err)
	}

	alert := s.Hold(t, courttest.CaseA)
	waiting := s.Comment(t, courttest.CaseA, "during the hold")
	if _, err := s.Sender.Send(ctx); !errors.Is(err, feed.ErrHeld) {
		t.Fatalf("Send during the hold: %v", err)
	}

	const words = "wait for their receipts"
	if _, err := s.Auditor.ProposeKeyChange(ctx, audittest.AU.ID, ledger.KeyPlanned); err == nil ||
		!strings.Contains(err.Error(), words) {
		t.Errorf("prepare while a record waits: %v", err)
	}
	if offered(t, s) {
		t.Error("the signed change is still offered to the main server")
	}
	s.Chain.At = s.Clock.T
	b := s.Chain.Push(*block)
	if _, err := s.Auditor.Receive(ctx, b.Envelope, s.Clock.T); err == nil || !strings.Contains(err.Error(), words) {
		t.Errorf("the change arrives while a record waits: %v", err)
	}
	s.Chain.Blocks = s.Chain.Blocks[:len(s.Chain.Blocks)-1]

	s.Release(t, alert)
	s.Deliver(t)
	// The test's chain learns of the hold blocks that the server saved.
	for {
		var envelope []byte
		if err := s.Super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = $1`, len(s.Chain.Blocks)+1).Scan(&envelope); err != nil {
			break
		}
		b, err := ledger.FromEnvelope(envelope)
		if err != nil {
			t.Fatal(err)
		}
		s.Chain.Blocks = append(s.Chain.Blocks, b)
	}
	if got := receiptKey(t, s, waiting.N, first, second); got != 0 {
		t.Errorf("the record that waited is receipted by key %d, want the old one", got)
	}
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	take(t, s)
}

// A record that has not reached the Auditor server yet can be held when it does. A planned change saved after it
// would be refused there, and nothing after the change, the release of the hold among it, could arrive.
func TestKeyChange_APlannedChangeIsSavedOnlyAfterEveryEarlierRecordIsReceipted_F6_21(t *testing.T) {
	s := courttest.New(t)
	ctx := context.Background()
	first, second := firstKey(s), newAuditorKey(t)
	restart(t, s, second, &first, nil)
	propose(t, s, ledger.KeyPlanned, audittest.AU, audittest.LM)
	s.Comment(t, courttest.CaseA, "not sent yet")

	if saved, err := s.Guard.SyncKey(ctx); saved || err == nil || !strings.Contains(err.Error(), "no receipt") {
		t.Fatalf("SyncKey before the record was sent: saved %v, %v", saved, err)
	}
	s.Deliver(t)
	take(t, s)
}
