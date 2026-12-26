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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/courtpkg/testdata/courttest"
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
