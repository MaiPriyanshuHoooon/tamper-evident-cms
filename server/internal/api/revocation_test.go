package api_test

// F8.6 (FR-SIG-03, FR-WF-09, FR-LOG-01; SDS §8, §10.3 "revocation.imported"; ADR-008): a new list of cancelled
// DSCs is brought in from removable media by two persons.
//
// INTERFACE UNDER TEST
//
//	GET  /api/revocation-lists           roles: super_admin, lab_manager, auditor
//	  {"lists":[{"issuer","number","this_update","next_update","sha256"}],   the newest list of each issuer;
//	            number is decimal text, times are UTC as 2006-01-02T15:04:05Z
//	   "waiting":[{"id","content","started_by","expires_at"}]}               imports that wait for the second
//	POST /api/revocation-lists/prepare   role: super_admin
//	  {"list": base64 DER, "issuer": base64 DER of the certificate that signed it}  -> {"id","content"}
//	POST /api/revocation-lists/commit    roles: super_admin, lab_manager
//	  {"id","chain","signature"}   first the Super Admin who prepared  -> {"waiting": true}
//	                               then a Lab Manager, same bytes      -> {"block","code"}
//
//	The content is action "revocation.imported", no case, data
//	{"alg":"SHA-256","sha256","issuer","number","this_update","next_update"}. It is one ledger block with the two
//	DSC signatures, the Super Admin's first. The list is stored (and so used) only with that block. The two
//	signers are judged with the new list: the present list may be out of date, and a signer the new list
//	withdraws is refused. Neither server fetches a list from anywhere: the bytes come with the request.
//
//	Refusals (422 unless said): list_unreadable (not a list); list_issuer (the certificate given did not sign it,
//	is no authority for lists, or leads to no root); list_old (not newer than the newest one held of this issuer:
//	number not higher, or issued not later); list_dates (issued in the future, or its next update already past).
//
//	GET /api/me gives "list_warning" (plain words) to super_admin, lab_manager and auditor when the newest list
//	of an issuer was issued more than 7 days ago; the field is absent otherwise, and always for other roles.

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auditor/testdata/audittest"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/auth"
	"github.com/MaiPriyanshuHoooon/tamper-evident-cms/server/internal/ledger"
)

const listsPath = "/api/revocation-lists"

// makeList is a list of the world's authority.
func (w *world) makeList(number int64, issued, next time.Time, revoked ...x509.RevocationListEntry) []byte {
	w.t.Helper()
	der, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(number),
		ThisUpdate: issued, NextUpdate: next, RevokedCertificateEntries: revoked}, w.ca, w.caKey)
	if err != nil {
		w.t.Fatal(err)
	}
	return der
}

// newer is a good list, newer than the world's (number 1, issued an hour ago).
func (w *world) newer(number int64, revoked ...x509.RevocationListEntry) []byte {
	return w.makeList(number, w.now.Add(-time.Hour+time.Duration(number)*time.Minute), w.now.Add(7*24*time.Hour), revoked...)
}

func (w *world) tryImport(who string, list, issuer []byte) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", listsPath+"/prepare", map[string]any{"list": list, "issuer": issuer})
}

func (w *world) prepareList(list []byte) prepared {
	w.t.Helper()
	var p prepared
	w.json(w.tryImport(uSA, list, w.ca.Raw), &p, "prepare a list")
	if p.ID == "" || len(p.Content) == 0 {
		w.t.Fatal("prepare a list: no id or content")
	}
	return p
}

func (w *world) signList(who string, p prepared) *httptest.ResponseRecorder {
	w.t.Helper()
	return w.call(who, "POST", listsPath+"/commit", w.sig(who, p))
}

func (w *world) firstSignature(p prepared) {
	w.t.Helper()
	var out struct{ Waiting bool }
	w.json(w.signList(uSA, p), &out, "the Super Admin's signature")
	if !out.Waiting {
		w.t.Fatal("after the first signature the answer must say that a second is waited for")
	}
}

