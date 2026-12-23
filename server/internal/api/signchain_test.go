package api_test

// A block keeps the path that verified from the signer to the root (SDS §3, FR-VER-01), whatever the token
// holds: a court package made of it is checked with nothing but the root's fingerprint.

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/db/dbtest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

// wantPath fails unless the one signature of the envelope carries exactly the certificates want, in order.
func wantPath(t *testing.T, envelope []byte, what string, want ...[]byte) {
	t.Helper()
	var e struct {
		Signatures []ledger.Signature `json:"signatures"`
	}
	if err := json.Unmarshal(envelope, &e); err != nil || len(e.Signatures) == 0 {
		t.Fatalf("%s: no signature: %v", what, err)
	}
	var b64 []string
	for _, der := range want {
		b64 = append(b64, base64.StdEncoding.EncodeToString(der))
	}
	for _, s := range e.Signatures {
		if !slices.Equal(s.Certs, b64) {
			t.Errorf("%s: %d certificates are stored, want the %d of the path from signer to root", what, len(s.Certs), len(b64))
		}
	}
}

func TestCommit_TheBlockKeepsThePathToTheRootWhenTheTokenHasNone_FR_VER_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	p := w.prepare(uLM, "case.rejected", caseA, map[string]any{"reason": "r"})
	b := w.saved(w.commit(uLM, map[string]any{"id": p.ID, "chain": w.chain(uLM)[:1],
		"signature": w.signature(uLM, p.Content)}), 1, "the officer's certificate alone")[0]
	wantPath(t, w.block(b.Block).Envelope, "a web action", w.officers[uLM].der, w.ca.Raw)
}

// issuing is an authority under the root of ca.
func (ca *setupCA) issuing(t *testing.T, name string) *setupCA {
	t.Helper()
	k := setupKey(t)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(90), Subject: pkix.Name{CommonName: name},
		NotBefore: ca.cert.NotBefore, NotAfter: ca.cert.NotAfter,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca.cert, k.Public(), ca.key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &setupCA{cert: c, key: k, n: 1}
}

