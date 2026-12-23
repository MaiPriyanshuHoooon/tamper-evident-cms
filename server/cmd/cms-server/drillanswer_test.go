package main_test

// The restore drill takes only the Auditor's own answer (NFR-AVL-01, FR-AUD-05): a signed count that the
// Auditor's key did not sign, or that answers another request, fails the drill.

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestRestoreDrill_FailsForAnAnswerThatIsNotTheAuditors_NFR_AVL_01(t *testing.T) {
	d := newDrillSite(t, 0)
	d.backup = d.take(t)
	other := newKey(t)
	server := audittest.NewCert(t, "auditor")
	mainFP := sha256.Sum256(readCert(t, d.config["tls_cert"].(string)))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /cases/{ref}", func(w http.ResponseWriter, r *http.Request) {
		// Says more than any backup holds, so only the signature can give it away.
		c := ledger.CaseCount{CaseRef: r.PathValue("ref"), Count: 1000, Alg: ledger.Alg,
			Time: time.Now().UTC().Truncate(time.Second), Nonce: r.URL.Query().Get("nonce")}
		signed, err := c.Bytes()
		if err != nil {
			t.Error(err)
			return
		}
		sum := sha256.Sum256(signed)
		if c.Sig, err = ecdsa.SignASN1(rand.Reader, other, sum[:]); err != nil {
			t.Error(err)
			return
		}
		if err := json.NewEncoder(w).Encode(c); err != nil {
			t.Error(err)
		}
	})
	ts := audittest.ServeTLS(t, mux, auditor.ServerTLS(server.TLS, mainFP))
	d.config["auditor_url"] = ts.URL
	d.config["auditor_fingerprint"] = hex.EncodeToString(server.FP[:])
	d.fails(t, nil, `answer was refused.*not the Auditor's`)
}