// importList brings a list in with both signatures and returns the block number.
func (w *world) importList(list []byte) int64 {
	w.t.Helper()
	p := w.prepareList(list)
	w.firstSignature(p)
	var out savedBlock
	w.json(w.signList(uLM, p), &out, "the Lab Manager's signature")
	return out.Block
}

func (w *world) holds(list []byte) bool {
	w.t.Helper()
	sum := sha256.Sum256(list)
	return w.count(`SELECT count(*) FROM revocation_lists WHERE sha256 = $1`, sum[:]) == 1
}

type listsAnswer struct {
	Lists []struct {
		Issuer     string `json:"issuer"`
		Number     string `json:"number"`
		ThisUpdate string `json:"this_update"`
		NextUpdate string `json:"next_update"`
		SHA256     string `json:"sha256"`
	} `json:"lists"`
	Waiting []struct {
		ID        string `json:"id"`
		Content   []byte `json:"content"`
		StartedBy string `json:"started_by"`
	} `json:"waiting"`
}

func TestRevocationImport_TwoPersonsMakeOneSignedBlockAndTheListIsUsed_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	list := w.newer(2)
	blocks := w.blocks()
	p := w.prepareList(list)
	w.firstSignature(p)
	if w.blocks() != blocks || w.holds(list) {
		t.Fatal("one person alone recorded or stored the list")
	}
	// The second person sees it, with the very bytes to sign.
	var waiting listsAnswer
	w.get(uLM, listsPath, "the lists", &waiting)
	if len(waiting.Waiting) != 1 || waiting.Waiting[0].ID != p.ID || !bytes.Equal(waiting.Waiting[0].Content, p.Content) ||
		waiting.Waiting[0].StartedBy == "" {
		t.Fatalf("waiting: %+v", waiting.Waiting)
	}
	var out savedBlock
	w.json(w.signList(uLM, p), &out, "second signature")
	if w.blocks() != blocks+1 || !w.holds(list) {
		t.Fatal("no block, or the list is not stored")
	}

	var envelope []byte
	var caseRef *string
	if err := w.super.QueryRow(`SELECT envelope, case_ref FROM ledger_blocks WHERE n = $1`, out.Block).Scan(&envelope, &caseRef); err != nil {
		t.Fatal(err)
	}
	e, err := ledger.ParseEnvelope(envelope)
	if err != nil {
		t.Fatal(err)
	}
	if caseRef != nil || e.Session != 0 || len(e.Signatures) != 2 || e.Signatures[0].By != uSA || e.Signatures[1].By != uLM {
		t.Errorf("block of case %v, session %d, signatures %+v", caseRef, e.Session, e.Signatures)
	}
	var c struct {
		Action, Actor string
		Data          map[string]any
	}
	if err := json.Unmarshal(e.Content, &c); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(list)
	crl, err := x509.ParseRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	if c.Action != "revocation.imported" || c.Actor != uSA {
		t.Errorf("content %s by %s", c.Action, c.Actor)
	}
	for key, want := range map[string]string{"alg": "SHA-256", "sha256": hex.EncodeToString(sum[:]), "number": "2",
		"issuer": w.ca.Subject.String(), "this_update": crl.ThisUpdate.UTC().Format("2006-01-02T15:04:05Z"),
		"next_update": crl.NextUpdate.UTC().Format("2006-01-02T15:04:05Z")} {
		if c.Data[key] != want {
			t.Errorf("data %s = %v, want %s", key, c.Data[key], want)
		}
	}
	var held listsAnswer
	w.get(uAU, listsPath, "the lists after", &held)
	if len(held.Lists) != 1 || held.Lists[0].Number != "2" || held.Lists[0].SHA256 != hex.EncodeToString(sum[:]) ||
		len(held.Waiting) != 0 {
		t.Errorf("lists %+v, waiting %+v", held.Lists, held.Waiting)
	}
	recorded := 0
	for _, ev := range w.audit() {
		if ev["result"] == "ok" && (ev["user_id"] == uSA || ev["user_id"] == uLM) {
			recorded++
		}
	}
	if recorded < 3 { // prepare, first and second signature
		t.Errorf("%d audit events of the two persons, want at least 3", recorded)
	}
	// The block is no user change and no case: both still work after it.
	off := w.userRecord(uTL)
	off["active"] = false
	w.userBlock("user.proposed", uSA, off)
	w.register(caseA, uIO, caseOpts{})
}

