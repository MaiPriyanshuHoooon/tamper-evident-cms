package auditor_test

// The Auditor keeps the path from the signer to the root with its own signatures too (SDS §3, FR-VER-01).

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

func TestIncident_TheStoredSignatureKeepsThePathToTheRoot_FR_VER_01(t *testing.T) {
	t.Parallel()
	s, alert := ready(t)
	p := newPortal(t, s)
	v := p.signIn(audittest.AU)
	base := "/api/incidents/" + strconv.FormatInt(alert, 10)
	var c struct {
		Content []byte `json:"content"`
	}
	p.want(p.request(v, "POST", base+"/prepare", map[string]any{"action": "incident.restored"}), http.StatusOK, "prepare", &c)
	chain, sig := p.token(audittest.AU, c.Content)
	p.want(p.request(v, "POST", base+"/sign", map[string]any{"content": c.Content, "chain": chain[:1], "signature": sig}),
		http.StatusNoContent, "signed with the officer's certificate alone", nil)

	var raw []byte
	if err := s.admin.QueryRow(`SELECT signature FROM prepared_signatures s JOIN prepared p ON p.id = s.prepared
		WHERE p.action = 'incident.restored'`).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var stored ledger.Signature
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Certs) != 2 {
		t.Errorf("%d certificates are stored, want the officer's and the root", len(stored.Certs))
	}
}