func TestSetup_TheBlockKeepsThePathToTheRoot_FR_VER_01(t *testing.T) {
	e := newSetupEnv(t)
	p := e.prepare(proposeForm(e.sa, e.sa))
	e.mustCommit(e.sa, p) // the token holds the officer's certificate alone
	var envelope []byte
	if err := e.super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = 1`).Scan(&envelope); err != nil {
		t.Fatal(err)
	}
	wantPath(t, envelope, "installation", e.sa.der, e.ca.cert.Raw)
}

func TestSetup_WithAnIssuingAuthorityBetween_FR_VER_01(t *testing.T) {
	for name, extra := range map[string]int{"the authority": 1, "the authority and the root": 2} {
		t.Run(name, func(t *testing.T) {
			e := newSetupEnv(t)
			inter := e.ca.issuing(t, "Test Issuing Authority")
			e.storeList(inter.list(t, 1, e.now.Add(-1)))
			sa := inter.officer(t, "u-sa", "Meera Nair", auth.SuperAdmin)
			token := [][]byte{sa.der, inter.cert.Raw, e.ca.cert.Raw}

			send := func(chain [][]byte) *httptest.ResponseRecorder {
				form := proposeForm(sa, sa)
				form["record"].(map[string]any)["chain"] = chain
				rec := e.post("/api/setup/installation/prepare", form)
				if rec.Code != http.StatusOK {
					return rec
				}
				var p preparedAction
				e.decode(rec, &p)
				return e.post("/api/setup/installation/commit",
					map[string]any{"id": p.ID, "chain": chain, "signature": sa.sign(t, p.Content)})
			}
			// Nobody gave the server the authority's certificate: without it on the token there is no path.
			rec := send(token[:1])
			if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "authority that issued") {
				t.Errorf("the officer's certificate alone: %d %q, want a refusal that says what the token must hold", rec.Code, rec.Body)
			}
			if rec := send(token[:1+extra]); rec.Code != http.StatusOK {
				t.Fatalf("commit: %d %s", rec.Code, rec.Body)
			}
			var envelope []byte
			if err := e.super.QueryRow(`SELECT envelope FROM ledger_blocks WHERE n = 1`).Scan(&envelope); err != nil {
				t.Fatal(err)
			}
			wantPath(t, envelope, name, token...)
		})
	}
}

// The same on the path of every signed action of the main server.
func TestCommit_WithAnIssuingAuthorityBetween_FR_VER_01(t *testing.T) {
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	root := &setupCA{cert: w.ca, key: w.caKey}
	inter := root.issuing(t, "Test Issuing Authority")
	if _, err := w.lists.Store(w.ctx, inter.list(t, 1, w.now.Add(-1))); err != nil {
		t.Fatal(err)
	}
	const lm2 = "u-lm2"
	o := inter.officer(t, lm2, "Manager Nisha", auth.LabManager)
	w.officers[lm2] = &officerID{id: lm2, name: o.name, role: o.role, key: o.key, der: o.der}
	proposal := w.userBlock("user.proposed", uSA, w.userRecord(lm2))
	w.userBlock("user.confirmed", uAU, map[string]any{"proposal": proposal})

	p := w.prepare(lm2, "case.rejected", caseA, map[string]any{"reason": "r"})
	entry := func(chain ...[]byte) map[string]any {
		return map[string]any{"id": p.ID, "chain": chain, "signature": w.signature(lm2, p.Content)}
	}
	rec := w.commit(lm2, entry(o.der))
	w.wantError(rec, http.StatusUnprocessableEntity, "signature", "the officer's certificate alone")
	if !strings.Contains(rec.Body.String(), "authority that issued") {
		t.Errorf("the refusal does not say what the token must hold: %q", rec.Body)
	}
	b := w.saved(w.commit(lm2, entry(o.der, inter.cert.Raw)), 1, "the authority on the token")[0]
	wantPath(t, w.block(b.Block).Envelope, "a web action", o.der, inter.cert.Raw, w.ca.Raw)
}

func TestRevocationImport_ASecondSignatureOfTheSuperAdminIsToldWhoMustConfirm_FR_SIG_03(t *testing.T) {
	w := newWorld(t)
	p := w.prepareList(w.newer(2))
	w.firstSignature(p)
	w.wantError(w.signList(uSA, p), http.StatusConflict, "needs_lab_manager", "the Super Admin twice")
	if body := w.signList(uSA, p).Body.String(); !strings.Contains(body, "A Lab Manager must confirm") {
		t.Errorf("the words: %q", body)
	}
}

// The whole way (B1 of the M8 review): the report is released by an officer whose token holds no root, or holds
// an issuing authority and no root; the Auditor checks the block, and the built cms-verify passes the exported
// package. The other blocks of this world carry the root too, so the tests above are the ones that show the path.
func TestCourtPackage_OfATokenWithoutTheRootPassesTheVerifier_FR_VER_01(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "cms-verify")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/cms-verify").CombinedOutput(); err != nil {
		t.Fatalf("build cms-verify: %v\n%s", err, out)
	}
	for _, name := range []string{"under the root", "under an issuing authority"} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.toFinalReview(caseD, uIO)
			releaser, held := uLM, w.chain(uLM)[:1]
			var issuingList []byte
			if name == "under an issuing authority" {
				inter := (&setupCA{cert: w.ca, key: w.caKey}).issuing(t, "Test Issuing Authority")
				issuingList = inter.list(t, 1, w.now.Add(-1))
				if _, err := w.lists.Store(w.ctx, issuingList); err != nil {
					t.Fatal(err)
				}
				releaser = "u-lm2"
				o := inter.officer(t, releaser, "Manager Nisha", auth.LabManager)
				w.officers[releaser] = &officerID{id: releaser, name: o.name, role: o.role, key: o.key, der: o.der}
				proposal := w.userBlock("user.proposed", uSA, w.userRecord(releaser))
				w.userBlock("user.confirmed", uAU, map[string]any{"proposal": proposal})
				held = [][]byte{o.der, inter.cert.Raw}
			}
			c := withAuditor(w) // a report is released only while the Auditor can be reached
			if issuingList != nil {
				audittest.StoreList(t, c.admin, issuingList)
			}
			judge := func() {
				t.Helper()
				c.deliver()
				// The Auditor judges every signature; no difference is allowed.
				res, err := c.aud.Check(w.ctx, dbtest.As(t, w.url, "cms_auditor_ro"))
				if err != nil || len(res.Differences) != 0 {
					t.Fatalf("full check: %+v, %v", res.Differences, err)
				}
			}
			judge()
			p := w.prepare(releaser, "report.released", caseD, releaseList())
			w.saved(w.commit(releaser, map[string]any{"id": p.ID, "chain": held,
				"signature": w.signature(releaser, p.Content)}), 1, name)
			judge()
			rec := w.call(releaser, "GET", courtPath+q(caseD), nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("export: %d %q", rec.Code, rec.Body)
			}
			zip := filepath.Join(t.TempDir(), "package.zip")
			if err := os.WriteFile(zip, rec.Body.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			key, err := x509.MarshalPKIXPublicKey(&w.auditor.PublicKey)
			if err != nil {
				t.Fatal(err)
			}
			auditorFP, rootFP := sha256.Sum256(key), sha256.Sum256(w.ca.Raw)
			out, err := exec.Command(bin, "-auditor", hex.EncodeToString(auditorFP[:]),
				"-root", hex.EncodeToString(rootFP[:]), zip).CombinedOutput()
			if err != nil {
				t.Errorf("cms-verify: %v\n%s", err, out)
			}
		})
	}
}