func TestRevocationImport_NoPersonDoesItAlone_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	list := w.newer(2)
	blocks := w.blocks()
	for _, who := range []string{uLM, uAU, uIO, uTL, uAN} {
		if rec := w.tryImport(who, list, w.ca.Raw); rec.Code != http.StatusForbidden {
			t.Errorf("prepare by %s: %d, want 403", who, rec.Code)
		}
	}
	p := w.prepareList(list)
	// The second person cannot go first.
	if rec := w.signList(uLM, p); rec.Code < 400 || rec.Code >= 500 {
		t.Errorf("the Lab Manager first: %d %q", rec.Code, rec.Body)
	}
	w.firstSignature(p)
	// The same person twice.
	if rec := w.signList(uSA, p); rec.Code < 400 || rec.Code >= 500 {
		t.Errorf("the Super Admin twice: %d %q", rec.Code, rec.Body)
	}
	for _, who := range []string{uAU, uTL, uAN, uIO} {
		if rec := w.signList(who, p); rec.Code != http.StatusForbidden {
			t.Errorf("second signature by %s: %d, want 403", who, rec.Code)
		}
	}
	// A Lab Manager's name with another officer's key.
	bad := map[string]any{"id": p.ID, "chain": w.chain(uTL), "signature": w.signature(uTL, p.Content)}
	w.wantError(w.call(uLM, "POST", listsPath+"/commit", bad), http.StatusUnprocessableEntity, "signature", "another DSC")
	if w.blocks() != blocks || w.holds(list) {
		t.Error("something was recorded or stored")
	}
}

func TestRevocationImport_AWrongListIsRefused_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	other := audittest.NewPKI(t) // another authority, not under a root of this server
	key := newKeyPair(t)
	// An authority with the same name as the root and another key.
	falseCA := func() (*x509.Certificate, crypto.Signer) {
		tpl := &x509.Certificate{SerialNumber: big.NewInt(9), Subject: pkix.Name{CommonName: "API Test Root"},
			NotBefore: w.now.Add(-time.Hour), NotAfter: w.now.Add(1000 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
		der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, key.Public(), key)
		if err != nil {
			t.Fatal(err)
		}
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return cert, key
	}
	forged, forgedKey := falseCA()
	forgedList, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{Number: big.NewInt(50),
		ThisUpdate: w.now.Add(-time.Minute), NextUpdate: w.now.Add(24 * time.Hour)}, forged, forgedKey)
	if err != nil {
		t.Fatal(err)
	}
	changed := w.newer(2)
	changed[len(changed)-1] ^= 1
	day := 24 * time.Hour

	// Number 5 is brought in first, issued 30 minutes ago.
	w.importList(w.makeList(5, w.now.Add(-30*time.Minute), w.now.Add(7*day)))
	blocks := w.blocks()
	for name, x := range map[string]struct {
		list, issuer []byte
		code         string
	}{
		"not a list":                      {[]byte("not a list"), w.ca.Raw, "list_unreadable"},
		"nothing":                         {[]byte{}, w.ca.Raw, "list_unreadable"},
		"one byte changed":                {changed, w.ca.Raw, "list_issuer"},
		"forged, with the true authority": {forgedList, w.ca.Raw, "list_issuer"},
		"forged, with its own authority":  {forgedList, forged.Raw, "list_issuer"},
		"another authority's":             {other.ListUntil(w.now.Add(-time.Minute), w.now.Add(day)), w.ca.Raw, "list_issuer"},
		"signed by an officer":            {w.newer(6), w.officers[uLM].der, "list_issuer"},
		"older than the present one":      {w.makeList(6, w.now.Add(-45*time.Minute), w.now.Add(7*day)), w.ca.Raw, "list_old"},
		"number not higher":               {w.makeList(5, w.now.Add(-time.Minute), w.now.Add(7*day)), w.ca.Raw, "list_old"},
		"lower number":                    {w.makeList(4, w.now.Add(-time.Minute), w.now.Add(7*day)), w.ca.Raw, "list_old"},
		"issued in the future":            {w.makeList(7, w.now.Add(2*time.Hour), w.now.Add(7*day)), w.ca.Raw, "list_dates"},
		"next update already past":        {w.makeList(7, w.now.Add(-20*time.Minute), w.now.Add(-10*time.Minute)), w.ca.Raw, "list_dates"},
	} {
		rec := w.tryImport(uSA, x.list, x.issuer)
		if rec.Code != http.StatusUnprocessableEntity || rec.Header().Get("Cms-Error") != x.code {
			t.Errorf("%s: %d %q %q, want 422 %s", name, rec.Code, rec.Header().Get("Cms-Error"), rec.Body, x.code)
		}
	}
	if w.blocks() != blocks {
		t.Error("a refused list made a block")
	}
}

func TestRevocationImport_ANewerListBroughtInBetweenTheSignaturesStopsAnOlderOne_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	older := w.newer(2)
	p := w.prepareList(older)
	w.firstSignature(p)
	w.importList(w.newer(3))
	blocks := w.blocks()
	w.wantError(w.signList(uLM, p), http.StatusUnprocessableEntity, "list_old", "second signature of the older list")
	if w.blocks() != blocks || w.holds(older) {
		t.Error("the older list was recorded")
	}
}

func TestRevocationImport_WorksWhenThePresentListIsOutOfDate_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.advance(40 * 24 * time.Hour) // the world's list was due after 30 days
	list := w.makeList(2, w.now.Add(-time.Hour), w.now.Add(7*24*time.Hour))
	w.importList(list)
	if !w.holds(list) {
		t.Fatal("not stored")
	}
}

func TestRevocationImport_ALargeListIsTaken_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	entries := make([]x509.RevocationListEntry, 60000)
	for i := range entries {
		entries[i] = x509.RevocationListEntry{SerialNumber: big.NewInt(int64(1_000_000 + i)), RevocationTime: w.now.Add(-time.Hour)}
	}
	list := w.newer(2, entries...)
	if len(list) < 1<<20 {
		t.Fatalf("the list has only %d bytes", len(list))
	}
	w.importList(list)
	if !w.holds(list) {
		t.Fatal("not stored")
	}
}

func TestRevocationImport_WhatItWithdrawsCountsAtOnce_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.register(caseA, uIO, caseOpts{})
	serial := func(who string) *big.Int {
		c, err := x509.ParseCertificate(w.officers[who].der)
		if err != nil {
			t.Fatal(err)
		}
		return c.SerialNumber
	}
	// A list that withdraws the Lab Manager: he or she cannot confirm it.
	bad := w.newer(2, x509.RevocationListEntry{SerialNumber: serial(uLM), RevocationTime: w.now.Add(-time.Hour)})
	p := w.prepareList(bad)
	w.firstSignature(p)
	w.wantError(w.signList(uLM, p), http.StatusUnprocessableEntity, "signature", "a withdrawn Lab Manager")
	if w.holds(bad) {
		t.Error("stored without a second person")
	}
	// A list that withdraws the Investigating Officer: once in, that DSC signs nothing.
	w.importList(w.newer(3, x509.RevocationListEntry{SerialNumber: serial(uIO), RevocationTime: w.now.Add(-time.Minute)}))
	// The file that the registration names (SHA-256 of "abc").
	w.json(w.upload(uIO, "application/pdf", []byte("abc"), nil), &stored{}, "upload")
	blocks := w.blocks()
	p = w.prepare(uIO, "case.registered", "601/2026", w.registration(caseOpts{}))
	w.wantError(w.commit(uIO, w.sig(uIO, p)), http.StatusUnprocessableEntity, "signature", "a withdrawn officer")
	if w.blocks() != blocks {
		t.Error("a block was saved")
	}
}

// The Auditor takes the block, its full check still matches, and a court package can still be made.
func TestRevocationImport_TheAuditorTakesTheRecord_FR_SIG_03_FR_AUD_11(t *testing.T) {
	t.Parallel()
	a := newWorld(t)
	a.toFinalReview(caseD, uIO)
	a.release(caseD)
	w := withCourtAuditor(a)
	w.deliver()
	n := w.importList(w.newer(2))
	w.deliver()
	if w.count(`SELECT count(*) FROM receipts WHERE n = $1`, n) != 1 {
		t.Fatal("the Auditor gave no receipt for the record of the list")
	}
	w.check()
	if rec := w.call(uLM, "GET", courtPath+q(caseD), nil); rec.Code != http.StatusOK {
		t.Errorf("court package after the import: %d %q", rec.Code, rec.Body)
	}
}

func (w *world) listWarning(who string) (string, bool) {
	w.t.Helper()
	var me map[string]any
	w.get(who, "/api/me", "me of "+who, &me)
	v, ok := me["list_warning"]
	s, _ := v.(string)
	return s, ok
}

func TestRevocationImport_WarnsWhenTheNewestListIsOverSevenDaysOld_FR_SIG_03(t *testing.T) {
	t.Parallel()
	w := newWorld(t) // the list was issued an hour ago
	w.advance(7*24*time.Hour - time.Hour)
	if s, ok := w.listWarning(uSA); ok {
		t.Errorf("a warning at exactly 7 days: %q", s)
	}
	w.advance(time.Second)
	delete(w.logins, uSA)
	for _, who := range []string{uSA, uLM, uAU} {
		if s, _ := w.listWarning(who); !bytes.Contains([]byte(s), []byte("7 days")) {
			t.Errorf("warning to %s = %q", who, s)
		}
	}
	for _, who := range []string{uIO, uTL, uAN} {
		if s, ok := w.listWarning(who); ok {
			t.Errorf("warning to %s: %q", who, s)
		}
	}
	w.importList(w.makeList(2, w.now.Add(-time.Hour), w.now.Add(7*24*time.Hour)))
	if s, ok := w.listWarning(uSA); ok {
		t.Errorf("still a warning after a new list: %q", s)
	}
}

// revocationRouteRows are the rows of the route table (matrix_test.go) for these addresses.
func revocationRouteRows() []routeRow {
	number := int64(1)
	next := func(w *world) []byte { number++; return w.newer(number) }
	prepare := func(w *world, _ string) shot {
		return sendJSON(w.t, "POST", listsPath+"/prepare", map[string]any{"list": next(w), "issuer": w.ca.Raw})
	}
	return []routeRow{
		{route: "GET " + listsPath, roles: []auth.Role{auth.SuperAdmin, auth.LabManager, auth.Auditor},
			own: func(*world, string) shot { return get(listsPath) }},
		{route: "POST " + listsPath + "/prepare", roles: []auth.Role{auth.SuperAdmin}, own: prepare},
		{route: "POST " + listsPath + "/commit", roles: []auth.Role{auth.SuperAdmin, auth.LabManager},
			own: func(w *world, who string) shot {
				p := w.prepareList(next(w))
				if who == uLM {
					w.firstSignature(p)
				}
				return sendJSON(w.t, "POST", listsPath+"/commit", w.sig(who, p))
			}},
	}
}
